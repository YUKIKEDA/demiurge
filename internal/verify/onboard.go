package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
)

// @relation(SPEC-003)
// @relation(SPEC-004)
// @relation(SPEC-008)
// @relation(SPEC-009)
// @relation(SPEC-010)

// OnboardDraftRecord is a proposed STORY or REQ item forced into status="draft".
type OnboardDraftRecord struct {
	ai.OnboardDraftItem
	Status string `json:"status"` // always "draft"
}

// OnboardSpecProposal is a proposed SPEC item forced into status="draft" with mandatory EARS lint.
type OnboardSpecProposal struct {
	ai.OnboardDraftItem
	Status string       `json:"status"` // always "draft"
	EARS   EARSSpecLint `json:"ears"`
}

// OnboardSummary aggregates counts and EARS validation readiness for the reverse-onboarding preview.
type OnboardSummary struct {
	TotalStories     int  `json:"total_stories"`
	TotalReqs        int  `json:"total_reqs"`
	TotalSpecs       int  `json:"total_specs"`
	EARSValidSpecs   int  `json:"ears_valid_specs"`
	EARSInvalidSpecs int  `json:"ears_invalid_specs"`
	TotalRelations   int  `json:"total_relations"`
	AllEARSValid     bool `json:"all_ears_valid"`
}

// OnboardReport is the complete read-only brownfield reverse-onboarding proposal.
type OnboardReport struct {
	RepoRoot             string                       `json:"repo_root"`
	GeneratedAt          string                       `json:"generated_at"`
	Mode                 string                       `json:"mode"` // ai | deterministic
	Inventory            ai.OnboardRepoInventory      `json:"inventory"`
	Stories              []OnboardDraftRecord         `json:"stories"`
	Requirements         []OnboardDraftRecord         `json:"requirements"`
	Specs                []OnboardSpecProposal        `json:"specs"`
	Relations            []ai.OnboardRelationProposal `json:"relations"`
	RelationPatchPreview string                       `json:"relation_patch_preview"`
	Summary              OnboardSummary               `json:"summary"`
	Guardrails           []string                     `json:"guardrails"`
}

var (
	reTSExportFunc = regexp.MustCompile(`^\s*export\s+(?:async\s+)?function\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reTSTestCall   = regexp.MustCompile(`^\s*(?:it|test)\(\s*['"]([^'"]+)['"]`)
	rePyDef        = regexp.MustCompile(`^def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
)

// @relation(SPEC-008)
// @relation(SPEC-010)
// ScanRepoForOnboarding performs a strictly read-only static scan of repoRoot,
// collecting README excerpt, directory structure, exported symbols, and test functions.
func ScanRepoForOnboarding(repoRoot string, maxFiles int) (ai.OnboardRepoInventory, error) {
	root := strings.TrimSpace(repoRoot)
	if root == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return ai.OnboardRepoInventory{}, err
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return ai.OnboardRepoInventory{}, fmt.Errorf("stat repo root: %w", err)
	}
	if !info.IsDir() {
		return ai.OnboardRepoInventory{}, fmt.Errorf("repo root is not a directory: %s", absRoot)
	}
	if maxFiles <= 0 {
		maxFiles = 200
	}

	inv := ai.OnboardRepoInventory{
		RepoName:      filepath.Base(absRoot),
		Directories:   []string{},
		PublicSymbols: []ai.OnboardSymbol{},
		TestSymbols:   []ai.OnboardSymbol{},
	}

	for _, readmeName := range []string{"README.md", "readme.md", "Readme.md"} {
		raw, readErr := os.ReadFile(filepath.Join(absRoot, readmeName))
		if readErr == nil {
			txt := strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n"))
			if runes := []rune(txt); len(runes) > 2000 {
				txt = string(runes[:2000])
			}
			inv.ReadmeExcerpt = txt
			break
		}
	}

	dirSet := make(map[string]struct{})
	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, relErr := filepath.Rel(absRoot, path)
		if relErr != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "dist" || name == "vendor" || name == "tmp" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			dirSet[rel] = struct{}{}
			return nil
		}
		if inv.ScannedFiles >= maxFiles {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".go" && ext != ".ts" && ext != ".js" && ext != ".py" {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		inv.ScannedFiles++
		comp := inferComponentFromPath(rel)
		isTest := isTestFile(rel)

		switch ext {
		case ".go":
			pub, tests := extractGoOnboardingSymbols(rel, comp, isTest, raw)
			inv.PublicSymbols = append(inv.PublicSymbols, pub...)
			inv.TestSymbols = append(inv.TestSymbols, tests...)
		case ".ts", ".js":
			pub, tests := extractJSOnboardingSymbols(rel, comp, isTest, string(raw))
			inv.PublicSymbols = append(inv.PublicSymbols, pub...)
			inv.TestSymbols = append(inv.TestSymbols, tests...)
		case ".py":
			pub, tests := extractPyOnboardingSymbols(rel, comp, isTest, string(raw))
			inv.PublicSymbols = append(inv.PublicSymbols, pub...)
			inv.TestSymbols = append(inv.TestSymbols, tests...)
		}
		return nil
	})
	if err != nil {
		return ai.OnboardRepoInventory{}, err
	}

	for dir := range dirSet {
		inv.Directories = append(inv.Directories, dir)
	}
	sort.Strings(inv.Directories)
	sortOnboardSymbols(inv.PublicSymbols)
	sortOnboardSymbols(inv.TestSymbols)
	return inv, nil
}

func inferComponentFromPath(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	switch {
	case len(parts) >= 3 && (parts[0] == "internal" || parts[0] == "pkg" || parts[0] == "cmd" || parts[0] == "src"):
		return parts[1]
	case len(parts) >= 2:
		return parts[0]
	default:
		return "core"
	}
}

func extractGoOnboardingSymbols(rel, comp string, isTest bool, raw []byte) (pub []ai.OnboardSymbol, tests []ai.OnboardSymbol) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, raw, 0)
	if err != nil {
		return nil, nil
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil {
			continue
		}
		name := fn.Name.Name
		line := fset.Position(fn.Pos()).Line
		if isTest {
			if strings.HasPrefix(name, "Test") && len(name) > 4 {
				tests = append(tests, ai.OnboardSymbol{
					File: rel, Line: line, Symbol: name, Component: comp, IsTest: true, CommentPrefix: "//",
				})
			}
			continue
		}
		if ast.IsExported(name) {
			pub = append(pub, ai.OnboardSymbol{
				File: rel, Line: line, Symbol: name, Component: comp, IsTest: false, CommentPrefix: "//",
			})
		}
	}
	return pub, tests
}

func extractJSOnboardingSymbols(rel, comp string, isTest bool, content string) (pub []ai.OnboardSymbol, tests []ai.OnboardSymbol) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for idx, l := range lines {
		if isTest {
			if m := reTSTestCall.FindStringSubmatch(l); len(m) == 2 {
				tests = append(tests, ai.OnboardSymbol{
					File: rel, Line: idx + 1, Symbol: m[1], Component: comp, IsTest: true, CommentPrefix: "//",
				})
			}
			continue
		}
		if m := reTSExportFunc.FindStringSubmatch(l); len(m) == 2 {
			pub = append(pub, ai.OnboardSymbol{
				File: rel, Line: idx + 1, Symbol: m[1], Component: comp, IsTest: false, CommentPrefix: "//",
			})
		}
	}
	return pub, tests
}

func extractPyOnboardingSymbols(rel, comp string, isTest bool, content string) (pub []ai.OnboardSymbol, tests []ai.OnboardSymbol) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for idx, l := range lines {
		m := rePyDef.FindStringSubmatch(l)
		if len(m) != 2 {
			continue
		}
		name := m[1]
		if strings.HasPrefix(name, "_") {
			continue
		}
		if isTest || strings.HasPrefix(name, "test_") {
			tests = append(tests, ai.OnboardSymbol{
				File: rel, Line: idx + 1, Symbol: name, Component: comp, IsTest: true, CommentPrefix: "#",
			})
		} else {
			pub = append(pub, ai.OnboardSymbol{
				File: rel, Line: idx + 1, Symbol: name, Component: comp, IsTest: false, CommentPrefix: "#",
			})
		}
	}
	return pub, tests
}

func sortOnboardSymbols(syms []ai.OnboardSymbol) {
	sort.Slice(syms, func(i, j int) bool {
		if syms[i].File != syms[j].File {
			return syms[i].File < syms[j].File
		}
		if syms[i].Line != syms[j].Line {
			return syms[i].Line < syms[j].Line
		}
		return syms[i].Symbol < syms[j].Symbol
	})
}

// @relation(SPEC-003)
// @relation(SPEC-004)
// @relation(SPEC-008)
// @relation(SPEC-009)
// @relation(SPEC-010)
// RunReverseOnboarding analyzes an existing repository read-only, generates STORY/REQ/SPEC drafts
// and @relation suggestions, enforces status="draft" on all items, and validates every SPEC with ParseAndLintEARS.
func RunReverseOnboarding(ctx context.Context, client ai.Client, repoRoot string) (OnboardReport, error) {
	inv, err := ScanRepoForOnboarding(repoRoot, 200)
	if err != nil {
		return OnboardReport{}, err
	}

	prop, mode, err := ai.GenerateOnboardProposal(ctx, client, inv)
	if err != nil {
		return OnboardReport{}, err
	}

	stories := make([]OnboardDraftRecord, 0, len(prop.Stories))
	for i, s := range prop.Stories {
		if strings.TrimSpace(s.TempKey) == "" {
			s.TempKey = fmt.Sprintf("DRAFT-STORY-%03d", i+1)
		}
		s.ItemType = "story"
		stories = append(stories, OnboardDraftRecord{OnboardDraftItem: s, Status: "draft"})
	}

	reqs := make([]OnboardDraftRecord, 0, len(prop.Requirements))
	for i, r := range prop.Requirements {
		if strings.TrimSpace(r.TempKey) == "" {
			r.TempKey = fmt.Sprintf("DRAFT-REQ-%03d", i+1)
		}
		r.ItemType = "req"
		reqs = append(reqs, OnboardDraftRecord{OnboardDraftItem: r, Status: "draft"})
	}

	specs := make([]OnboardSpecProposal, 0, len(prop.Specs))
	earsValid := 0
	earsInvalid := 0
	for i, sp := range prop.Specs {
		if strings.TrimSpace(sp.TempKey) == "" {
			sp.TempKey = fmt.Sprintf("DRAFT-SPEC-%03d", i+1)
		}
		sp.ItemType = "spec"
		lint := ParseAndLintEARS(sp.TempKey, sp.BodyMD)
		if lint.Valid {
			earsValid++
		} else {
			earsInvalid++
		}
		specs = append(specs, OnboardSpecProposal{
			OnboardDraftItem: sp,
			Status:           "draft",
			EARS:             lint,
		})
	}

	relations := make([]ai.OnboardRelationProposal, 0, len(prop.Relations))
	for _, rel := range prop.Relations {
		if strings.TrimSpace(rel.CommentPrefix) == "" {
			rel.CommentPrefix = "//"
		}
		if strings.TrimSpace(rel.CommentLine) == "" && strings.TrimSpace(rel.SpecKey) != "" {
			rel.CommentLine = fmt.Sprintf("%s @relation(%s)", rel.CommentPrefix, rel.SpecKey)
		}
		relations = append(relations, rel)
	}

	summary := OnboardSummary{
		TotalStories:     len(stories),
		TotalReqs:        len(reqs),
		TotalSpecs:       len(specs),
		EARSValidSpecs:   earsValid,
		EARSInvalidSpecs: earsInvalid,
		TotalRelations:   len(relations),
		AllEARSValid:     len(specs) > 0 && earsInvalid == 0,
	}

	return OnboardReport{
		RepoRoot:             filepath.ToSlash(repoRoot),
		GeneratedAt:          time.Now().UTC().Format(time.RFC3339),
		Mode:                 mode,
		Inventory:            inv,
		Stories:              stories,
		Requirements:         reqs,
		Specs:                specs,
		Relations:            relations,
		RelationPatchPreview: buildRelationPatchPreview(relations),
		Summary:              summary,
		Guardrails: []string{
			"全提案アイテムは必ず status=\"draft\"（一時キー DRAFT-*）として生成され、自動承認（approved）は行いません。",
			"生成された全 SPEC 案に対して ParseAndLintEARS による構造化 EARS・曖昧語検証を必須適用しています。",
			"既存ソースコードおよび本採用 specs/ ディレクトリは無断で書き換えず、@relation 付与案はパッチプレビューとしてのみ出力します。",
		},
	}, nil
}

func buildRelationPatchPreview(relations []ai.OnboardRelationProposal) string {
	if len(relations) == 0 {
		return ""
	}
	byFile := make(map[string][]ai.OnboardRelationProposal)
	for _, r := range relations {
		byFile[r.File] = append(byFile[r.File], r)
	}
	files := make([]string, 0, len(byFile))
	for f := range byFile {
		files = append(files, f)
	}
	sort.Strings(files)

	var b strings.Builder
	for _, f := range files {
		fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", f, f)
		items := byFile[f]
		sort.Slice(items, func(i, j int) bool { return items[i].Line < items[j].Line })
		for _, it := range items {
			line := it.Line
			if line <= 0 {
				line = 1
			}
			fmt.Fprintf(&b, "@@ -%d,0 +%d,1 @@ %s\n+%s\n", line, line, it.Symbol, it.CommentLine)
		}
	}
	return b.String()
}

// @relation(SPEC-004)
// SaveOnboardDraftsToStore persists reviewed onboarding proposals into SQLite strictly as
// draft items (status="draft", temporary DRAFT-* keys) without approving or touching specs/.
func SaveOnboardDraftsToStore(ctx context.Context, st *db.Store, rep OnboardReport, createdBy string) ([]db.Item, error) {
	if st == nil {
		return nil, fmt.Errorf("store is nil")
	}
	if strings.TrimSpace(createdBy) == "" {
		createdBy = "onboard"
	}

	created := make([]db.Item, 0, len(rep.Stories)+len(rep.Requirements)+len(rep.Specs))
	idByTempKey := make(map[string]string)

	saveOne := func(d ai.OnboardDraftItem, itemType string) error {
		key := strings.TrimSpace(d.TempKey)
		if !strings.HasPrefix(strings.ToUpper(key), "DRAFT-") {
			key = "DRAFT-" + key
		}
		it, err := st.CreateItem(ctx, db.Item{
			Key:       key,
			ItemType:  itemType,
			Title:     d.Title,
			BodyMD:    d.BodyMD,
			Status:    "draft",
			Component: d.Component,
			CreatedBy: createdBy,
		})
		if err != nil {
			return err
		}
		idByTempKey[d.TempKey] = it.ID
		created = append(created, it)
		return nil
	}

	for _, s := range rep.Stories {
		if err := saveOne(s.OnboardDraftItem, "story"); err != nil {
			return nil, err
		}
	}
	for _, r := range rep.Requirements {
		if err := saveOne(r.OnboardDraftItem, "req"); err != nil {
			return nil, err
		}
		for _, pk := range r.ParentKeys {
			if pid, ok := idByTempKey[pk]; ok {
				_ = st.CreateLink(ctx, idByTempKey[r.TempKey], pid, "derives_from", createdBy)
			}
		}
	}
	for _, sp := range rep.Specs {
		if err := saveOne(sp.OnboardDraftItem, "spec"); err != nil {
			return nil, err
		}
		for _, pk := range sp.ParentKeys {
			if pid, ok := idByTempKey[pk]; ok {
				_ = st.CreateLink(ctx, idByTempKey[sp.TempKey], pid, "derives_from", createdBy)
			}
		}
	}
	return created, nil
}

// FormatOnboardReportJSON serializes OnboardReport as indented JSON.
func FormatOnboardReportJSON(rep OnboardReport) ([]byte, error) {
	return json.MarshalIndent(rep, "", "  ")
}

// FormatOnboardReportMarkdown renders OnboardReport as a human-reviewable Markdown preview.
func FormatOnboardReportMarkdown(rep OnboardReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 逆引きオンボーディング提案（ドラフト）: %s\n\n", rep.Inventory.RepoName)
	fmt.Fprintf(&b, "- **解析対象**: `%s` (mode: `%s`, 走査ファイル数: %d)\n", rep.RepoRoot, rep.Mode, rep.Inventory.ScannedFiles)
	fmt.Fprintf(&b, "- **生成ドラフト**: STORY %d / REQ %d / SPEC %d（EARS 準拠: %d/%d）\n",
		rep.Summary.TotalStories, rep.Summary.TotalReqs, rep.Summary.TotalSpecs, rep.Summary.EARSValidSpecs, rep.Summary.TotalSpecs)
	fmt.Fprintf(&b, "- **推奨 `@relation` 提案**: %d 件\n\n", rep.Summary.TotalRelations)

	b.WriteString("## ガードレール\n")
	for _, g := range rep.Guardrails {
		fmt.Fprintf(&b, "- %s\n", g)
	}
	b.WriteString("\n")

	b.WriteString("## STORY / REQ ドラフト案 (`status: draft`)\n")
	for _, s := range rep.Stories {
		fmt.Fprintf(&b, "- **%s** `[%s]` %s\n  - %s\n", s.TempKey, s.Status, s.Title, strings.ReplaceAll(s.BodyMD, "\n", " "))
	}
	for _, r := range rep.Requirements {
		fmt.Fprintf(&b, "- **%s** `[%s]` %s (親: %s)\n  - %s\n", r.TempKey, r.Status, r.Title, strings.Join(r.ParentKeys, ", "), strings.ReplaceAll(r.BodyMD, "\n", " "))
	}
	b.WriteString("\n")

	b.WriteString("## SPEC ドラフト案 & EARS 検証結果 (`status: draft`)\n")
	for _, sp := range rep.Specs {
		mark := "PASS"
		if !sp.EARS.Valid {
			mark = "FAIL"
		}
		fmt.Fprintf(&b, "### %s: %s (`%s` / EARS: **%s** — %s)\n\n", sp.TempKey, sp.Title, sp.Status, mark, sp.EARS.Summary)
		b.WriteString(sp.BodyMD)
		b.WriteString("\n\n")
	}

	b.WriteString("## 推奨 `@relation` 付与箇所（読み取り専用プレビュー）\n")
	if len(rep.Relations) == 0 {
		b.WriteString("- 該当候補なし\n")
	} else {
		b.WriteString("| SPEC案 | 種別 | ファイル:行 | シンボル | 提案コメント |\n|---|---|---|---|---|\n")
		for _, r := range rep.Relations {
			kind := "実装"
			if r.IsTest {
				kind = "テスト"
			}
			fmt.Fprintf(&b, "| `%s` | %s | `%s:%d` | `%s` | `%s` |\n", r.SpecKey, kind, r.File, r.Line, r.Symbol, r.CommentLine)
		}
		b.WriteString("\n### パッチプレビュー（自動適用されません）\n```diff\n")
		b.WriteString(rep.RelationPatchPreview)
		b.WriteString("```\n")
	}
	return b.String()
}
