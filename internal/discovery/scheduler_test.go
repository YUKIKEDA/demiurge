package discovery

import (
	"context"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/db"
)

func TestScheduler_DisabledByDefaultManualRunAndDeduplication(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	mockAI := &ai.MockClient{}
	sched := &Scheduler{
		Store: st,
		AIProvider: func() (ai.Client, func()) {
			return mockAI, func() {}
		},
		CharterLoader: func() string {
			return "Principles: Strict EARS First; Non-Goals: Not a Jira clone"
		},
	}

	wl, err := st.CreateMarketWatchlist(ctx, db.MarketWatchlist{
		Name:   "EARS Checker",
		Kind:   "competitor_repo",
		Target: "example/ears-checker",
	})
	if err != nil {
		t.Fatalf("CreateMarketWatchlist: %v", err)
	}

	// Disabled watchlist must NOT run during RunDueWatchlists
	dueRes, err := sched.RunDueWatchlists(ctx)
	if err != nil {
		t.Fatalf("RunDueWatchlists: %v", err)
	}
	if len(dueRes) != 0 {
		t.Fatalf("expected 0 due runs when disabled, got %d", len(dueRes))
	}

	// Manual run inserts 1 signal
	run1, err := sched.RunWatchlist(ctx, wl.ID, "")
	if err != nil {
		t.Fatalf("RunWatchlist 1: %v", err)
	}
	if run1.InsertedCount != 1 || run1.SkippedDuplicates != 0 {
		t.Fatalf("unexpected run1 result: %+v", run1)
	}

	// Second manual run deduplicates the identical signal
	run2, err := sched.RunWatchlist(ctx, wl.ID, "")
	if err != nil {
		t.Fatalf("RunWatchlist 2: %v", err)
	}
	if run2.InsertedCount != 0 || run2.SkippedDuplicates != 1 {
		t.Fatalf("expected deduplication on run2, got %+v", run2)
	}

	// Record a primary customer voice and run value diagnosis
	if _, recErr := st.RecordMarketSignal(ctx, db.MarketSignal{
		SourceKind: "customer_voice",
		Title:      "証跡レポート出力要望",
		Summary:    "監査向けにワンクリック出力が欲しい",
	}); recErr != nil {
		t.Fatalf("RecordMarketSignal voice: %v", recErr)
	}

	diag, err := sched.RunDiagnosis(ctx, "alice", "manual")
	if err != nil {
		t.Fatalf("RunDiagnosis: %v", err)
	}
	if diag.Report.SignalCount != 1 || diag.Report.VoiceCount != 1 {
		t.Fatalf("expected signal_count=1 voice_count=1, got %+v", diag.Report)
	}
	if len(diag.Gaps) == 0 || diag.Gaps[0].SuggestedPrompt == "" {
		t.Fatalf("expected non-empty diagnosis gaps with suggested_prompt, got %+v", diag.Gaps)
	}
}
