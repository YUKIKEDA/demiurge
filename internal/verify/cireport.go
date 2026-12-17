package verify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"demiurge/internal/db"
)

// CIReportOptions configures `demi -ci-report` diff analysis and verification.
type CIReportOptions struct {
	RepoRoot     string
	SpecsDir     string
	BaseRef      string
	ChangedFiles []string // Optional explicit override; nil triggers git diff detection.
}

// CIImpactedSpec summarizes one SPEC impacted by the current diff along with its parent REQ/STORY chain.
type CIImpactedSpec struct {
	SpecKey         string   `json:"spec_key"`
	Title           string   `json:"title"`
	AssuranceStatus string   `json:"assurance_status"`
	REQKeys         []string `json:"req_keys"`
	StoryKeys       []string `json:"story_keys"`
	MatchedFiles    []string `json:"matched_files"`
	EARSValid       bool     `json:"ears_valid"`
	EARSSummary     string   `json:"ears_summary"`
	ImplCount       int      `json:"impl_count"`
	TestCount       int      `json:"test_count"`
}

// CIFinding represents a normalized verification diagnostic emitted in Markdown, JSON, and SARIF 2.1.0.
type CIFinding struct {
	RuleID  string `json:"rule_id"`
	Level   string `json:"level"` // error | warning
	Message string `json:"message"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	SpecKey string `json:"spec_key,omitempty"`
}

// CIReport is the structured result of `demi -ci-report`.
type CIReport struct {
	BaseRef              string           `json:"base_ref"`
	GitDiffAvailable     bool             `json:"git_diff_available"`
	GitDiffNote          string           `json:"git_diff_note,omitempty"`
	ChangedFiles         []string         `json:"changed_files"`
	ImpactedSpecs        []CIImpactedSpec `json:"impacted_specs"`
	UntaggedChangedFiles []string         `json:"untagged_changed_files"`
	Findings             []CIFinding      `json:"findings"`
	Summary              AssuranceSummary `json:"summary"`
	SelfCheck            SelfCheckReport  `json:"self_check"`
	Passed               bool             `json:"passed"`
}

// @relation(SPEC-006)
// @relation(SPEC-010)
// BuildCIReport computes git diff impact, structural/EARS/glossary self-check, and assurance KPIs.
func BuildCIReport(ctx context.Context, store *db.Store, opts CIReportOptions) (CIReport, error) {
	repoRoot := opts.RepoRoot
	if repoRoot == "" {
		repoRoot = "."
	}
	specsDir := opts.SpecsDir
	if specsDir == "" {
		specsDir = filepath.Join(repoRoot, "specs")
	}
	baseRef := strings.TrimSpace(opts.BaseRef)
	if baseRef == "" {
		baseRef = "origin/main"
	}

	selfCheck, err := CheckLocalRepo(ctx, store, repoRoot)
	if err != nil {
		return CIReport{}, err
	}

	engine := NewAssuranceEngine(store, specsDir, repoRoot)
	_ = engine.ScanStatic()
	assuranceRep, err := engine.BuildReport(ctx)
	if err != nil {
		return CIReport{}, err
	}

	var changedFiles []string
	gitAvail := true
	gitNote := ""
	if opts.ChangedFiles != nil {
		changedFiles = normalizePaths(opts.ChangedFiles)
	} else {
		changedFiles, gitAvail, gitNote = gitDiffChangedFiles(ctx, repoRoot, baseRef)
	}

	// Build lookup maps from AssuranceReport
	specByKey := make(map[string]SpecAssurance)
	storyByReq := make(map[string][]string)
	for _, rq := range assuranceRep.Requirements {
		storyByReq[rq.Req.Key] = append([]string{}, rq.StoryKeys...)
		for _, sp := range rq.Specs {
			specByKey[sp.Spec.Key] = sp
		}
	}
	for _, sp := range assuranceRep.UnlinkedSpecs {
		specByKey[sp.Spec.Key] = sp
	}

	// Map changed files -> impacted SPEC keys
	matchedFilesBySpec := make(map[string][]string)
	taggedChanged := make(map[string]struct{})
	changedSet := make(map[string]struct{}, len(changedFiles))
	for _, f := range changedFiles {
		changedSet[f] = struct{}{}
	}

	for key, sa := range specByKey {
		for _, ev := range sa.Implementations {
			evFile := filepath.ToSlash(strings.TrimPrefix(ev.File, "./"))
			if _, ok := changedSet[evFile]; ok {
				matchedFilesBySpec[key] = appendUnique(matchedFilesBySpec[key], evFile)
				taggedChanged[evFile] = struct{}{}
			}
		}
		for _, ev := range sa.Tests {
			evFile := filepath.ToSlash(strings.TrimPrefix(ev.File, "./"))
			if _, ok := changedSet[evFile]; ok {
				matchedFilesBySpec[key] = appendUnique(matchedFilesBySpec[key], evFile)
				taggedChanged[evFile] = struct{}{}
			}
		}
	}

	// Also detect directly edited spec Markdown files under specs/
	for _, f := range changedFiles {
		if !strings.HasSuffix(strings.ToLower(f), ".md") {
			continue
		}
		fullPath := filepath.Join(repoRoot, filepath.FromSlash(f))
		raw, readErr := os.ReadFile(fullPath)
		if readErr != nil {
			continue
		}
		fm, _, parseErr := ParseMarkdownSpec(raw)
		if parseErr == nil && fm.Key != "" {
			if _, ok := specByKey[fm.Key]; ok {
				matchedFilesBySpec[fm.Key] = appendUnique(matchedFilesBySpec[fm.Key], f)
				taggedChanged[f] = struct{}{}
			}
		}
	}

	impactedKeys := make([]string, 0, len(matchedFilesBySpec))
	for k := range matchedFilesBySpec {
		impactedKeys = append(impactedKeys, k)
	}
	sort.Strings(impactedKeys)

	impactedSpecs := make([]CIImpactedSpec, 0, len(impactedKeys))
	for _, k := range impactedKeys {
		sa := specByKey[k]
		storyKeys := make([]string, 0)
		for _, rk := range sa.REQKeys {
			for _, sk := range storyByReq[rk] {
				storyKeys = appendUnique(storyKeys, sk)
			}
		}
		sort.Strings(storyKeys)
		files := matchedFilesBySpec[k]
		sort.Strings(files)
		impactedSpecs = append(impactedSpecs, CIImpactedSpec{
			SpecKey:         sa.Spec.Key,
			Title:           sa.Spec.Title,
			AssuranceStatus: sa.AssuranceStatus,
			REQKeys:         sa.REQKeys,
			StoryKeys:       storyKeys,
			MatchedFiles:    files,
			EARSValid:       sa.EARS.Valid,
			EARSSummary:     sa.EARS.Summary,
			ImplCount:       len(sa.Implementations),
			TestCount:       len(sa.Tests),
		})
	}

	untagged := make([]string, 0)
	for _, f := range changedFiles {
		if !isScannableSource(filepath.Base(f)) {
			continue
		}
		if _, ok := taggedChanged[f]; !ok {
			untagged = append(untagged, f)
		}
	}
	sort.Strings(untagged)

	findings := collectCIFindings(selfCheck, specByKey)

	return CIReport{
		BaseRef:              baseRef,
		GitDiffAvailable:     gitAvail,
		GitDiffNote:          gitNote,
		ChangedFiles:         changedFiles,
		ImpactedSpecs:        impactedSpecs,
		UntaggedChangedFiles: untagged,
		Findings:             findings,
		Summary:              assuranceRep.Summary,
		SelfCheck:            selfCheck,
		Passed:               selfCheck.AllPassed,
	}, nil
}

func collectCIFindings(sc SelfCheckReport, specByKey map[string]SpecAssurance) []CIFinding {
	findings := make([]CIFinding, 0)

	for _, sp := range sc.Specs {
		if !sp.Passed {
			ruleID := "DEMI-SPEC-COVERAGE"
			if !sp.EARSValid {
				ruleID = "DEMI-EARS-LINT"
			}
			findings = append(findings, CIFinding{
				RuleID:  ruleID,
				Level:   "error",
				Message: fmt.Sprintf("%s (%s): %s", sp.SpecKey, sp.Title, sp.Reason),
				File:    fmt.Sprintf("specs/spec/%s.md", strings.ToLower(sp.SpecKey)),
				Line:    1,
				SpecKey: sp.SpecKey,
			})
		}
		// Surface EARS warnings even if spec passed
		if sa, ok := specByKey[sp.SpecKey]; ok {
			for _, cl := range sa.EARS.Clauses {
				for _, iss := range cl.Issues {
					if iss.Severity == "warning" {
						findings = append(findings, CIFinding{
							RuleID:  "DEMI-EARS-" + iss.Code,
							Level:   "warning",
							Message: fmt.Sprintf("%s %s: %s", sp.SpecKey, cl.ID, iss.Message),
							File:    fmt.Sprintf("specs/spec/%s.md", strings.ToLower(sp.SpecKey)),
							Line:    1,
							SpecKey: sp.SpecKey,
						})
					}
				}
			}
		}
	}

	for _, orphan := range sc.OrphanKeys {
		findings = append(findings, CIFinding{
			RuleID:  "DEMI-ORPHAN-RELATION",
			Level:   "error",
			Message: fmt.Sprintf("仕様DBに存在しない孤立 @relation(%s) タグが検出されました", orphan),
			SpecKey: orphan,
		})
	}

	for _, gv := range sc.GlossaryViolations {
		findings = append(findings, CIFinding{
			RuleID:  "DEMI-GLOSSARY",
			Level:   "error",
			Message: gv.Message,
			File:    gv.File,
			Line:    gv.Line,
			SpecKey: "SPEC-011",
		})
	}

	return findings
}

func gitDiffChangedFiles(ctx context.Context, repoRoot, baseRef string) ([]string, bool, string) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return []string{}, false, "git コマンドが見つからないため差分解析をスキップしました"
	}
	if _, statErr := os.Stat(filepath.Join(repoRoot, ".git")); statErr != nil {
		return []string{}, false, ".git ディレクトリが見つからないため差分解析をスキップしました"
	}

	runDiff := func(args ...string) ([]string, error) {
		cmd := exec.CommandContext(ctx, gitBin, append([]string{"-C", repoRoot}, args...)...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr != nil {
			return nil, fmt.Errorf("%w: %s", runErr, strings.TrimSpace(stderr.String()))
		}
		lines := strings.Split(strings.ReplaceAll(stdout.String(), "\r\n", "\n"), "\n")
		return normalizePaths(lines), nil
	}

	if files, diffErr := runDiff("diff", "--name-only", baseRef+"...HEAD"); diffErr == nil {
		return files, true, ""
	}
	if files, diffErr := runDiff("diff", "--name-only", "HEAD~1..HEAD"); diffErr == nil {
		return files, true, fmt.Sprintf("ベース参照 %q が見つからないため HEAD~1..HEAD を使用しました", baseRef)
	}
	return []string{}, false, fmt.Sprintf("git diff (%s...HEAD) を取得できなかったため全体自己検証のみ実行しました", baseRef)
}

func normalizePaths(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, raw := range in {
		p := filepath.ToSlash(strings.TrimSpace(strings.TrimPrefix(raw, "./")))
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// FormatCIReportMarkdown renders a concise Markdown summary suitable for $GITHUB_STEP_SUMMARY or PR comments.
func FormatCIReportMarkdown(rep CIReport) string {
	var b strings.Builder
	statusLabel := "PASS"
	if !rep.Passed {
		statusLabel = "FAIL"
	}
	fmt.Fprintf(&b, "## Demiurge CI Assurance Report — %s\n\n", statusLabel)
	fmt.Fprintf(&b, "| 指標 | 結果 |\n| --- | --- |\n")
	fmt.Fprintf(&b, "| Self-Check 判定 | **%s** (%d specs) |\n", statusLabel, len(rep.SelfCheck.Specs))
	fmt.Fprintf(&b, "| 品質保証スコア | **%.1f%%** |\n", rep.Summary.AssuranceScore)
	fmt.Fprintf(&b, "| EARS 厳格準拠 | %d / %d |\n", rep.Summary.EARSValidSpecs, rep.Summary.TotalSpecs)
	fmt.Fprintf(&b, "| 実装カバレッジ | %d / %d |\n", rep.Summary.ImplCovered, rep.Summary.TotalSpecs)
	fmt.Fprintf(&b, "| テストカバレッジ | %d / %d |\n", rep.Summary.TestCovered, rep.Summary.TotalSpecs)
	fmt.Fprintf(&b, "| 変更ファイル数 (`%s`) | %d |\n\n", rep.BaseRef, len(rep.ChangedFiles))

	if rep.GitDiffNote != "" {
		fmt.Fprintf(&b, "> ℹ️ %s\n\n", rep.GitDiffNote)
	}

	b.WriteString("### 変更差分から影響を受ける仕様 (SPEC → REQ → STORY)\n\n")
	if len(rep.ImpactedSpecs) == 0 {
		b.WriteString("変更ファイルに紐づく `@relation` 仕様はありませんでした。\n\n")
	} else {
		b.WriteString("| SPEC | タイトル | 親 REQ / STORY | EARS | 該当変更ファイル |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, sp := range rep.ImpactedSpecs {
			parents := append([]string{}, sp.REQKeys...)
			parents = append(parents, sp.StoryKeys...)
			parentStr := "-"
			if len(parents) > 0 {
				parentStr = strings.Join(parents, ", ")
			}
			earsMark := "OK"
			if !sp.EARSValid {
				earsMark = "FAIL"
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s | `%s` |\n",
				sp.SpecKey, sp.Title, parentStr, earsMark, strings.Join(sp.MatchedFiles, "`, `"))
		}
		b.WriteString("\n")
	}

	if len(rep.UntaggedChangedFiles) > 0 {
		b.WriteString("### `@relation` 未付与の変更ソースファイル\n\n")
		for _, f := range rep.UntaggedChangedFiles {
			fmt.Fprintf(&b, "- `%s`\n", f)
		}
		b.WriteString("\n")
	}

	if len(rep.Findings) > 0 {
		b.WriteString("### 指摘事項 (Findings)\n\n")
		for _, fd := range rep.Findings {
			loc := ""
			if fd.File != "" {
				if fd.Line > 0 {
					loc = fmt.Sprintf(" (`%s:%d`)", fd.File, fd.Line)
				} else {
					loc = fmt.Sprintf(" (`%s`)", fd.File)
				}
			}
			fmt.Fprintf(&b, "- **[%s] `%s`**%s: %s\n", strings.ToUpper(fd.Level), fd.RuleID, loc, fd.Message)
		}
		b.WriteString("\n")
	}

	return b.String()
}

// FormatCIReportJSON encodes CIReport as indented JSON.
func FormatCIReportJSON(rep CIReport) ([]byte, error) {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// FormatCIReportSARIF encodes CIReport findings into SARIF 2.1.0 for GitHub Code Scanning / PR annotations.
func FormatCIReportSARIF(rep CIReport) ([]byte, error) {
	ruleSeen := make(map[string]struct{})
	rules := make([]map[string]any, 0)
	results := make([]map[string]any, 0, len(rep.Findings))

	for _, fd := range rep.Findings {
		if _, ok := ruleSeen[fd.RuleID]; !ok {
			ruleSeen[fd.RuleID] = struct{}{}
			rules = append(rules, map[string]any{
				"id":               fd.RuleID,
				"shortDescription": map[string]string{"text": fd.RuleID},
			})
		}
		level := fd.Level
		if level != "error" && level != "warning" && level != "note" {
			level = "warning"
		}
		res := map[string]any{
			"ruleId":  fd.RuleID,
			"level":   level,
			"message": map[string]string{"text": fd.Message},
		}
		if fd.File != "" {
			line := fd.Line
			if line <= 0 {
				line = 1
			}
			res["locations"] = []map[string]any{{
				"physicalLocation": map[string]any{
					"artifactLocation": map[string]string{"uri": filepath.ToSlash(fd.File)},
					"region":           map[string]int{"startLine": line},
				},
			}}
		}
		results = append(results, res)
	}

	sarif := map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": []map[string]any{{
			"tool": map[string]any{
				"driver": map[string]any{
					"name":           "Demiurge",
					"informationUri": "https://github.com/YUKIKEDA/demiurge",
					"rules":          rules,
				},
			},
			"results": results,
		}},
	}

	b, err := json.MarshalIndent(sarif, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
