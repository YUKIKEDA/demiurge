package db

import (
	"context"
	"errors"
	"testing"
)

func TestReleaseStrategyCRUDAndValidation(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Validation: deferred item without reason must fail.
	if _, err = st.UpsertReleaseStrategy(ctx, ReleaseStrategy{
		RepoOwner:       "acme",
		RepoName:        "demi",
		MilestoneNumber: 1,
		PlanningMode:    "time_boxed",
		DeferredItems: []ReleaseDeferredItem{
			{Title: "CSV出力", Category: "deferred"},
		},
	}); !errors.Is(err, ErrInvalidReleaseStrategy) {
		t.Fatalf("expected ErrInvalidReleaseStrategy for missing reason, got %v", err)
	}

	// Create valid release strategy.
	saved, err := st.UpsertReleaseStrategy(ctx, ReleaseStrategy{
		RepoOwner:         "acme",
		RepoName:          "demi",
		MilestoneNumber:   1,
		MilestoneTitle:    "v0.5.0",
		StrategyKey:       "story-001",
		PlanningMode:      "time_boxed",
		PlanningRationale: "展示会期日に合わせてスコープを調整するため計画線先行を採用",
		DeferredItems: []ReleaseDeferredItem{
			{Title: "PDF一括出力", Category: "deferred", Reason: "次期マイルストーンへ延期", SpecKey: "spec-025"},
			{Title: "Jira双方向同期", Category: "wont", Reason: "product.md Non-Goal 準拠のため対象外"},
		},
	})
	if err != nil {
		t.Fatalf("UpsertReleaseStrategy: %v", err)
	}
	if saved.StrategyKey != "STORY-001" || len(saved.DeferredItems) != 2 {
		t.Fatalf("unexpected saved release strategy: %+v", saved)
	}

	// Update planning mode to scope_boxed.
	saved.PlanningMode = "scope_boxed"
	updated, err := st.UpsertReleaseStrategy(ctx, saved)
	if err != nil {
		t.Fatalf("UpsertReleaseStrategy update: %v", err)
	}
	if updated.PlanningMode != "scope_boxed" {
		t.Fatalf("expected scope_boxed, got %s", updated.PlanningMode)
	}

	list, err := st.ListReleaseStrategies(ctx, "acme", "demi")
	if err != nil {
		t.Fatalf("ListReleaseStrategies: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 record, got %d", len(list))
	}

	if err = st.DeleteReleaseStrategy(ctx, "acme", "demi", 1); err != nil {
		t.Fatalf("DeleteReleaseStrategy: %v", err)
	}
	if _, err = st.GetReleaseStrategy(ctx, "acme", "demi", 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
