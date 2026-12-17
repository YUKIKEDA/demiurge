package verify

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"demiurge/internal/db"
)

func TestProductCharterSaveLoadAndDiff(t *testing.T) {
	specsDir := t.TempDir()
	ch := ProductCharter{
		Name:       "DemiurgeTest",
		Tagline:    "Assurance Platform",
		Version:    "1.2.0",
		RepoURL:    "https://github.com/YUKIKEDA/demiurge",
		Purpose:    "品質保証を自動化する。",
		Personas:   []ProductPersona{{Role: "PO", Goal: "戦略と実装の整合性を把握する"}},
		Principles: []string{"Single Binary"},
		NonGoals:   []string{"No generic Kanban"},
		BodyMD:     "## Mission\n機械検証を徹底する。",
	}

	if _, err := SaveProductCharter(specsDir, ProductCharter{Name: "Invalid"}); err == nil {
		t.Fatalf("expected validation error for missing purpose/personas/principles/non_goals")
	}

	saved, err := SaveProductCharter(specsDir, ch)
	if err != nil {
		t.Fatalf("SaveProductCharter: %v", err)
	}
	if !saved.Loaded || saved.Name != "DemiurgeTest" || len(saved.Personas) != 1 || saved.Personas[0].Role != "PO" {
		t.Fatalf("unexpected saved charter: %+v", saved)
	}
	if !strings.Contains(saved.BodyMD, "機械検証を徹底する") {
		t.Fatalf("expected BodyMD preserved, got %q", saved.BodyMD)
	}

	modified := saved
	modified.Version = "1.3.0"
	diff, err := DiffProductCharter(specsDir, &modified)
	if err != nil {
		t.Fatalf("DiffProductCharter: %v", err)
	}
	if !diff.HasChanges || !strings.Contains(diff.UnifiedDiff, "+version: 1.3.0") {
		t.Fatalf("expected unified diff with +version: 1.3.0, got hasChanges=%v diff=\n%s", diff.HasChanges, diff.UnifiedDiff)
	}
}

func TestStrategyGitOpsSyncAndProgressAggregation(t *testing.T) {
	ctx := context.Background()
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	specsDir := t.TempDir()
	// Create minimal STORY -> REQ -> SPEC files so BootstrapFromDir runs AND skips strategy/.
	for _, sub := range []string{"story", "req", "spec", "strategy"} {
		if mkErr := os.MkdirAll(filepath.Join(specsDir, sub), 0o755); mkErr != nil {
			t.Fatalf("MkdirAll %s: %v", sub, mkErr)
		}
	}
	if err = os.WriteFile(filepath.Join(specsDir, "story", "STORY-001.md"), []byte(`---
key: STORY-001
item_type: story
title: 品質監査ストーリー
component: verify
priority: 1
status: approved
---
ストーリー本文
`), 0o644); err != nil {
		t.Fatalf("write STORY-001: %v", err)
	}
	if err = os.WriteFile(filepath.Join(specsDir, "req", "REQ-001.md"), []byte(`---
key: REQ-001
item_type: req
title: 品質要件
component: verify
priority: 1
status: approved
links:
  - target: STORY-001
    type: derives_from
---
要件本文
`), 0o644); err != nil {
		t.Fatalf("write REQ-001: %v", err)
	}
	if err = os.WriteFile(filepath.Join(specsDir, "spec", "SPEC-001.md"), []byte(`---
key: SPEC-001
item_type: spec
title: EARS仕様
component: verify
priority: 1
status: approved
links:
  - target: REQ-001
    type: derives_from
---
## 受け入れ条件
- WHEN ユーザーが検証を実行したとき、システムは EARS 構文とテスト結果を返却する
`), 0o644); err != nil {
		t.Fatalf("write SPEC-001: %v", err)
	}
	stratFile := filepath.Join(specsDir, "strategy", "STRAT-001.md") //nolint:misspell
	stratKey := "STRAT-001"                                          //nolint:misspell
	if err = os.WriteFile(stratFile, []byte("---\nkey: "+stratKey+"\n"+`
title: 6層品質保証の確立
target_persona: Product Owner
kpi_name: 品質保証スコア
kpi_target: "95"
kpi_current: "90"
kpi_unit: "%"
priority_score: 95
timeframe: 2026-Q4
status: active
linked_stories:
  - STORY-001
---
戦略目的の説明
`), 0o644); err != nil {
		t.Fatalf("write strategy file: %v", err)
	}

	nItems, err := BootstrapFromDir(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("BootstrapFromDir: %v", err)
	}
	if nItems != 3 {
		t.Fatalf("expected 3 items (skipping strategy/), got %d", nItems)
	}

	nStrat, err := SyncStrategyFromDir(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("SyncStrategyFromDir: %v", err)
	}
	if nStrat != 1 {
		t.Fatalf("expected 1 strategy synced, got %d", nStrat)
	}

	diffs, err := DiffStrategyWithDir(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("DiffStrategyWithDir: %v", err)
	}
	if len(diffs) != 1 || diffs[0].Status != "in_sync" {
		t.Fatalf("expected in_sync, got %+v", diffs)
	}

	// Create another theme in DB and verify diff -> export -> in_sync.
	if _, err = st.CreateStrategyTheme(ctx, db.StrategyTheme{
		Title:         "新規テーマ",
		TargetPersona: "QA Engineer",
		KPIName:       "テストPASS率",
		KPITarget:     "100",
		KPIUnit:       "%",
		PriorityScore: 80,
		Timeframe:     "2026-Q4",
	}); err != nil {
		t.Fatalf("CreateStrategyTheme: %v", err)
	}
	diffs, err = DiffStrategyWithDir(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("DiffStrategyWithDir 2: %v", err)
	}
	if len(diffs) != 2 || diffs[1].Status != "only_in_db" {
		t.Fatalf("expected second theme only_in_db, got %+v", diffs)
	}
	exported, err := ExportStrategyToDir(ctx, st, specsDir)
	if err != nil || exported != 2 {
		t.Fatalf("ExportStrategyToDir: n=%d err=%v", exported, err)
	}

	// Verify ComputeStrategyProgress aggregates STORY-001 -> REQ-001 -> SPEC-001.
	themes, err := st.ListStrategyThemes(ctx, "all")
	if err != nil {
		t.Fatalf("ListStrategyThemes: %v", err)
	}
	report := AssuranceReport{
		Requirements: []ReqAssurance{
			{
				Specs: []SpecAssurance{
					{
						Spec:            db.Item{Key: "SPEC-001"},
						EARS:            EARSSpecLint{Valid: true},
						Implementations: []CodeEvidence{{SpecKey: "SPEC-001", File: "a.go", Line: 1}},
						Tests:           []CodeEvidence{{Symbol: "TestA", Status: "pass"}},
						AssuranceStatus: "verified",
					},
				},
			},
		},
	}
	withProg, err := ComputeStrategyProgress(ctx, st, themes, report)
	if err != nil {
		t.Fatalf("ComputeStrategyProgress: %v", err)
	}
	if len(withProg) != 2 {
		t.Fatalf("expected 2 themes, got %d", len(withProg))
	}
	p1 := withProg[0].Progress
	if p1.StoryCount != 1 || p1.ReqCount != 1 || p1.SpecCount != 1 || p1.EARSCompliancePct != 100 || p1.TestPassPct != 100 || p1.OverallReadinessPct != 100 {
		t.Fatalf("unexpected progress for first theme: %+v", p1)
	}
	p2 := withProg[1].Progress
	if !p2.HasStoryGap || p2.StoryCount != 0 {
		t.Fatalf("expected HasStoryGap=true for second theme, got %+v", p2)
	}
}
