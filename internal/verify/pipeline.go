package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/github"
)

var (
	reImplements = regexp.MustCompile(`(?i)Implements:\s*([A-Z]+-\d+)`)
	reRelation   = regexp.MustCompile(`@relation\(\s*([A-Z]+-\d+)\s*\)`)
)

// StructuralResult は第1段階（構造検証）の結果
type StructuralResult struct {
	Status      string   `json:"status"` // ok, warning, fail
	Summary     string   `json:"summary"`
	ImplFiles   []string `json:"impl_files"`
	TestFiles   []string `json:"test_files"`
	BodyKeys    []string `json:"body_keys"`
	OrphanKeys  []string `json:"orphan_keys"`
	MissingTest bool     `json:"missing_test"`
	MissingImpl bool     `json:"missing_impl"`
}

// BehavioralResult は第2段階（振る舞い検証: CI結果）の結果
type BehavioralResult struct {
	Status  string               `json:"status"` // success, failure, pending, unknown
	Summary string               `json:"summary"`
	Checks  []github.CheckDetail `json:"checks"`
}

// VerificationDetails はconsistency_checks.details_jsonに保存される3段階統合結果
type VerificationDetails struct {
	Structural StructuralResult         `json:"structural"`
	Behavioral BehavioralResult         `json:"behavioral"`
	Semantic   *ai.SemanticVerifyOutput `json:"semantic,omitempty"`
}

// Pipeline は3段階整合性検証パイプライン
type Pipeline struct {
	Store      *db.Store
	GH         github.API
	AI         ai.Client
	AIProvider func() (ai.Client, func())
	MaxRetry   int
}

func (p *Pipeline) acquireAI() (ai.Client, func()) {
	if p.AIProvider != nil {
		return p.AIProvider()
	}
	return p.AI, func() {}
}

func NewPipeline(store *db.Store, gh github.API, aiClient ai.Client) *Pipeline {
	return &Pipeline{
		Store:    store,
		GH:       gh,
		AI:       aiClient,
		MaxRetry: 2,
	}
}

// HandlePRUpdated は github.Poller.OnPRUpdated にそのまま接続できるフック関数
func (p *Pipeline) HandlePRUpdated(ctx context.Context, repoID int64, prNumber int, headSHA string) {
	if _, err := p.VerifyPR(ctx, repoID, prNumber); err != nil {
		log.Printf("[verify] PR #%d (repo=%d, sha=%s) failed: %v", prNumber, repoID, shortSHA(headSHA), err)
	}
}

// @relation(SPEC-006)
// VerifyPR は指定PRに対して ①構造 → ②振る舞い → ③意味 の3段階整合性検証を実行し保存する
func (p *Pipeline) VerifyPR(ctx context.Context, repoID int64, prNumber int) ([]db.ConsistencyCheck, error) {
	pr, err := p.Store.GetPullRequestByRepoAndNumber(ctx, repoID, prNumber)
	if err != nil {
		return nil, fmt.Errorf("load PR #%d: %w", prNumber, err)
	}

	// Stage 1: 構造検証 (PR本文 Implements: + 差分内 @relation())
	var files []github.PRFile
	if p.GH != nil {
		files, err = p.GH.GetPRFiles(ctx, pr.Owner, pr.Repo, pr.PRNumber)
		if err != nil {
			log.Printf("[verify] GetPRFiles %s/%s#%d error: %v", pr.Owner, pr.Repo, pr.PRNumber, err)
		}
	}

	bodyKeys := extractUniqueKeys(reImplements, pr.Body)
	implByKey := make(map[string][]string)
	testByKey := make(map[string][]string)
	allCodeKeys := make(map[string]struct{})

	for _, f := range files {
		keys := extractUniqueKeys(reRelation, f.Patch)
		isTest := isTestFile(f.Filename)
		for _, k := range keys {
			allCodeKeys[k] = struct{}{}
			if isTest {
				testByKey[k] = appendUnique(testByKey[k], f.Filename)
			} else {
				implByKey[k] = appendUnique(implByKey[k], f.Filename)
			}
		}
	}

	// 候補キーを統合して実在アイテムと孤立タグを仕分け
	candidateSet := make(map[string]string) // key -> relation_source
	for _, k := range bodyKeys {
		candidateSet[k] = "pr_body"
	}
	for k := range allCodeKeys {
		if _, exists := candidateSet[k]; !exists {
			candidateSet[k] = "code_tag"
		}
	}

	var validItems []db.Item
	var orphanKeys []string
	for k, src := range candidateSet {
		it, err := p.Store.GetItemByKey(ctx, k)
		if err != nil {
			orphanKeys = append(orphanKeys, k)
			continue
		}
		validItems = append(validItems, it)
		_ = p.Store.LinkItemPR(ctx, it.ID, pr.ID, src)
	}
	sort.Strings(orphanKeys)

	// Stage 2: 振る舞い検証 (CIステータス取得・DB更新)
	ciRes := github.CIStatusResult{Status: pr.CIStatus, Summary: "CI未取得", Checks: []github.CheckDetail{}}
	if p.GH != nil {
		if fetched, err := p.GH.GetCommitCIStatus(ctx, pr.Owner, pr.Repo, pr.HeadSHA); err == nil {
			ciRes = fetched
			_, _ = p.Store.DB.ExecContext(ctx, `UPDATE github_pull_requests SET ci_status = ?, synced_at = CURRENT_TIMESTAMP WHERE id = ?`, ciRes.Status, pr.ID)
		}
	}
	behavioral := BehavioralResult{
		Status:  ciRes.Status,
		Summary: ciRes.Summary,
		Checks:  ciRes.Checks,
	}

	diffText := formatDiffForAI(files, 12000)
	saved := make([]db.ConsistencyCheck, 0, len(validItems))

	for _, item := range validItems {
		implFiles := implByKey[item.Key]
		testFiles := testByKey[item.Key]
		if implFiles == nil {
			implFiles = []string{}
		}
		if testFiles == nil {
			testFiles = []string{}
		}

		structRes := StructuralResult{
			Status:      "ok",
			ImplFiles:   implFiles,
			TestFiles:   testFiles,
			BodyKeys:    bodyKeys,
			OrphanKeys:  orphanKeys,
			MissingImpl: len(implFiles) == 0,
			MissingTest: len(testFiles) == 0,
		}
		switch {
		case structRes.MissingImpl && structRes.MissingTest:
			structRes.Status = "warning"
			structRes.Summary = fmt.Sprintf("PR本文参照のみ（コード内に @relation(%s) 未検出）", item.Key)
		case structRes.MissingTest:
			structRes.Status = "warning"
			structRes.Summary = fmt.Sprintf("実装ファイル %d件、テスト側に @relation(%s) が不足", len(implFiles), item.Key)
		case structRes.MissingImpl:
			structRes.Status = "warning"
			structRes.Summary = fmt.Sprintf("テストファイル %d件、実装側に @relation(%s) が不足", len(testFiles), item.Key)
		default:
			structRes.Summary = fmt.Sprintf("実装 %d件 + テスト %d件 に @relation(%s) 確認済", len(implFiles), len(testFiles), item.Key)
		}

		details := VerificationDetails{
			Structural: structRes,
			Behavioral: behavioral,
		}

		verdict := "consistent"
		summary := ""

		// Stage 2: CI失敗時は即NG（意味的検証のAI呼び出しをスキップしてコスト削減）
		if behavioral.Status == "failure" {
			verdict = "inconsistent"
			summary = "CI失敗のため不整合判定: " + behavioral.Summary
		} else if aiClient, releaseAI := p.acquireAI(); aiClient != nil {
			// Stage 3: 意味的検証 (Copilot SDK による根拠付きAC照合＆仕様未記載変更の逆方向チェック)
			sem, err := p.runSemanticCheck(ctx, aiClient, item, pr, diffText)
			releaseAI()
			if err != nil {
				verdict = "warning"
				summary = fmt.Sprintf("意味的検証エラー: %v", err)
			} else {
				details.Semantic = &sem
				verdict = sem.Verdict
				summary = sem.Summary
			}
		} else {
			releaseAI()
			summary = structRes.Summary
		}

		// 構造やCIがpending/warningならconsistentをwarningへ引き下げ
		if verdict == "consistent" && (structRes.Status != "ok" || behavioral.Status == "pending" || len(orphanKeys) > 0) {
			verdict = "warning"
			if behavioral.Status == "pending" {
				summary = "CI完了待ち（" + summary + "）"
			} else if structRes.Status != "ok" {
				summary = structRes.Summary
			}
		}

		detJSON, _ := json.Marshal(details)
		cc, err := p.Store.SaveConsistencyCheck(ctx, db.ConsistencyCheck{
			ItemID:      item.ID,
			ItemKey:     item.Key,
			PRID:        pr.ID,
			PRNumber:    pr.PRNumber,
			PRURL:       pr.HTMLURL,
			CheckedSHA:  pr.HeadSHA,
			Verdict:     verdict,
			Summary:     summary,
			DetailsJSON: string(detJSON),
		})
		if err != nil {
			log.Printf("[verify] save check for %s failed: %v", item.Key, err)
			continue
		}
		saved = append(saved, cc)
	}

	return saved, nil
}

func (p *Pipeline) runSemanticCheck(ctx context.Context, aiClient ai.Client, item db.Item, pr db.PullRequest, diffText string) (ai.SemanticVerifyOutput, error) {
	// 親req・関連adrもコンテキストに含める
	links, _ := p.Store.ListLinksForItem(ctx, item.ID)
	var relatedCtx strings.Builder
	for _, l := range links {
		if l.SourceID == item.ID && (l.LinkType == "derives_from" || l.LinkType == "decided_by") {
			if target, err := p.Store.GetItemByID(ctx, l.TargetID); err == nil {
				fmt.Fprintf(&relatedCtx, "\n### [%s] (%s) %s\n%s\n", target.Key, target.ItemType, target.Title, target.BodyMD)
			}
		}
	}

	sysPrompt := `You are Demiurge Semantic Consistency Verifier. [PHASE:SEMANTIC_VERIFY]
Compare the approved specification (EARS ACs) and related ADRs against the PR diff.
1. For every AC (AC-1, AC-2...), verify whether the PR implements and tests it, citing exact file, line, and test_func.
2. Perform a reverse check: list any behavioral changes in the diff that are NOT documented in the spec (undocumented_changes).
Output ONLY JSON:
{"verdict":"consistent|warning|inconsistent","summary":"string","ac_checks":[{"ac_id":"AC-1","status":"pass|fail|missing","file":"path","line":10,"test_func":"TestX","reason":"string"}],"undocumented_changes":["string"]}`

	userPrompt := fmt.Sprintf(
		"SPEC [%s] %s\n%s\n\nRELATED CONTEXT:%s\n\nPR #%d: %s\n%s\n\nDIFF:\n%s",
		item.Key, item.Title, item.BodyMD, relatedCtx.String(), pr.PRNumber, pr.Title, pr.Body, diffText,
	)
	return ai.CompleteJSON[ai.SemanticVerifyOutput](ctx, aiClient, sysPrompt, userPrompt, p.MaxRetry)
}

func extractUniqueKeys(re *regexp.Regexp, text string) []string {
	matches := re.FindAllStringSubmatch(text, -1)
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		k := strings.ToUpper(m[1])
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func isTestFile(filename string) bool {
	lower := strings.ToLower(filename)
	return strings.HasSuffix(lower, "_test.go") ||
		strings.Contains(lower, ".test.") ||
		strings.Contains(lower, ".spec.") ||
		strings.HasSuffix(lower, "tests.cs") ||
		strings.HasSuffix(lower, "test.cs") ||
		strings.HasSuffix(lower, "_test.cpp") ||
		strings.HasSuffix(lower, "_test.py") ||
		strings.HasSuffix(lower, "_test.rs") ||
		(strings.HasPrefix(filepath.Base(lower), "test_") && strings.HasSuffix(lower, ".py")) ||
		strings.Contains(lower, "/tests/") ||
		strings.Contains(lower, "/test/") ||
		strings.HasPrefix(lower, "tests/") ||
		strings.HasPrefix(lower, "test/")
}

func appendUnique(slice []string, val string) []string {
	for _, s := range slice {
		if s == val {
			return slice
		}
	}
	return append(slice, val)
}

func formatDiffForAI(files []github.PRFile, maxChars int) string {
	var b strings.Builder
	for _, f := range files {
		chunk := fmt.Sprintf("--- %s (%s) ---\n%s\n", f.Filename, f.Status, f.Patch)
		if b.Len()+len(chunk) > maxChars {
			b.WriteString("\n... (diff truncated) ...\n")
			break
		}
		b.WriteString(chunk)
	}
	return b.String()
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
