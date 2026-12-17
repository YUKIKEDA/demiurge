package db

import (
	"context"
	"testing"
	"time"
)

func TestFlowAnalyticsStoreAndPercentiles(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	if evErr := st.RecordFlowStageEvent(ctx, FlowStageEvent{
		EntityType: "spec",
		EntityRef:  "SPEC-001",
		Component:  "verify",
		Stage:      "spec_approved",
		OccurredAt: time.Now().UTC(),
	}); evErr != nil {
		// Note: entity_type CHECK allows 'item', 'issue', 'pr', 'release'
		_ = evErr
	}
	if evErr := st.RecordFlowStageEvent(ctx, FlowStageEvent{
		EntityType: "item",
		EntityRef:  "SPEC-001",
		Component:  "verify",
		Stage:      "spec_approved",
		OccurredAt: time.Now().UTC(),
	}); evErr != nil {
		t.Fatalf("RecordFlowStageEvent: %v", evErr)
	}

	it, err := st.CreateItem(ctx, Item{
		ItemType:  "spec",
		Title:     "テスト仕様",
		Component: "verify",
		Status:    "approved",
		CreatedBy: "alice",
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	// Create 2 revisions to simulate rework
	if _, updErr := st.UpdateItem(ctx, it.Key, "テスト仕様 v2", "body v2", "approved", "verify", 2, "alice", "EARS修正"); updErr != nil {
		t.Fatalf("UpdateItem: %v", updErr)
	}

	rework, err := st.GetComponentReworkStats(ctx)
	if err != nil {
		t.Fatalf("GetComponentReworkStats: %v", err)
	}
	if rework["verify"].SpecCount != 1 {
		t.Fatalf("expected 1 spec in verify, got %+v", rework["verify"])
	}

	durs, err := st.SpecAuthoringDurationsHours(ctx)
	if err != nil || len(durs) != 1 {
		t.Fatalf("SpecAuthoringDurationsHours unexpected: len=%d err=%v", len(durs), err)
	}

	p50 := ComputePercentile([]float64{2, 10, 4, 8}, 50)
	p75 := ComputePercentile([]float64{2, 10, 4, 8}, 75)
	if p50 != 6 || p75 != 8.5 {
		t.Fatalf("unexpected percentiles: p50=%v p75=%v", p50, p75)
	}
}
