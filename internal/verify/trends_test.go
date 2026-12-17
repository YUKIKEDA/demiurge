package verify

import (
	"context"
	"testing"

	"demiurge/internal/db"
)

// @relation(SPEC-009)
// @relation(SPEC-010)
// @relation(SPEC-014)
func TestComputeNextBestActions_RankedByROIAndHealthyState(t *testing.T) {
	// 1. Report with failing test, missing test (unlocking REQ-001 to 100%), EARS violation, and missing impl.
	rep := AssuranceReport{
		LiveRunStatus: "failed",
		Summary: AssuranceSummary{
			TotalSpecs:      3,
			EARSValidSpecs:  2,
			ImplCovered:     2,
			TestCovered:     2,
			LiveTestsTotal:  2,
			LiveTestsPassed: 1,
			LiveTestsFailed: 1,
			AssuranceScore:  58.3,
		},
		Requirements: []ReqAssurance{
			{
				Req:         db.Item{Key: "REQ-001", Title: "コア機能"},
				PassedSpecs: 1,
				TotalSpecs:  2,
				Specs: []SpecAssurance{
					{
						Spec:            db.Item{Key: "SPEC-001", Title: "完了仕様"},
						EARS:            EARSSpecLint{Valid: true},
						Implementations: []CodeEvidence{{File: "a.go", Line: 1}},
						Tests:           []CodeEvidence{{File: "a_test.go", Line: 1, Status: "pass"}},
						AssuranceStatus: "verified",
					},
					{
						Spec:            db.Item{Key: "SPEC-002", Title: "テスト未整備仕様"},
						EARS:            EARSSpecLint{Valid: true},
						Implementations: []CodeEvidence{{File: "b.go", Line: 1}},
						Tests:           nil,
						AssuranceStatus: "warning",
					},
				},
			},
			{
				Req:         db.Item{Key: "REQ-002", Title: "検証機能"},
				PassedSpecs: 0,
				TotalSpecs:  1,
				Specs: []SpecAssurance{
					{
						Spec:            db.Item{Key: "SPEC-003", Title: "EARS違反と失敗テスト"},
						EARS:            EARSSpecLint{Valid: false, ErrorCount: 1, WarningCount: 1},
						Implementations: nil,
						Tests:           []CodeEvidence{{File: "c_test.go", Line: 1, Status: "fail"}},
						AssuranceStatus: "failed",
					},
				},
			},
		},
	}

	actions, healthy := ComputeNextBestActions(rep)
	if healthy {
		t.Fatalf("expected healthy=false when defects exist")
	}
	if len(actions) != 3 {
		t.Fatalf("expected top 3 actions, got %d: %+v", len(actions), actions)
	}
	// SPEC-002 missing_test has 2x unitGain (live active) AND unlocks REQ-001 -> must rank #1!
	if actions[0].Rank != 1 || actions[0].SpecKey != "SPEC-002" || actions[0].Category != "missing_test" || !actions[0].UnlocksFullReq {
		t.Fatalf("expected #1 to be SPEC-002 missing_test unlocking REQ-001, got %+v", actions[0])
	}
	// Ensure monotonic non-increasing priority scores.
	if actions[0].PriorityScore < actions[1].PriorityScore || actions[1].PriorityScore < actions[2].PriorityScore {
		t.Fatalf("actions not sorted by priority score: %+v", actions)
	}

	// 2. 100% healthy report yields empty actions and healthy=true.
	healthyRep := AssuranceReport{
		LiveRunStatus: "passed",
		Summary: AssuranceSummary{
			TotalSpecs:      1,
			EARSValidSpecs:  1,
			ImplCovered:     1,
			TestCovered:     1,
			LiveTestsTotal:  1,
			LiveTestsPassed: 1,
			AssuranceScore:  100.0,
		},
		Requirements: []ReqAssurance{
			{
				Req:         db.Item{Key: "REQ-001", Title: "健全要件"},
				PassedSpecs: 1,
				TotalSpecs:  1,
				Specs: []SpecAssurance{
					{
						Spec:            db.Item{Key: "SPEC-001", Title: "健全仕様"},
						EARS:            EARSSpecLint{Valid: true},
						Implementations: []CodeEvidence{{File: "a.go", Line: 1}},
						Tests:           []CodeEvidence{{File: "a_test.go", Line: 1, Status: "pass"}},
						AssuranceStatus: "verified",
					},
				},
			},
		},
	}
	hActions, isHealthy := ComputeNextBestActions(healthyRep)
	if !isHealthy || len(hActions) != 0 {
		t.Fatalf("expected healthy=true and 0 actions, got healthy=%v actions=%+v", isHealthy, hActions)
	}
}

// @relation(SPEC-010)
func TestAssuranceEngine_RecordSnapshotAndBuildTrends(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	_, err = st.CreateItem(ctx, db.Item{
		Key:      "SPEC-001",
		ItemType: "spec",
		Title:    "トレンド確認仕様",
		BodyMD:   "曖昧な仕様テキスト",
		Status:   "approved",
	})
	if err != nil {
		t.Fatal(err)
	}

	eng := NewAssuranceEngine(st, t.TempDir(), t.TempDir())
	if err = eng.ScanStatic(); err != nil {
		t.Fatal(err)
	}

	_, recorded1, err := eng.RecordSnapshot(ctx, "live_verify")
	if err != nil || !recorded1 {
		t.Fatalf("expected first snapshot recorded, got recorded=%v err=%v", recorded1, err)
	}
	_, recorded2, err := eng.RecordSnapshot(ctx, "live_verify")
	if err != nil || recorded2 {
		t.Fatalf("expected duplicate snapshot suppressed, got recorded=%v err=%v", recorded2, err)
	}

	trends, err := eng.BuildTrends(ctx, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(trends.Snapshots) != 1 {
		t.Fatalf("expected 1 deduplicated snapshot, got %d", len(trends.Snapshots))
	}
	if trends.Healthy {
		t.Fatalf("expected healthy=false for uncovered spec")
	}
	if len(trends.NextBestActions) == 0 {
		t.Fatalf("expected next best actions for uncovered spec")
	}
}
