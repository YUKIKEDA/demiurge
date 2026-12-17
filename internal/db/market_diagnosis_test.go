package db

import (
	"context"
	"errors"
	"testing"
)

func TestMarketWatchlistSignalAndDiagnosisCRUD(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	// Watchlist defaults to disabled
	wl, err := st.CreateMarketWatchlist(ctx, MarketWatchlist{
		Name:   "EARS 競合ツール",
		Kind:   "competitor_repo",
		Target: "example/ears-checker",
	})
	if err != nil {
		t.Fatalf("CreateMarketWatchlist: %v", err)
	}
	if wl.Enabled {
		t.Fatalf("expected watchlist enabled=false by default")
	}
	if wl.IntervalHours != 168 {
		t.Fatalf("expected default interval_hours=168, got %d", wl.IntervalHours)
	}

	// Market signal without URL must fail
	if _, err1 := st.RecordMarketSignal(ctx, MarketSignal{
		WatchlistID: wl.ID,
		SourceKind:  "market_signal",
		Title:       "新機能リリース",
		Summary:     "summary",
		SourceURL:   "",
	}); !errors.Is(err1, ErrInvalidDiscovery) {
		t.Fatalf("expected ErrInvalidDiscovery for missing source_url, got %v", err1)
	}

	// Market signal with URL succeeds
	sig, err := st.RecordMarketSignal(ctx, MarketSignal{
		WatchlistID: wl.ID,
		SourceKind:  "market_signal",
		Title:       "競合v2.0リリース",
		Summary:     "CLI検証高速化",
		SourceURL:   "https://github.com/example/ears-checker/releases/tag/v2.0",
	})
	if err != nil {
		t.Fatalf("RecordMarketSignal: %v", err)
	}

	// Duplicate signal must be rejected with ErrDuplicateSignal
	if _, errDup := st.RecordMarketSignal(ctx, MarketSignal{
		WatchlistID: wl.ID,
		SourceKind:  "market_signal",
		Title:       "競合v2.0リリース",
		Summary:     "CLI検証高速化",
		SourceURL:   "https://github.com/example/ears-checker/releases/tag/v2.0",
	}); !errors.Is(errDup, ErrDuplicateSignal) {
		t.Fatalf("expected ErrDuplicateSignal, got %v", errDup)
	}

	// Customer voice succeeds without URL
	if _, errV := st.RecordMarketSignal(ctx, MarketSignal{
		SourceKind: "customer_voice",
		Title:      "オフライン証跡エクスポート要望",
		Summary:    "監査向けにMarkdown出力が欲しい",
	}); errV != nil {
		t.Fatalf("RecordMarketSignal customer_voice: %v", errV)
	}

	signals, err := st.ListMarketSignals(ctx, "", 10)
	if err != nil || len(signals) != 2 || sig.ID == "" {
		t.Fatalf("ListMarketSignals unexpected: len=%d err=%v", len(signals), err)
	}

	rep, err := st.CreateValueDiagnosisReport(ctx, ValueDiagnosisReport{
		TriggerMode: "manual",
		Summary:     "診断サマリー",
		SignalCount: 1,
		VoiceCount:  1,
		CreatedBy:   "alice",
	})
	if err != nil {
		t.Fatalf("CreateValueDiagnosisReport: %v", err)
	}
	reps, err := st.ListValueDiagnosisReports(ctx, 10)
	if err != nil || len(reps) != 1 || reps[0].ID != rep.ID {
		t.Fatalf("ListValueDiagnosisReports unexpected: %+v err=%v", reps, err)
	}
}
