package verify

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"demiurge/internal/db"
)

func TestDiscoveryGitOpsBidirectionalSyncAndDiff(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	_, err = st.CreateItem(ctx, db.Item{
		Key: "STORY-001", ItemType: "story", Title: "品質証明書", BodyMD: "body", Status: "approved",
	})
	if err != nil {
		t.Fatal(err)
	}

	specsDir := t.TempDir()
	discDir := filepath.Join(specsDir, "discovery")
	if err = os.MkdirAll(discDir, 0o755); err != nil {
		t.Fatal(err)
	}

	gitMD := `---
key: INSIGHT-001
title: 監査ログの手動集計負荷
source_type: manual_voice
insight_kind: pain_point
target_persona: QAエンジニア
evidence_source: 顧客インタビュー #10
severity: 1
status: addressed
linked_stories:
  - STORY-001
---

四半期監査のたびに証跡を手作業でまとめている。
`
	if err = os.WriteFile(filepath.Join(discDir, "INSIGHT-001.md"), []byte(gitMD), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Diff before import shows only_in_git
	diff1, err := DiffDiscoveryWithDir(ctx, st, specsDir)
	if err != nil {
		t.Fatal(err)
	}
	if diff1.DirtyCount != 1 || diff1.Items[0].SyncState != "only_in_git" {
		t.Fatalf("expected only_in_git before import, got %+v", diff1)
	}

	// 2. Import from specs/discovery
	n, err := SyncDiscoveryFromDir(ctx, st, specsDir)
	if err != nil || n != 1 {
		t.Fatalf("SyncDiscoveryFromDir expected n=1 err=nil, got n=%d err=%v", n, err)
	}

	// 3. Create second insight in DB -> Diff shows only_in_db
	_, err = st.CreateDiscoveryInsight(ctx, db.DiscoveryInsight{
		Title:          "AI市場シグナル: EARS自動検査需要増",
		SourceType:     "auto_market_signal",
		InsightKind:    "market_trend",
		TargetPersona:  "VPoE",
		EvidenceSource: "https://example.com/report",
		Severity:       2,
		SummaryMD:      "市場レポートより抽出。",
	})
	if err != nil {
		t.Fatal(err)
	}
	diff2, err := DiffDiscoveryWithDir(ctx, st, specsDir)
	if err != nil {
		t.Fatal(err)
	}
	if diff2.DirtyCount != 1 {
		t.Fatalf("expected 1 dirty item (only_in_db), got %+v", diff2)
	}

	// 4. Export to specs/discovery -> all in_sync
	expCount, err := ExportDiscoveryToDir(ctx, st, specsDir)
	if err != nil || expCount != 2 {
		t.Fatalf("ExportDiscoveryToDir expected 2, got %d err=%v", expCount, err)
	}
	diff3, err := DiffDiscoveryWithDir(ctx, st, specsDir)
	if err != nil {
		t.Fatal(err)
	}
	if diff3.DirtyCount != 0 || diff3.InSyncCount != 2 {
		t.Fatalf("expected 2 in_sync and 0 dirty after export, got %+v", diff3)
	}
}
