package db

import (
	"context"
	"errors"
	"testing"
)

func TestStrategyThemesCRUDValidationAndStoryLinks(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Seed two STORY items and one REQ item.
	if _, err = st.CreateItem(ctx, Item{
		Key: "STORY-001", ItemType: "story", Title: "6層品質保証", Status: "approved", Component: "verify", Priority: 1, CreatedBy: "test",
	}); err != nil {
		t.Fatalf("CreateItem STORY-001: %v", err)
	}
	if _, err = st.CreateItem(ctx, Item{
		Key: "STORY-002", ItemType: "story", Title: "全文検索と影響範囲", Status: "approved", Component: "db", Priority: 1, CreatedBy: "test",
	}); err != nil {
		t.Fatalf("CreateItem STORY-002: %v", err)
	}
	if _, err = st.CreateItem(ctx, Item{
		Key: "REQ-001", ItemType: "req", Title: "単一バイナリ", Status: "approved", Component: "ops", Priority: 1, CreatedBy: "test",
	}); err != nil {
		t.Fatalf("CreateItem REQ-001: %v", err)
	}

	// Guardrail: target_persona and KPI fields must be required.
	if _, err = st.CreateStrategyTheme(ctx, StrategyTheme{
		Title:     "曖昧な戦略",
		KPIName:   "品質スコア",
		KPITarget: "90%",
	}); !errors.Is(err, ErrInvalidStrategyInput) {
		t.Fatalf("expected ErrInvalidStrategyInput for missing target_persona, got %v", err)
	}
	if _, err = st.CreateStrategyTheme(ctx, StrategyTheme{
		Title:         "KPIなし戦略",
		TargetPersona: "Product Owner",
	}); !errors.Is(err, ErrInvalidStrategyInput) {
		t.Fatalf("expected ErrInvalidStrategyInput for missing KPI, got %v", err)
	}

	// Create valid strategy themes.
	s1, err := st.CreateStrategyTheme(ctx, StrategyTheme{
		Title:         "6層品質保証の完全自動化",
		Objective:     "全仕様をEARS・実装証跡・実測テストで検証可能にする",
		TargetPersona: "Product Owner / QA Engineer",
		KPIName:       "総合品質保証スコア",
		KPITarget:     "95",
		KPICurrent:    "88",
		KPIUnit:       "%",
		PriorityScore: 95,
		Timeframe:     "2026-Q4",
		Status:        "active",
		LinkedStories: []string{"STORY-001"},
	})
	if err != nil {
		t.Fatalf("CreateStrategyTheme s1: %v", err)
	}
	if s1.Key != "STRAT-001" { //nolint:misspell
		t.Fatalf("expected STRAT-001, got %s", s1.Key) //nolint:misspell
	}
	if len(s1.LinkedStories) != 1 || s1.LinkedStories[0] != "STORY-001" {
		t.Fatalf("expected [STORY-001], got %+v", s1.LinkedStories)
	}

	s2, err := st.CreateStrategyTheme(ctx, StrategyTheme{
		Title:         "高速影響分析",
		TargetPersona: "Software Engineer",
		KPIName:       "影響範囲特定時間",
		KPITarget:     "5",
		KPICurrent:    "12",
		KPIUnit:       "min",
		PriorityScore: 80,
		Timeframe:     "2026-Q4",
	})
	if err != nil {
		t.Fatalf("CreateStrategyTheme s2: %v", err)
	}
	if s2.Key != "STRAT-002" { //nolint:misspell
		t.Fatalf("expected STRAT-002, got %s", s2.Key) //nolint:misspell
	}

	// Unlinked stories should contain STORY-002 only.
	unlinked, err := st.ListUnlinkedStoriesForStrategy(ctx)
	if err != nil {
		t.Fatalf("ListUnlinkedStoriesForStrategy: %v", err)
	}
	if len(unlinked) != 1 || unlinked[0].Key != "STORY-002" {
		t.Fatalf("expected [STORY-002] unlinked, got %+v", unlinked)
	}

	// Reject linking non-STORY item.
	if err = st.LinkStrategyStory(ctx, s2.Key, "REQ-001", "test"); !errors.Is(err, ErrInvalidStrategyInput) { //nolint:misspell
		t.Fatalf("expected ErrInvalidStrategyInput when linking REQ-001, got %v", err)
	}

	// Link and unlink STORY-002.
	if err = st.LinkStrategyStory(ctx, s2.Key, "STORY-002", "test"); err != nil {
		t.Fatalf("LinkStrategyStory: %v", err)
	}
	unlinked, err = st.ListUnlinkedStoriesForStrategy(ctx)
	if err != nil {
		t.Fatalf("ListUnlinkedStoriesForStrategy after link: %v", err)
	}
	if len(unlinked) != 0 {
		t.Fatalf("expected 0 unlinked stories, got %d", len(unlinked))
	}

	// Update theme.
	s1.KPICurrent = "92"
	s1.PriorityScore = 98
	updated, err := st.UpdateStrategyTheme(ctx, s1.Key, s1)
	if err != nil {
		t.Fatalf("UpdateStrategyTheme: %v", err)
	}
	if updated.KPICurrent != "92" || updated.PriorityScore != 98 {
		t.Fatalf("unexpected updated theme: %+v", updated)
	}

	// Unlink and delete.
	if err = st.UnlinkStrategyStory(ctx, s2.Key, "STORY-002"); err != nil {
		t.Fatalf("UnlinkStrategyStory: %v", err)
	}
	if err = st.DeleteStrategyTheme(ctx, s2.Key); err != nil {
		t.Fatalf("DeleteStrategyTheme: %v", err)
	}
	list, err := st.ListStrategyThemes(ctx, "all")
	if err != nil {
		t.Fatalf("ListStrategyThemes: %v", err)
	}
	if len(list) != 1 || list[0].Key != s1.Key {
		t.Fatalf("expected only %s, got %+v", s1.Key, list)
	}
}
