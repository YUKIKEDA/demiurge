package verify

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"demiurge/internal/db"
)

// SpecFrontmatter は1ファイル1仕様のMarkdown先頭に記述するYAML Frontmatter
type SpecFrontmatter struct {
	Key       string `yaml:"key"`
	ItemType  string `yaml:"item_type"`
	Title     string `yaml:"title"`
	Component string `yaml:"component"`
	Priority  int    `yaml:"priority"`
	Status    string `yaml:"status"`
	Links     []struct {
		Target string `yaml:"target"`
		Type   string `yaml:"type"`
	} `yaml:"links,omitempty"`
}

type parsedDoc struct {
	fm   SpecFrontmatter
	body string
	file string
}

// ParseMarkdownSpec は YAML Frontmatter + Markdown本文を分離パースする
func ParseMarkdownSpec(raw []byte) (SpecFrontmatter, string, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return SpecFrontmatter{}, "", fmt.Errorf("missing YAML frontmatter delimiter '---'")
	}
	rest := text[4:]
	endIdx := strings.Index(rest, "\n---\n")
	var fmRaw, body string
	switch {
	case endIdx != -1:
		fmRaw = rest[:endIdx]
		body = strings.TrimSpace(rest[endIdx+5:])
	case strings.HasSuffix(rest, "\n---"):
		fmRaw = strings.TrimSuffix(rest, "\n---")
		body = ""
	default:
		return SpecFrontmatter{}, "", fmt.Errorf("unterminated YAML frontmatter")
	}

	var fm SpecFrontmatter
	if err := yaml.Unmarshal([]byte(fmRaw), &fm); err != nil {
		return SpecFrontmatter{}, "", fmt.Errorf("parse frontmatter: %w", err)
	}
	if fm.Key == "" || fm.ItemType == "" || fm.Title == "" {
		return SpecFrontmatter{}, "", fmt.Errorf("frontmatter requires key, item_type, and title")
	}
	return fm, body, nil
}

// @relation(SPEC-008)
// BootstrapFromDir は specs/ 配下の Markdown(Frontmatter) ファイルを再帰走査してSQLiteへ冪等に取り込む
func BootstrapFromDir(ctx context.Context, store *db.Store, specsDir string) (int, error) {
	var docs []parsedDoc
	err := filepath.WalkDir(specsDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		// product.md / glossary.md はメタ定義ファイルのため通常アイテム取り込みから除外する
		if strings.EqualFold(d.Name(), "product.md") || strings.EqualFold(d.Name(), "glossary.md") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fm, body, err := ParseMarkdownSpec(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		docs = append(docs, parsedDoc{fm: fm, body: body, file: path})
		return nil
	})
	if err != nil {
		return 0, err
	}

	imported := 0
	maxSeq := make(map[string]int)
	for _, doc := range docs {
		fm := doc.fm
		if _, err := store.GetItemByKey(ctx, fm.Key); err == nil {
			_, err = store.UpdateItem(ctx, fm.Key, fm.Title, doc.body, fm.Status, fm.Component, fm.Priority, "bootstrap", "sync from "+filepath.Base(doc.file))
			if err != nil {
				return imported, err
			}
		} else {
			_, err = store.CreateItem(ctx, db.Item{
				Key:       fm.Key,
				ItemType:  fm.ItemType,
				Title:     fm.Title,
				BodyMD:    doc.body,
				Status:    fm.Status,
				Component: fm.Component,
				Priority:  fm.Priority,
				CreatedBy: "bootstrap",
			})
			if err != nil {
				return imported, err
			}
			imported++
		}
		if num := parseKeyNumber(fm.Key); num > maxSeq[fm.ItemType] {
			maxSeq[fm.ItemType] = num
		}
	}

	for itemType, maxNum := range maxSeq {
		_, _ = store.DB.ExecContext(ctx,
			`UPDATE key_sequences SET next_val = MAX(next_val, ?) WHERE item_type = ?`,
			maxNum+1, itemType,
		)
	}

	// 全アイテム登録後にリンクを解決
	for _, doc := range docs {
		src, err := store.GetItemByKey(ctx, doc.fm.Key)
		if err != nil {
			continue
		}
		for _, l := range doc.fm.Links {
			dst, err := store.GetItemByKey(ctx, l.Target)
			if err != nil {
				return imported, fmt.Errorf("%s: link target %s not found", doc.fm.Key, l.Target)
			}
			lt := l.Type
			if lt == "" {
				lt = "derives_from"
			}
			if err := store.CreateLink(ctx, src.ID, dst.ID, lt, "bootstrap"); err != nil {
				return imported, err
			}
		}
	}
	return imported, nil
}

// ExportToDir はSQLite内の全アイテムを specs/{item_type}/{KEY}.md へFrontmatter付きMarkdownとして書き出す
func ExportToDir(ctx context.Context, store *db.Store, specsDir string) (int, error) {
	items, err := store.ListItems(ctx, "", "", "")
	if err != nil {
		return 0, err
	}
	exported := 0
	for _, it := range items {
		subDir := filepath.Join(specsDir, it.ItemType)
		if err := os.MkdirAll(subDir, 0o755); err != nil {
			return exported, err
		}
		fm := SpecFrontmatter{
			Key:       it.Key,
			ItemType:  it.ItemType,
			Title:     it.Title,
			Component: it.Component,
			Priority:  it.Priority,
			Status:    it.Status,
		}
		links, _ := store.ListLinksForItem(ctx, it.ID)
		for _, l := range links {
			if l.SourceID == it.ID {
				fm.Links = append(fm.Links, struct {
					Target string `yaml:"target"`
					Type   string `yaml:"type"`
				}{Target: l.TargetKey, Type: l.LinkType})
			}
		}
		var buf bytes.Buffer
		buf.WriteString("---\n")
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)
		if err := enc.Encode(fm); err != nil {
			return exported, err
		}
		_ = enc.Close()
		buf.WriteString("---\n\n")
		buf.WriteString(strings.TrimSpace(it.BodyMD))
		buf.WriteString("\n")

		outFile := filepath.Join(subDir, it.Key+".md")
		if err := os.WriteFile(outFile, buf.Bytes(), 0o644); err != nil {
			return exported, err
		}
		exported++
	}
	return exported, nil
}

// SelfCheckSpecResult はローカルリポジトリ自己検証における1仕様分の結果
type SelfCheckSpecResult struct {
	SpecKey     string   `json:"spec_key"`
	Title       string   `json:"title"`
	ImplFiles   []string `json:"impl_files"`
	TestFiles   []string `json:"test_files"`
	EARSValid   bool     `json:"ears_valid"`
	EARSSummary string   `json:"ears_summary"`
	Passed      bool     `json:"passed"`
	Reason      string   `json:"reason"`
}

// SelfCheckReport はローカルリポジトリ全体の構造＋EARS整合性レポート
type SelfCheckReport struct {
	Specs              []SelfCheckSpecResult `json:"specs"`
	OrphanKeys         []string              `json:"orphan_keys"`
	OrphanACTags       []string              `json:"orphan_ac_tags,omitempty"`
	GlossaryViolations []GlossaryViolation   `json:"glossary_violations,omitempty"`
	AllPassed          bool                  `json:"all_passed"`
}

// @relation(SPEC-009)
// CheckLocalRepo はローカルリポジトリ全体を走査し、承認済み全SPECの厳格EARS準拠と実装・テスト両方の @relation を検証する
func CheckLocalRepo(ctx context.Context, store *db.Store, repoRoot string) (SelfCheckReport, error) {
	implEvByKey, testEvByKey, err := ScanRepoEvidence(repoRoot)
	if err != nil {
		return SelfCheckReport{}, err
	}

	implByKey := make(map[string][]string)
	testByKey := make(map[string][]string)
	foundKeys := make(map[string]struct{})
	for k, evs := range implEvByKey {
		foundKeys[k] = struct{}{}
		for _, ev := range evs {
			implByKey[k] = appendUnique(implByKey[k], ev.File)
		}
	}
	for k, evs := range testEvByKey {
		foundKeys[k] = struct{}{}
		for _, ev := range evs {
			testByKey[k] = appendUnique(testByKey[k], ev.File)
		}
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
		earsLint := ParseAndLintEARS(sp.Key, sp.BodyMD)

		validACs := make(map[string]struct{}, len(earsLint.Clauses))
		for _, cl := range earsLint.Clauses {
			validACs[strings.ToUpper(strings.TrimSpace(cl.ID))] = struct{}{}
		}
		var specOrphanACs []string
		checkACEvs := func(evs []CodeEvidence) {
			for _, ev := range evs {
				if ev.ACID == "" {
					continue
				}
				acID := strings.ToUpper(ev.ACID)
				if _, ok := validACs[acID]; !ok {
					tag := fmt.Sprintf("%s#%s (%s:%d)", sp.Key, acID, ev.File, ev.Line)
					specOrphanACs = appendUnique(specOrphanACs, tag)
					report.OrphanACTags = appendUnique(report.OrphanACTags, tag)
				}
			}
		}
		checkACEvs(implEvByKey[sp.Key])
		checkACEvs(testEvByKey[sp.Key])

		res := SelfCheckSpecResult{
			SpecKey:     sp.Key,
			Title:       sp.Title,
			ImplFiles:   impls,
			TestFiles:   tests,
			EARSValid:   earsLint.Valid,
			EARSSummary: earsLint.Summary,
			Passed:      len(impls) > 0 && len(tests) > 0 && earsLint.Valid && len(specOrphanACs) == 0,
		}
		switch {
		case !earsLint.Valid:
			res.Reason = "EARS Lint 違反: " + earsLint.Summary
		case len(specOrphanACs) > 0:
			res.Reason = fmt.Sprintf("存在しない AC 参照: %s", strings.Join(specOrphanACs, ", "))
		case len(impls) == 0 && len(tests) == 0:
			res.Reason = "実装・テストの両方に @relation(" + sp.Key + ") がありません"
		case len(impls) == 0:
			res.Reason = "実装側に @relation(" + sp.Key + ") がありません"
		case len(tests) == 0:
			res.Reason = "テスト側に @relation(" + sp.Key + ") がありません"
		default:
			res.Reason = fmt.Sprintf("OK (EARS:%d clauses, impl:%d, test:%d)", len(earsLint.Clauses), len(impls), len(tests))
		}
		if !res.Passed {
			report.AllPassed = false
		}
		report.Specs = append(report.Specs, res)
	}

	// specs/glossary.md が存在する場合、ユビキタス言語の禁止表記混入チェックを自己検証に含める
	specsDir := filepath.Join(repoRoot, "specs")
	if _, statErr := os.Stat(filepath.Join(specsDir, "glossary.md")); statErr == nil {
		violations, gErr := CheckGlossaryCompliance(repoRoot, specsDir)
		if gErr != nil {
			return SelfCheckReport{}, gErr
		}
		if len(violations) > 0 {
			report.GlossaryViolations = violations
			report.AllPassed = false
			for i := range report.Specs {
				if report.Specs[i].SpecKey == "SPEC-011" {
					report.Specs[i].Passed = false
					report.Specs[i].Reason = fmt.Sprintf("ユビキタス言語違反 %d件 (例: %s)", len(violations), violations[0].Message)
				}
			}
		}
	}

	sort.Strings(report.OrphanACTags)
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
