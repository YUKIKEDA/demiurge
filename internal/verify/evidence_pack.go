package verify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"os/exec"
	"sort"
	"strings"
	"time"

	"demiurge/internal/db"
)

// EvidencePackOptions configures frozen Release Quality Certificate generation.
type EvidencePackOptions struct {
	Title           string
	MilestoneNumber int
	MilestoneTitle  string
	FilterKeys      []string
	RunLiveTests    bool
}

// EvidencePack is a frozen, audit-ready release quality certificate capturing
// commit SHA, Product Charter, STORY/REQ/SPEC/ADR full text, EARS lint,
// @relation code/test evidence, live test outcomes, and unresolved warnings.
type EvidencePack struct {
	SchemaVersion      string              `json:"schema_version"`
	Title              string              `json:"title"`
	GeneratedAt        string              `json:"generated_at"`
	CommitSHA          string              `json:"commit_sha"`
	CommitShortSHA     string              `json:"commit_short_sha"`
	CommitBranch       string              `json:"commit_branch,omitempty"`
	MilestoneNumber    int                 `json:"milestone_number,omitempty"`
	MilestoneTitle     string              `json:"milestone_title,omitempty"`
	Product            ProductCharter      `json:"product"`
	Summary            AssuranceSummary    `json:"summary"`
	LiveRunStatus      string              `json:"live_run_status"`
	LiveRunDurationMS  float64             `json:"live_run_duration_ms"`
	LastLiveRunAt      string              `json:"last_live_run_at,omitempty"`
	Stories            []db.Item           `json:"stories"`
	Requirements       []db.Item           `json:"requirements"`
	Specs              []SpecAssurance     `json:"specs"`
	ADRs               []db.Item           `json:"adrs"`
	OrphanKeys         []string            `json:"orphan_keys"`
	GlossaryViolations []GlossaryViolation `json:"glossary_violations"`
	Warnings           []string            `json:"warnings"`
	AllPassed          bool                `json:"all_passed"`
}

// @relation(SPEC-008)
// @relation(SPEC-010)
// @relation(SPEC-014)
// @relation(SPEC-022)
// BuildEvidencePack constructs a frozen EvidencePack snapshot from AssuranceEngine.
func BuildEvidencePack(ctx context.Context, engine *AssuranceEngine, opts EvidencePackOptions) (EvidencePack, error) {
	if engine == nil {
		return EvidencePack{}, fmt.Errorf("assurance engine is nil")
	}
	if opts.RunLiveTests {
		if err := engine.RunLiveVerification(ctx); err != nil {
			return EvidencePack{}, err
		}
	} else {
		engine.mu.RLock()
		neverScanned := engine.lastStaticScanAt.IsZero()
		engine.mu.RUnlock()
		if neverScanned {
			if err := engine.ScanStatic(); err != nil {
				return EvidencePack{}, err
			}
		}
	}

	rep, err := engine.BuildReport(ctx)
	if err != nil {
		return EvidencePack{}, err
	}

	commitSHA, branch := resolveGitHead(ctx, engine.RepoRoot)
	shortSHA := commitSHA
	if len(shortSHA) > 7 && commitSHA != "unknown" {
		shortSHA = shortSHA[:7]
	}

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		switch {
		case strings.TrimSpace(opts.MilestoneTitle) != "":
			title = fmt.Sprintf("%s — リリース品質証明書 (Evidence Pack)", strings.TrimSpace(opts.MilestoneTitle))
		case rep.Product.Name != "":
			title = fmt.Sprintf("%s — リリース品質証明書 (Evidence Pack)", rep.Product.Name)
		default:
			title = "リリース品質証明書 (Evidence Pack)"
		}
	}

	filterSet := make(map[string]struct{}, len(opts.FilterKeys))
	for _, k := range opts.FilterKeys {
		u := strings.ToUpper(strings.TrimSpace(k))
		if u != "" {
			filterSet[u] = struct{}{}
		}
	}

	storyByKey := make(map[string]db.Item)
	reqByKey := make(map[string]db.Item)
	specByKey := make(map[string]SpecAssurance)
	adrByKey := make(map[string]db.Item)

	addSpec := func(sa SpecAssurance) {
		specByKey[sa.Spec.Key] = sa
	}
	for _, st := range rep.Stories {
		storyMatched := len(filterSet) == 0
		if !storyMatched {
			_, storyMatched = filterSet[strings.ToUpper(st.Story.Key)]
		}
		anyChildInStory := false
		for _, rq := range st.Requirements {
			reqMatched := storyMatched
			if !reqMatched {
				_, reqMatched = filterSet[strings.ToUpper(rq.Req.Key)]
			}
			anySpecInReq := false
			for _, sp := range rq.Specs {
				_, spMatched := filterSet[strings.ToUpper(sp.Spec.Key)]
				if reqMatched || spMatched {
					addSpec(sp)
					anySpecInReq = true
				}
			}
			if reqMatched || anySpecInReq {
				reqByKey[rq.Req.Key] = rq.Req
				for _, adr := range rq.ADRs {
					adrByKey[adr.Key] = adr
				}
				anyChildInStory = true
			}
		}
		if storyMatched || anyChildInStory {
			storyByKey[st.Story.Key] = st.Story
		}
	}
	for _, rq := range rep.DirectRequirements {
		reqMatched := len(filterSet) == 0
		if !reqMatched {
			_, reqMatched = filterSet[strings.ToUpper(rq.Req.Key)]
		}
		anySpecInReq := false
		for _, sp := range rq.Specs {
			_, spMatched := filterSet[strings.ToUpper(sp.Spec.Key)]
			if reqMatched || spMatched {
				addSpec(sp)
				anySpecInReq = true
			}
		}
		if reqMatched || anySpecInReq {
			reqByKey[rq.Req.Key] = rq.Req
			for _, adr := range rq.ADRs {
				adrByKey[adr.Key] = adr
			}
		}
	}
	for _, sp := range rep.UnlinkedSpecs {
		if len(filterSet) == 0 {
			addSpec(sp)
		} else if _, ok := filterSet[strings.ToUpper(sp.Spec.Key)]; ok {
			addSpec(sp)
		}
	}
	// Also include standalone ADRs when unfiltered or explicitly requested.
	if allItems, listErr := engine.Store.ListItems(ctx, "adr", "", ""); listErr == nil {
		for _, adr := range allItems {
			if len(filterSet) == 0 {
				adrByKey[adr.Key] = adr
			} else if _, ok := filterSet[strings.ToUpper(adr.Key)]; ok {
				adrByKey[adr.Key] = adr
			}
		}
	}

	stories := sortItemsMap(storyByKey)
	reqs := sortItemsMap(reqByKey)
	adrs := sortItemsMap(adrByKey)
	specs := make([]SpecAssurance, 0, len(specByKey))
	for _, sp := range specByKey {
		specs = append(specs, sp)
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Spec.Key < specs[j].Spec.Key })

	glossaryViolations, _ := CheckGlossaryCompliance(engine.RepoRoot, engine.SpecsDir)
	if glossaryViolations == nil {
		glossaryViolations = []GlossaryViolation{}
	}

	// Recompute summary scoped to the selected items.
	summary := AssuranceSummary{
		TotalStories: len(stories),
		TotalReqs:    len(reqs),
		TotalSpecs:   len(specs),
		TotalADRs:    len(adrs),
	}
	warnings := make([]string, 0)
	livePassedSpecs := 0
	allPassed := true

	for _, sp := range specs {
		if sp.EARS.Valid {
			summary.EARSValidSpecs++
		} else {
			allPassed = false
		}
		for _, cl := range sp.EARS.Clauses {
			for _, iss := range cl.Issues {
				sev := "EARS Warning"
				if iss.Severity == "error" {
					sev = "EARS Error"
				}
				warnings = append(warnings, fmt.Sprintf("[%s] %s (%s/%s): %s", sev, sp.Spec.Key, cl.ID, iss.Code, iss.Message))
			}
		}
		if !sp.EARS.Valid && len(sp.EARS.Clauses) == 0 && strings.TrimSpace(sp.EARS.Summary) != "" {
			warnings = append(warnings, fmt.Sprintf("[EARS Error] %s: %s", sp.Spec.Key, sp.EARS.Summary))
		}
		if len(sp.Implementations) > 0 {
			summary.ImplCovered++
		} else {
			allPassed = false
			warnings = append(warnings, fmt.Sprintf("[Missing Impl] %s: @relation 実装証跡がありません", sp.Spec.Key))
		}
		if len(sp.Tests) > 0 {
			summary.TestCovered++
		} else {
			allPassed = false
			warnings = append(warnings, fmt.Sprintf("[Missing Test] %s: @relation テスト証跡がありません", sp.Spec.Key))
		}
		allTestsPass := len(sp.Tests) > 0
		for _, ts := range sp.Tests {
			summary.LiveTestsTotal++
			switch ts.Status {
			case "pass":
				summary.LiveTestsPassed++
			case "fail":
				summary.LiveTestsFailed++
				allTestsPass = false
				allPassed = false
				warnings = append(warnings, fmt.Sprintf("[Test Failed] %s (%s): %s", sp.Spec.Key, ts.Symbol, ts.File))
			default:
				allTestsPass = false
			}
		}
		if allTestsPass {
			livePassedSpecs++
		}
	}

	if summary.TotalSpecs > 0 {
		var pts float64
		if rep.LiveRunStatus == "passed" || rep.LiveRunStatus == "failed" {
			pts = float64(summary.EARSValidSpecs+summary.ImplCovered+summary.TestCovered+livePassedSpecs) / float64(summary.TotalSpecs*4)
		} else {
			pts = float64(summary.EARSValidSpecs+summary.ImplCovered+summary.TestCovered) / float64(summary.TotalSpecs*3)
		}
		summary.AssuranceScore = float64(int(pts*1000+0.5)) / 10
	}

	if len(rep.OrphanKeys) > 0 {
		allPassed = false
		warnings = append(warnings, fmt.Sprintf("[Orphan @relation] 未登録のキー参照: %s", strings.Join(rep.OrphanKeys, ", ")))
	}
	for _, gv := range glossaryViolations {
		allPassed = false
		warnings = append(warnings, fmt.Sprintf("[Glossary] %s", gv.Message))
	}

	orphans := rep.OrphanKeys
	if orphans == nil {
		orphans = []string{}
	}

	return EvidencePack{
		SchemaVersion:      "1.0",
		Title:              title,
		GeneratedAt:        time.Now().UTC().Format(time.RFC3339),
		CommitSHA:          commitSHA,
		CommitShortSHA:     shortSHA,
		CommitBranch:       branch,
		MilestoneNumber:    opts.MilestoneNumber,
		MilestoneTitle:     strings.TrimSpace(opts.MilestoneTitle),
		Product:            rep.Product,
		Summary:            summary,
		LiveRunStatus:      rep.LiveRunStatus,
		LiveRunDurationMS:  rep.LiveRunDurationMS,
		LastLiveRunAt:      rep.LastLiveRunAt,
		Stories:            stories,
		Requirements:       reqs,
		Specs:              specs,
		ADRs:               adrs,
		OrphanKeys:         orphans,
		GlossaryViolations: glossaryViolations,
		Warnings:           warnings,
		AllPassed:          allPassed,
	}, nil
}

func sortItemsMap(m map[string]db.Item) []db.Item {
	out := make([]db.Item, 0, len(m))
	for _, it := range m {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func resolveGitHead(ctx context.Context, repoRoot string) (sha string, branch string) {
	sha = "unknown"
	if strings.TrimSpace(repoRoot) == "" {
		return sha, ""
	}
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return sha, ""
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, gitBin, "rev-parse", "HEAD")
	cmd.Dir = repoRoot
	if out, err := cmd.Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			sha = s
		}
	}

	bCmd := exec.CommandContext(runCtx, gitBin, "rev-parse", "--abbrev-ref", "HEAD")
	bCmd.Dir = repoRoot
	if out, err := bCmd.Output(); err == nil {
		branch = strings.TrimSpace(string(out))
	}
	return sha, branch
}

// FormatEvidencePackJSON serializes the EvidencePack as indented JSON.
func FormatEvidencePackJSON(pack EvidencePack) ([]byte, error) {
	return json.MarshalIndent(pack, "", "  ")
}

// FormatEvidencePackMarkdown renders the EvidencePack as a standalone audit Markdown document.
func FormatEvidencePackMarkdown(pack EvidencePack) string {
	var b strings.Builder
	verdict := "PASS"
	if !pack.AllPassed {
		verdict = "WARNING / ATTENTION REQUIRED"
	}

	fmt.Fprintf(&b, "# %s\n\n", pack.Title)
	fmt.Fprintf(&b, "- **総合判定**: %s\n", verdict)
	fmt.Fprintf(&b, "- **生成日時 (UTC)**: `%s`\n", pack.GeneratedAt)
	fmt.Fprintf(&b, "- **対象コミット SHA**: `%s`", pack.CommitSHA)
	if pack.CommitBranch != "" {
		fmt.Fprintf(&b, " (branch: `%s`)", pack.CommitBranch)
	}
	b.WriteString("\n")
	if pack.MilestoneTitle != "" {
		fmt.Fprintf(&b, "- **対象マイルストーン**: %s (#%d)\n", pack.MilestoneTitle, pack.MilestoneNumber)
	}
	fmt.Fprintf(&b, "- **ライブテスト状態**: `%s` (実行時間: `%.1f ms`)\n\n", pack.LiveRunStatus, pack.LiveRunDurationMS)

	b.WriteString("## 1. Product Charter\n\n")
	fmt.Fprintf(&b, "- **プロダクト名**: %s", pack.Product.Name)
	if pack.Product.Version != "" {
		fmt.Fprintf(&b, " (v%s)", pack.Product.Version)
	}
	b.WriteString("\n")
	if pack.Product.Tagline != "" {
		fmt.Fprintf(&b, "- **タグライン**: %s\n", pack.Product.Tagline)
	}
	if pack.Product.Purpose != "" {
		fmt.Fprintf(&b, "\n%s\n", pack.Product.Purpose)
	}
	if len(pack.Product.Principles) > 0 {
		b.WriteString("\n### 設計原則\n")
		for _, p := range pack.Product.Principles {
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	b.WriteString("\n")

	b.WriteString("## 2. 品質保証サマリー (KPI)\n\n")
	b.WriteString("| 指標 | 値 |\n")
	b.WriteString("|---|---|\n")
	fmt.Fprintf(&b, "| 品質保証スコア | %.1f%% |\n", pack.Summary.AssuranceScore)
	fmt.Fprintf(&b, "| ストーリー / 要件 / 仕様 / ADR | %d / %d / %d / %d |\n",
		pack.Summary.TotalStories, pack.Summary.TotalReqs, pack.Summary.TotalSpecs, pack.Summary.TotalADRs)
	fmt.Fprintf(&b, "| EARS 構文準拠仕様 | %d / %d |\n", pack.Summary.EARSValidSpecs, pack.Summary.TotalSpecs)
	fmt.Fprintf(&b, "| `@relation` 実装カバレッジ | %d / %d |\n", pack.Summary.ImplCovered, pack.Summary.TotalSpecs)
	fmt.Fprintf(&b, "| `@relation` テストカバレッジ | %d / %d |\n", pack.Summary.TestCovered, pack.Summary.TotalSpecs)
	fmt.Fprintf(&b, "| ライブテスト実測 (PASS / FAIL / TOTAL) | %d / %d / %d |\n\n",
		pack.Summary.LiveTestsPassed, pack.Summary.LiveTestsFailed, pack.Summary.LiveTestsTotal)

	b.WriteString("## 3. 未解決警告・指摘一覧\n\n")
	if len(pack.Warnings) == 0 {
		b.WriteString("未解決の警告・違反はありません。\n\n")
	} else {
		for _, w := range pack.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
		b.WriteString("\n")
	}

	b.WriteString("## 4. `@relation` 実装・テスト証跡対応表\n\n")
	b.WriteString("| SPEC | ステータス | EARS | 実装シンボル (`file:line`) | テスト結果 (`symbol` / `duration_ms`) |\n")
	b.WriteString("|---|---|---|---|---|\n")
	for _, sp := range pack.Specs {
		implParts := make([]string, 0, len(sp.Implementations))
		for _, im := range sp.Implementations {
			implParts = append(implParts, fmt.Sprintf("`%s` (`%s:%d`)", im.Symbol, im.File, im.Line))
		}
		testParts := make([]string, 0, len(sp.Tests))
		for _, ts := range sp.Tests {
			testParts = append(testParts, fmt.Sprintf("`%s` [%s, %.1fms] (`%s:%d`)", ts.Symbol, ts.Status, ts.DurationMS, ts.File, ts.Line))
		}
		implStr := "-"
		if len(implParts) > 0 {
			implStr = strings.Join(implParts, "<br>")
		}
		testStr := "-"
		if len(testParts) > 0 {
			testStr = strings.Join(testParts, "<br>")
		}
		earsMark := "OK"
		if !sp.EARS.Valid {
			earsMark = "NG"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s (%d clauses) | %s | %s |\n",
			sp.Spec.Key, sp.AssuranceStatus, earsMark, len(sp.EARS.Clauses), implStr, testStr)
	}
	b.WriteString("\n")

	if len(pack.Stories) > 0 {
		b.WriteString("## 5. 対象ユーザーストーリー (STORY) 全文\n\n")
		for _, st := range pack.Stories {
			fmt.Fprintf(&b, "### %s: %s\n\n%s\n\n", st.Key, st.Title, strings.TrimSpace(st.BodyMD))
		}
	}

	if len(pack.Requirements) > 0 {
		b.WriteString("## 6. 対象要件 (REQ) 全文\n\n")
		for _, rq := range pack.Requirements {
			fmt.Fprintf(&b, "### %s: %s\n\n%s\n\n", rq.Key, rq.Title, strings.TrimSpace(rq.BodyMD))
		}
	}

	if len(pack.Specs) > 0 {
		b.WriteString("## 7. 対象外部仕様 (SPEC) 全文・EARS 検証詳細\n\n")
		for _, sp := range pack.Specs {
			fmt.Fprintf(&b, "### %s: %s\n\n", sp.Spec.Key, sp.Spec.Title)
			fmt.Fprintf(&b, "- **ステータス**: `%s` / **コンポーネント**: `%s` / **保証状態**: `%s`\n", sp.Spec.Status, sp.Spec.Component, sp.AssuranceStatus)
			fmt.Fprintf(&b, "- **EARS 検証**: %s\n\n", sp.EARS.Summary)
			if strings.TrimSpace(sp.Spec.BodyMD) != "" {
				b.WriteString(strings.TrimSpace(sp.Spec.BodyMD) + "\n\n")
			}
		}
	}

	if len(pack.ADRs) > 0 {
		b.WriteString("## 8. アーキテクチャ決定記録 (ADR) 全文\n\n")
		for _, adr := range pack.ADRs {
			fmt.Fprintf(&b, "### %s: %s\n\n%s\n\n", adr.Key, adr.Title, strings.TrimSpace(adr.BodyMD))
		}
	}

	return b.String()
}

var evidencePackHTMLTmpl = template.Must(template.New("evidence_pack").Funcs(template.FuncMap{
	"fmtMS": func(v float64) string {
		return fmt.Sprintf("%.1f ms", v)
	},
	"fmtPct": func(v float64) string {
		return fmt.Sprintf("%.1f%%", v)
	},
	"join": strings.Join,
}).Parse(`<!DOCTYPE html>
<html lang="ja">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>{{.Title}}</title>
<style>
  :root {
    --bg: #0d1117;
    --panel: #161b22;
    --elev: #1f2630;
    --border: #30363d;
    --text: #e6edf3;
    --muted: #8b949e;
    --ok: #3fb950;
    --warn: #d29922;
    --ng: #f85149;
    --info: #58a6ff;
    --mono: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    --sans: system-ui, -apple-system, "Segoe UI", "Hiragino Sans", "Yu Gothic UI", sans-serif;
  }
  @media print {
    :root {
      --bg: #ffffff;
      --panel: #ffffff;
      --elev: #f6f8fa;
      --border: #d0d7de;
      --text: #1f2328;
      --muted: #57606a;
    }
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    padding: 28px 20px 60px;
    background: var(--bg);
    color: var(--text);
    font-family: var(--sans);
    line-height: 1.6;
  }
  .container {
    max-width: 1120px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    gap: 20px;
  }
  .cert-header {
    background: var(--panel);
    border: 1px solid var(--border);
    border-top: 4px solid {{if .AllPassed}}var(--ok){{else}}var(--warn){{end}};
    border-radius: 10px;
    padding: 22px 24px;
  }
  .cert-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 16px;
    flex-wrap: wrap;
  }
  .cert-title {
    margin: 0 0 8px;
    font-size: 22px;
    font-weight: 700;
  }
  .meta-grid {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 18px;
    font-size: 12.5px;
    color: var(--muted);
  }
  .meta-grid code {
    font-family: var(--mono);
    color: var(--text);
    background: var(--elev);
    padding: 1px 6px;
    border-radius: 4px;
    border: 1px solid var(--border);
  }
  .badge {
    display: inline-block;
    font-size: 11.5px;
    font-weight: 700;
    padding: 2px 8px;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--elev);
    color: var(--text);
  }
  .badge.ok { color: var(--ok); border-color: rgba(63, 185, 80, 0.45); background: rgba(63, 185, 80, 0.12); }
  .badge.warn { color: var(--warn); border-color: rgba(210, 153, 34, 0.45); background: rgba(210, 153, 34, 0.12); }
  .badge.ng { color: var(--ng); border-color: rgba(248, 81, 73, 0.45); background: rgba(248, 81, 73, 0.12); }
  .badge.info { color: var(--info); border-color: rgba(88, 166, 255, 0.45); background: rgba(88, 166, 255, 0.12); }
  .kpi-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
    gap: 12px;
  }
  .kpi-card {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 14px 16px;
  }
  .kpi-label { font-size: 12px; color: var(--muted); }
  .kpi-val { font-size: 24px; font-weight: 700; font-family: var(--mono); margin: 4px 0; }
  .kpi-sub { font-size: 11.5px; color: var(--muted); }
  section.card {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 18px 20px;
  }
  section.card h2 {
    margin: 0 0 12px;
    font-size: 16px;
    border-bottom: 1px solid var(--border);
    padding-bottom: 8px;
  }
  .warn-box {
    background: rgba(210, 153, 34, 0.08);
    border: 1px solid rgba(210, 153, 34, 0.35);
    border-radius: 8px;
    padding: 12px 14px;
  }
  .warn-box ul { margin: 0; padding-left: 20px; font-size: 13px; }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
  }
  th, td {
    text-align: left;
    padding: 8px 10px;
    border-bottom: 1px solid var(--border);
    vertical-align: top;
  }
  th { color: var(--muted); font-weight: 600; background: var(--elev); }
  code { font-family: var(--mono); font-size: 12px; }
  .ev-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  details.item-block {
    background: var(--elev);
    border: 1px solid var(--border);
    border-radius: 8px;
    margin-bottom: 10px;
    overflow: hidden;
  }
  details.item-block summary {
    padding: 10px 14px;
    cursor: pointer;
    font-weight: 600;
    font-size: 13.5px;
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .item-body {
    padding: 12px 16px 14px;
    border-top: 1px solid var(--border);
    background: var(--panel);
  }
  pre.md-body {
    white-space: pre-wrap;
    word-break: break-word;
    margin: 0;
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.55;
    color: var(--text);
    background: var(--elev);
    padding: 10px 12px;
    border-radius: 6px;
    border: 1px solid var(--border);
  }
  .footer {
    text-align: center;
    font-size: 11.5px;
    color: var(--muted);
    margin-top: 12px;
  }
</style>
</head>
<body>
<div class="container">
  <header class="cert-header">
    <div class="cert-top">
      <div>
        <h1 class="cert-title">{{.Title}}</h1>
        <div class="meta-grid">
          <span>生成日時 (UTC): <code>{{.GeneratedAt}}</code></span>
          <span>対象コミット: <code>{{.CommitSHA}}</code>{{if .CommitBranch}} (<code>{{.CommitBranch}}</code>){{end}}</span>
          {{if .MilestoneTitle}}<span>マイルストーン: <code>{{.MilestoneTitle}} (#{{.MilestoneNumber}})</code></span>{{end}}
          <span>ライブテスト: <code>{{.LiveRunStatus}}</code> ({{fmtMS .LiveRunDurationMS}})</span>
        </div>
      </div>
      <span class="badge {{if .AllPassed}}ok{{else}}warn{{end}}">
        {{if .AllPassed}}VERIFIED PASS{{else}}ATTENTION REQUIRED{{end}}
      </span>
    </div>
  </header>

  <div class="kpi-grid">
    <div class="kpi-card">
      <div class="kpi-label">品質保証スコア</div>
      <div class="kpi-val">{{fmtPct .Summary.AssuranceScore}}</div>
      <div class="kpi-sub">STORY {{.Summary.TotalStories}} / REQ {{.Summary.TotalReqs}} / SPEC {{.Summary.TotalSpecs}} / ADR {{.Summary.TotalADRs}}</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">EARS 構文準拠</div>
      <div class="kpi-val">{{.Summary.EARSValidSpecs}} / {{.Summary.TotalSpecs}}</div>
      <div class="kpi-sub">曖昧語チェック・構造化検証</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">@relation 実装カバレッジ</div>
      <div class="kpi-val">{{.Summary.ImplCovered}} / {{.Summary.TotalSpecs}}</div>
      <div class="kpi-sub">テストカバレッジ {{.Summary.TestCovered}} / {{.Summary.TotalSpecs}}</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">ライブテスト実測</div>
      <div class="kpi-val">{{.Summary.LiveTestsPassed}} / {{.Summary.LiveTestsTotal}}</div>
      <div class="kpi-sub">FAIL {{.Summary.LiveTestsFailed}}件 / 実行 {{fmtMS .LiveRunDurationMS}}</div>
    </div>
  </div>

  <section class="card">
    <h2>Product Charter ({{.Product.Name}}{{if .Product.Version}} v{{.Product.Version}}{{end}})</h2>
    {{if .Product.Purpose}}<p>{{.Product.Purpose}}</p>{{end}}
    {{if .Product.Principles}}
      <h3>設計原則</h3>
      <ul>
        {{range .Product.Principles}}<li>{{.}}</li>{{end}}
      </ul>
    {{end}}
  </section>

  <section class="card">
    <h2>未解決警告・指摘一覧 ({{len .Warnings}}件)</h2>
    {{if eq (len .Warnings) 0}}
      <p><span class="badge ok">問題なし</span> 未解決の警告・違反はありません。</p>
    {{else}}
      <div class="warn-box">
        <ul>
          {{range .Warnings}}<li>{{.}}</li>{{end}}
        </ul>
      </div>
    {{end}}
  </section>

  <section class="card">
    <h2>@relation 実装・テスト証跡対応表</h2>
    <table>
      <thead>
        <tr>
          <th>SPEC</th>
          <th>状態</th>
          <th>EARS 検証</th>
          <th>実装シンボル (file:line)</th>
          <th>テスト実測 (symbol / status / duration)</th>
        </tr>
      </thead>
      <tbody>
        {{range .Specs}}
        <tr>
          <td><code>{{.Spec.Key}}</code><br>{{.Spec.Title}}</td>
          <td>
            <span class="badge {{if eq .AssuranceStatus "verified"}}ok{{else if eq .AssuranceStatus "failed"}}ng{{else if eq .AssuranceStatus "warning"}}warn{{else}}info{{end}}">{{.AssuranceStatus}}</span>
          </td>
          <td>
            <span class="badge {{if .EARS.Valid}}ok{{else}}ng{{end}}">{{if .EARS.Valid}}PASS{{else}}FAIL{{end}}</span>
            <div>{{.EARS.Summary}}</div>
          </td>
          <td>
            {{if .Implementations}}
              <ul class="ev-list">
                {{range .Implementations}}<li><code>{{.Symbol}}</code> (<code>{{.File}}:{{.Line}}</code>)</li>{{end}}
              </ul>
            {{else}}-{{end}}
          </td>
          <td>
            {{if .Tests}}
              <ul class="ev-list">
                {{range .Tests}}<li><code>{{.Symbol}}</code> <span class="badge {{if eq .Status "pass"}}ok{{else if eq .Status "fail"}}ng{{else}}info{{end}}">{{.Status}}</span> <code>{{fmtMS .DurationMS}}</code> (<code>{{.File}}:{{.Line}}</code>)</li>{{end}}
              </ul>
            {{else}}-{{end}}
          </td>
        </tr>
        {{end}}
      </tbody>
    </table>
  </section>

  {{if .Stories}}
  <section class="card">
    <h2>対象ユーザーストーリー (STORY) 全文 ({{len .Stories}}件)</h2>
    {{range .Stories}}
    <details class="item-block" open>
      <summary><code>{{.Key}}</code> {{.Title}} <span class="badge info">{{.Status}}</span></summary>
      <div class="item-body"><pre class="md-body">{{.BodyMD}}</pre></div>
    </details>
    {{end}}
  </section>
  {{end}}

  {{if .Requirements}}
  <section class="card">
    <h2>対象要件 (REQ) 全文 ({{len .Requirements}}件)</h2>
    {{range .Requirements}}
    <details class="item-block" open>
      <summary><code>{{.Key}}</code> {{.Title}} <span class="badge info">{{.Status}}</span></summary>
      <div class="item-body"><pre class="md-body">{{.BodyMD}}</pre></div>
    </details>
    {{end}}
  </section>
  {{end}}

  {{if .Specs}}
  <section class="card">
    <h2>対象外部仕様 (SPEC) 全文・EARS 詳細 ({{len .Specs}}件)</h2>
    {{range .Specs}}
    <details class="item-block" open>
      <summary><code>{{.Spec.Key}}</code> {{.Spec.Title}} <span class="badge {{if .EARS.Valid}}ok{{else}}ng{{end}}">EARS {{if .EARS.Valid}}PASS{{else}}FAIL{{end}}</span></summary>
      <div class="item-body"><pre class="md-body">{{.Spec.BodyMD}}</pre></div>
    </details>
    {{end}}
  </section>
  {{end}}

  {{if .ADRs}}
  <section class="card">
    <h2>アーキテクチャ決定記録 (ADR) 全文 ({{len .ADRs}}件)</h2>
    {{range .ADRs}}
    <details class="item-block" open>
      <summary><code>{{.Key}}</code> {{.Title}} <span class="badge info">{{.Status}}</span></summary>
      <div class="item-body"><pre class="md-body">{{.BodyMD}}</pre></div>
    </details>
    {{end}}
  </section>
  {{end}}

  <footer class="footer">
    Generated offline-ready by Demiurge Evidence Pack (schema v{{.SchemaVersion}}) — Commit {{.CommitShortSHA}}
  </footer>
</div>
</body>
</html>
`))

// FormatEvidencePackHTML renders the EvidencePack as a single self-contained offline HTML5 file
// with zero external CDN, stylesheet, font, or script dependencies.
func FormatEvidencePackHTML(pack EvidencePack) (string, error) {
	var buf bytes.Buffer
	if err := evidencePackHTMLTmpl.Execute(&buf, pack); err != nil {
		return "", err
	}
	return buf.String(), nil
}
