package verify

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"demiurge/internal/db"
	"go.yaml.in/yaml/v3"
)

// SpecCatalog はセルフホスト仕様YAML（specs/demiurge-specs.yaml）の構造
type SpecCatalog struct {
	Items []struct {
		Key       string `yaml:"key"`
		ItemType  string `yaml:"item_type"`
		Title     string `yaml:"title"`
		Component string `yaml:"component"`
		Priority  int    `yaml:"priority"`
		Status    string `yaml:"status"`
		BodyMD    string `yaml:"body_md"`
	} `yaml:"items"`
	Links []struct {
		Source   string `yaml:"source"`
		Target   string `yaml:"target"`
		LinkType string `yaml:"link_type"`
	} `yaml:"links"`
}

// BootstrapFromYAML は仕様カタログYAMLをSQLiteへ冪等に取り込み、採番シーケンスも整合させる
func BootstrapFromYAML(ctx context.Context, store *db.Store, yamlPath string) (int, error) {
	raw, err := os.ReadFile(yamlPath)
	if err != nil {
		return 0, fmt.Errorf("read catalog %s: %w", yamlPath, err)
	}
	var cat SpecCatalog
	if err := yaml.Unmarshal(raw, &cat); err != nil {
		return 0, fmt.Errorf("parse catalog %s: %w", yamlPath, err)
	}

	imported := 0
	maxSeq := make(map[string]int)
	for _, it := range cat.Items {
		if _, err := store.GetItemByKey(ctx, it.Key); err == nil {
			// 既存キーは最新の内容で同期更新
			_, err = store.UpdateItem(ctx, it.Key, it.Title, it.BodyMD, it.Status, it.Component, it.Priority, "bootstrap", "sync from "+filepath.Base(yamlPath))
			if err != nil {
				return imported, err
			}
		} else {
			_, err = store.CreateItem(ctx, db.Item{
				Key:       it.Key,
				ItemType:  it.ItemType,
				Title:     it.Title,
				BodyMD:    it.BodyMD,
				Status:    it.Status,
				Component: it.Component,
				Priority:  it.Priority,
				CreatedBy: "bootstrap",
			})
			if err != nil {
				return imported, err
			}
			imported++
		}
		if num := parseKeyNumber(it.Key); num > maxSeq[it.ItemType] {
			maxSeq[it.ItemType] = num
		}
	}

	// 新規AI Grill採番が既存ブートストラップキーと衝突しないよう key_sequences を進める
	for itemType, maxNum := range maxSeq {
		_, _ = store.DB.ExecContext(ctx,
			`UPDATE key_sequences SET next_val = MAX(next_val, ?) WHERE item_type = ?`,
			maxNum+1, itemType,
		)
	}

	for _, l := range cat.Links {
		src, err1 := store.GetItemByKey(ctx, l.Source)
		dst, err2 := store.GetItemByKey(ctx, l.Target)
		if err1 == nil && err2 == nil {
			if err := store.CreateLink(ctx, src.ID, dst.ID, l.LinkType, "bootstrap"); err != nil {
				return imported, err
			}
		}
	}
	return imported, nil
}

// SelfCheckSpecResult はローカルリポジトリ自己検証における1仕様分の結果
type SelfCheckSpecResult struct {
	SpecKey   string   `json:"spec_key"`
	Title     string   `json:"title"`
	ImplFiles []string `json:"impl_files"`
	TestFiles []string `json:"test_files"`
	Passed    bool     `json:"passed"`
	Reason    string   `json:"reason"`
}

// SelfCheckReport はローカルリポジトリ全体の構造整合性レポート
type SelfCheckReport struct {
	Specs      []SelfCheckSpecResult `json:"specs"`
	OrphanKeys []string              `json:"orphan_keys"`
	AllPassed  bool                  `json:"all_passed"`
}

// CheckLocalRepo はローカルリポジトリ全体を走査し、承認済み全SPECが実装・テスト両方に @relation を持つか検証する
func CheckLocalRepo(ctx context.Context, store *db.Store, repoRoot string) (SelfCheckReport, error) {
	implByKey := make(map[string][]string)
	testByKey := make(map[string][]string)
	foundKeys := make(map[string]struct{})

	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isScannableSource(d.Name()) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(repoRoot, path)
		rel = filepath.ToSlash(rel)
		keys := extractUniqueKeys(reRelation, string(b))
		isTest := isTestFile(rel)
		for _, k := range keys {
			foundKeys[k] = struct{}{}
			if isTest {
				testByKey[k] = appendUnique(testByKey[k], rel)
			} else {
				implByKey[k] = appendUnique(implByKey[k], rel)
			}
		}
		return nil
	})
	if err != nil {
		return SelfCheckReport{}, err
	}

	specs, err := store.ListItems(ctx, "spec", "", "")
	if err != nil {
		return SelfCheckReport{}, err
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Key < specs[j].Key })

	knownKeys := make(map[string]struct{})
	allItems, _ := store.ListItems(ctx, "", "", "")
	for _, it := range allItems {
		knownKeys[it.Key] = struct{}{}
	}

	report := SelfCheckReport{
		Specs:      make([]SelfCheckSpecResult, 0, len(specs)),
		OrphanKeys: make([]string, 0),
		AllPassed:  true,
	}

	for k := range foundKeys {
		if _, ok := knownKeys[k]; !ok {
			report.OrphanKeys = append(report.OrphanKeys, k)
			report.AllPassed = false
		}
	}
	sort.Strings(report.OrphanKeys)

	for _, sp := range specs {
		if sp.Status == "deprecated" || sp.Status == "draft" {
			continue
		}
		impls := implByKey[sp.Key]
		tests := testByKey[sp.Key]
		res := SelfCheckSpecResult{
			SpecKey:   sp.Key,
			Title:     sp.Title,
			ImplFiles: impls,
			TestFiles: tests,
			Passed:    len(impls) > 0 && len(tests) > 0,
		}
		switch {
		case len(impls) == 0 && len(tests) == 0:
			res.Reason = "実装・テストの両方に @relation(" + sp.Key + ") がありません"
		case len(impls) == 0:
			res.Reason = "実装側に @relation(" + sp.Key + ") がありません"
		case len(tests) == 0:
			res.Reason = "テスト側に @relation(" + sp.Key + ") がありません"
		default:
			res.Reason = fmt.Sprintf("OK (impl:%d, test:%d)", len(impls), len(tests))
		}
		if !res.Passed {
			report.AllPassed = false
		}
		report.Specs = append(report.Specs, res)
	}

	return report, nil
}

func isScannableSource(name string) bool {
	lower := strings.ToLower(name)
	for _, ext := range []string{".go", ".ts", ".js", ".svelte", ".cs", ".cpp", ".hpp", ".h"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func parseKeyNumber(key string) int {
	_, numStr, ok := strings.Cut(key, "-")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(numStr)
	if err != nil {
		return 0
	}
	return n
}
