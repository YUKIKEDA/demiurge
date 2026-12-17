package verify

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"sort"
	"strings"
	"time"

	"demiurge/internal/db"
)

// @relation(SPEC-009)
// @relation(SPEC-010)
// @relation(SPEC-014)

// NextBestAction represents a deterministic, ROI-ranked improvement action derived
// from the 6-layer assurance graph.
type NextBestAction struct {
	Rank           int      `json:"rank"`
	SpecKey        string   `json:"spec_key"`
	SpecTitle      string   `json:"spec_title"`
	Category       string   `json:"category"` // live_test_fail | missing_test | missing_impl | ears_violation
	ImpactPoints   float64  `json:"impact_points"`
	PriorityScore  float64  `json:"priority_score"`
	Title          string   `json:"title"`
	Reason         string   `json:"reason"`
	ParentReqKeys  []string `json:"parent_req_keys,omitempty"`
	UnlocksFullReq bool     `json:"unlocks_full_req"`
}

// AssuranceTrends bundles time-series snapshots with score delta and ROI-ranked next actions.
type AssuranceTrends struct {
	Snapshots       []db.AssuranceSnapshot `json:"snapshots"`
	LatestScore     float64                `json:"latest_score"`
	PreviousScore   float64                `json:"previous_score"`
	Delta           float64                `json:"delta"`
	NextBestActions []NextBestAction       `json:"next_best_actions"`
	Healthy         bool                   `json:"healthy"`
}

// @relation(SPEC-009)
// @relation(SPEC-010)
// @relation(SPEC-014)
// ComputeNextBestActions deterministically computes up to Top 3 highest-ROI improvement
// actions from an AssuranceReport, plus whether the workspace is in a 100% healthy state.
func ComputeNextBestActions(rep AssuranceReport) ([]NextBestAction, bool) {
	totalSpecs := rep.Summary.TotalSpecs
	if totalSpecs <= 0 {
		return []NextBestAction{}, false
	}

	liveActive := rep.LiveRunStatus == "passed" || rep.LiveRunStatus == "failed"
	denom := float64(totalSpecs * 3)
	if liveActive {
		denom = float64(totalSpecs * 4)
	}
	unitGain := 100.0 / denom

	type reqProgress struct {
		key         string
		passedSpecs int
		totalSpecs  int
	}
	specParentReqs := make(map[string][]reqProgress)
	allSpecsMap := make(map[string]SpecAssurance)

	for _, rq := range rep.Requirements {
		prog := reqProgress{
			key:         rq.Req.Key,
			passedSpecs: rq.PassedSpecs,
			totalSpecs:  rq.TotalSpecs,
		}
		for _, sp := range rq.Specs {
			allSpecsMap[sp.Spec.Key] = sp
			specParentReqs[sp.Spec.Key] = append(specParentReqs[sp.Spec.Key], prog)
		}
	}
	for _, sp := range rep.UnlinkedSpecs {
		if _, exists := allSpecsMap[sp.Spec.Key]; !exists {
			allSpecsMap[sp.Spec.Key] = sp
		}
	}

	specKeys := make([]string, 0, len(allSpecsMap))
	for k := range allSpecsMap {
		specKeys = append(specKeys, k)
	}
	sort.Strings(specKeys)

	round1 := func(v float64) float64 {
		return math.Round(v*10) / 10
	}

	// Helper: determine if resolving all defects on this spec would unlock a parent REQ to 100%.
	findUnlockableReqs := func(sp SpecAssurance, remainingDefectsAfterFix int) ([]string, []string) {
		parents := specParentReqs[sp.Spec.Key]
		allParentKeys := make([]string, 0, len(parents))
		unlockKeys := make([]string, 0)
		for _, p := range parents {
			allParentKeys = append(allParentKeys, p.key)
			if remainingDefectsAfterFix == 0 && p.totalSpecs > 0 && p.passedSpecs == p.totalSpecs-1 &&
				sp.AssuranceStatus != "verified" && sp.AssuranceStatus != "static_ok" {
				unlockKeys = append(unlockKeys, p.key)
			}
		}
		sort.Strings(allParentKeys)
		sort.Strings(unlockKeys)
		return allParentKeys, unlockKeys
	}

	candidates := make([]NextBestAction, 0)

	for _, key := range specKeys {
		sp := allSpecsMap[key]

		failedTests := 0
		for _, ts := range sp.Tests {
			if ts.Status == "fail" {
				failedTests++
			}
		}
		hasMissingTest := len(sp.Tests) == 0
		hasMissingImpl := len(sp.Implementations) == 0
		hasEARSViolation := !sp.EARS.Valid

		defectCount := 0
		if failedTests > 0 {
			defectCount++
		}
		if hasMissingTest {
			defectCount++
		}
		if hasMissingImpl {
			defectCount++
		}
		if hasEARSViolation {
			defectCount++
		}
		if defectCount == 0 {
			continue
		}

		parentKeys, unlockKeys := findUnlockableReqs(sp, defectCount-1)
		unlocksReq := len(unlockKeys) > 0
		unlockBonus := 0.0
		if unlocksReq {
			unlockBonus = unitGain * 0.5
		}

		// 1. Failing live test (highest urgency & direct score recovery)
		if failedTests > 0 {
			impact := unitGain
			reason := fmt.Sprintf("失敗中の実測テスト %d 件を修正するとスコアが +%.1fpt 改善します", failedTests, round1(impact))
			if unlocksReq {
				reason = fmt.Sprintf("失敗中の実測テスト %d 件を修正すると %s が 100%% 保証に到達します（+%.1fpt）", failedTests, strings.Join(unlockKeys, ", "), round1(impact))
			}
			candidates = append(candidates, NextBestAction{
				SpecKey:        sp.Spec.Key,
				SpecTitle:      sp.Spec.Title,
				Category:       "live_test_fail",
				ImpactPoints:   round1(impact),
				PriorityScore:  impact*1.35 + unlockBonus,
				Title:          fmt.Sprintf("%s の失敗テスト（%d件）を修正", sp.Spec.Key, failedTests),
				Reason:         reason,
				ParentReqKeys:  parentKeys,
				UnlocksFullReq: unlocksReq,
			})
		}

		// 2. Missing test evidence (when live tests are active, 1 passing test contributes 2x unitGain)
		if hasMissingTest {
			impact := unitGain
			if liveActive {
				impact = unitGain * 2
			}
			reason := fmt.Sprintf("@relation(%s) 付きテストを 1 件追加するとスコアが +%.1fpt 改善します", sp.Spec.Key, round1(impact))
			if unlocksReq {
				reason = fmt.Sprintf("テスト証跡を 1 件追加すると %s が 100%% 保証に到達します（+%.1fpt）", strings.Join(unlockKeys, ", "), round1(impact))
			}
			candidates = append(candidates, NextBestAction{
				SpecKey:        sp.Spec.Key,
				SpecTitle:      sp.Spec.Title,
				Category:       "missing_test",
				ImpactPoints:   round1(impact),
				PriorityScore:  impact*1.15 + unlockBonus,
				Title:          fmt.Sprintf("%s にテスト証跡を 1 件追加", sp.Spec.Key),
				Reason:         reason,
				ParentReqKeys:  parentKeys,
				UnlocksFullReq: unlocksReq,
			})
		}

		// 3. EARS syntax / ambiguity violation
		if hasEARSViolation {
			impact := unitGain
			issueCount := sp.EARS.ErrorCount + sp.EARS.WarningCount
			completesAllEARS := rep.Summary.EARSValidSpecs == totalSpecs-1
			earsBonus := 0.0
			if completesAllEARS {
				earsBonus = unitGain * 0.4
			}
			var reason string
			switch {
			case completesAllEARS:
				reason = fmt.Sprintf("EARS 指摘（%d箇所）を修正すると全仕様 EARS 準拠を達成できます（+%.1fpt）", maxInt(issueCount, 1), round1(impact))
			case unlocksReq:
				reason = fmt.Sprintf("EARS 指摘（%d箇所）を修正すると %s が 100%% 保証に到達します（+%.1fpt）", maxInt(issueCount, 1), strings.Join(unlockKeys, ", "), round1(impact))
			default:
				reason = fmt.Sprintf("EARS 構文・曖昧表現（%d箇所）を修正するとスコアが +%.1fpt 改善します", maxInt(issueCount, 1), round1(impact))
			}
			candidates = append(candidates, NextBestAction{
				SpecKey:        sp.Spec.Key,
				SpecTitle:      sp.Spec.Title,
				Category:       "ears_violation",
				ImpactPoints:   round1(impact),
				PriorityScore:  impact*1.10 + unlockBonus + earsBonus,
				Title:          fmt.Sprintf("%s の EARS 違反（%d箇所）を修正", sp.Spec.Key, maxInt(issueCount, 1)),
				Reason:         reason,
				ParentReqKeys:  parentKeys,
				UnlocksFullReq: unlocksReq,
			})
		}

		// 4. Missing implementation evidence
		if hasMissingImpl {
			impact := unitGain
			reason := fmt.Sprintf("@relation(%s) 付き実装コードを紐づけるとスコアが +%.1fpt 改善します", sp.Spec.Key, round1(impact))
			if unlocksReq {
				reason = fmt.Sprintf("実装証跡を紐づけると %s が 100%% 保証に到達します（+%.1fpt）", strings.Join(unlockKeys, ", "), round1(impact))
			}
			candidates = append(candidates, NextBestAction{
				SpecKey:        sp.Spec.Key,
				SpecTitle:      sp.Spec.Title,
				Category:       "missing_impl",
				ImpactPoints:   round1(impact),
				PriorityScore:  impact*1.05 + unlockBonus,
				Title:          fmt.Sprintf("%s に実装証跡（@relation）を追加", sp.Spec.Key),
				Reason:         reason,
				ParentReqKeys:  parentKeys,
				UnlocksFullReq: unlocksReq,
			})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].PriorityScore != candidates[j].PriorityScore {
			return candidates[i].PriorityScore > candidates[j].PriorityScore
		}
		if candidates[i].ImpactPoints != candidates[j].ImpactPoints {
			return candidates[i].ImpactPoints > candidates[j].ImpactPoints
		}
		if candidates[i].UnlocksFullReq != candidates[j].UnlocksFullReq {
			return candidates[i].UnlocksFullReq
		}
		if candidates[i].SpecKey != candidates[j].SpecKey {
			return candidates[i].SpecKey < candidates[j].SpecKey
		}
		return candidates[i].Category < candidates[j].Category
	})

	if len(candidates) > 3 {
		candidates = candidates[:3]
	}
	for i := range candidates {
		candidates[i].Rank = i + 1
	}

	healthy := len(candidates) == 0 && len(rep.OrphanKeys) == 0 && rep.Summary.AssuranceScore >= 100.0
	return candidates, healthy
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func resolveGitHeadShortSHA(repoRoot string) string {
	root := strings.TrimSpace(repoRoot)
	if root == "" {
		root = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "--short=12", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// @relation(SPEC-010)
// RecordSnapshot captures the current AssuranceSummary and commit SHA into SQLite
// with deduplication against the latest stored snapshot.
func (e *AssuranceEngine) RecordSnapshot(ctx context.Context, source string) (db.AssuranceSnapshot, bool, error) {
	if e == nil || e.Store == nil {
		return db.AssuranceSnapshot{}, false, nil
	}
	rep, err := e.BuildReport(ctx)
	if err != nil {
		return db.AssuranceSnapshot{}, false, err
	}
	snap := db.AssuranceSnapshot{
		CommitSHA:       resolveGitHeadShortSHA(e.RepoRoot),
		Source:          source,
		AssuranceScore:  rep.Summary.AssuranceScore,
		EARSValidSpecs:  rep.Summary.EARSValidSpecs,
		TotalSpecs:      rep.Summary.TotalSpecs,
		ImplCovered:     rep.Summary.ImplCovered,
		TestCovered:     rep.Summary.TestCovered,
		LiveTestsTotal:  rep.Summary.LiveTestsTotal,
		LiveTestsPassed: rep.Summary.LiveTestsPassed,
		LiveTestsFailed: rep.Summary.LiveTestsFailed,
	}
	return e.Store.RecordAssuranceSnapshot(ctx, snap)
}

// @relation(SPEC-010)
// @relation(SPEC-014)
// BuildTrends returns chronological quality score snapshots along with delta and Top 3 Next Best Actions.
func (e *AssuranceEngine) BuildTrends(ctx context.Context, limit int) (AssuranceTrends, error) {
	rep, err := e.BuildReport(ctx)
	if err != nil {
		return AssuranceTrends{}, err
	}
	snaps := []db.AssuranceSnapshot{}
	if e.Store != nil {
		loaded, listErr := e.Store.ListAssuranceSnapshots(ctx, limit)
		if listErr != nil {
			return AssuranceTrends{}, listErr
		}
		snaps = loaded
	}

	latest := rep.Summary.AssuranceScore
	prev := latest
	if len(snaps) >= 2 {
		latest = snaps[len(snaps)-1].AssuranceScore
		prev = snaps[len(snaps)-2].AssuranceScore
	} else if len(snaps) == 1 {
		latest = snaps[0].AssuranceScore
		prev = snaps[0].AssuranceScore
	}
	delta := math.Round((latest-prev)*10) / 10

	return AssuranceTrends{
		Snapshots:       snaps,
		LatestScore:     latest,
		PreviousScore:   prev,
		Delta:           delta,
		NextBestActions: rep.NextBestActions,
		Healthy:         rep.Healthy,
	}, nil
}
