package db

import (
	"context"
	"testing"
)

func TestDiscoveryInsightsCRUDLinksAndGapDetection(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()

	// Guardrail: missing source_type / target_persona / evidence_source must be rejected.
	_, err = st.CreateDiscoveryInsight(ctx, DiscoveryInsight{
		Title:          "根拠なしメモ",
		SourceType:     "manual_voice",
		TargetPersona:  "",
		EvidenceSource: "商談メモ",
	})
	if err == nil {
		t.Fatalf("expected error when target_persona is empty")
	}
	_, err = st.CreateDiscoveryInsight(ctx, DiscoveryInsight{
		Title:          "出典なしメモ",
		SourceType:     "manual_voice",
		TargetPersona:  "QAエンジニア",
		EvidenceSource: "",
	})
	if err == nil {
		t.Fatalf("expected error when evidence_source is empty")
	}

	// Create 2 insights: manual_voice (high severity) and auto_market_signal (high severity).
	ins1, err := st.CreateDiscoveryInsight(ctx, DiscoveryInsight{
		Title:          "リリース前の品質証明書を手動で集めるのが大変",
		SourceType:     "manual_voice",
		InsightKind:    "pain_point",
		TargetPersona:  "QAエンジニア",
		EvidenceSource: "2026-12 顧客インタビュー #12",
		Severity:       1,
		SummaryMD:      "監査時に Excel へ手作業で転記している。",
	})
	if err != nil {
		t.Fatalf("create ins1: %v", err)
	}
	if ins1.Key != "INSIGHT-001" {
		t.Fatalf("expected INSIGHT-001, got %s", ins1.Key)
	}

	ins2, err := st.CreateDiscoveryInsight(ctx, DiscoveryInsight{
		Title:          "競合製品 X が EARS 構文チェックを発表",
		SourceType:     "auto_market_signal",
		InsightKind:    "competitor",
		TargetPersona:  "テックリード",
		EvidenceSource: "https://example.com/competitor-x-ears",
		CompetitorName: "Competitor X",
		Severity:       2,
		SummaryMD:      "AI 市場モニタリングによる自動検出シグナル。",
	})
	if err != nil {
		t.Fatalf("create ins2: %v", err)
	}
	if ins2.Key != "INSIGHT-002" {
		t.Fatalf("expected INSIGHT-002, got %s", ins2.Key)
	}

	// Create two STORY items; link only STORY-001 to INSIGHT-001.
	_, err = st.CreateItem(ctx, Item{
		Key: "STORY-001", ItemType: "story", Title: "根拠付きストーリー", BodyMD: "body", Status: "approved", Priority: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateItem(ctx, Item{
		Key: "STORY-002", ItemType: "story", Title: "根拠未接続ストーリー", BodyMD: "body", Status: "approved", Priority: 2,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err = st.LinkInsightStory(ctx, ins1.Key, "STORY-001", "tester"); err != nil {
		t.Fatalf("LinkInsightStory: %v", err)
	}

	// Filter by source_type
	manualList, err := st.ListDiscoveryInsights(ctx, "manual_voice", "")
	if err != nil || len(manualList) != 1 || manualList[0].Key != "INSIGHT-001" {
		t.Fatalf("unexpected manual_voice filter result: %+v err=%v", manualList, err)
	}
	if len(manualList[0].LinkedStories) != 1 || manualList[0].LinkedStories[0] != "STORY-001" {
		t.Fatalf("expected STORY-001 linked to INSIGHT-001, got %+v", manualList[0].LinkedStories)
	}

	// Gap detection: STORY-002 is unlinked, INSIGHT-002 is high-priority unaddressed.
	gaps, err := st.GetDiscoveryTraceabilityGaps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps.UnlinkedStories) != 1 || gaps.UnlinkedStories[0].Key != "STORY-002" {
		t.Fatalf("expected STORY-002 in unlinked_stories, got %+v", gaps.UnlinkedStories)
	}
	if len(gaps.UnaddressedHighPriorityInsights) != 1 || gaps.UnaddressedHighPriorityInsights[0].Key != "INSIGHT-002" {
		t.Fatalf("expected INSIGHT-002 in unaddressed_high_priority_insights, got %+v", gaps.UnaddressedHighPriorityInsights)
	}

	// Unlink STORY-001 -> STORY-001 becomes unlinked again.
	if err = st.UnlinkInsightStory(ctx, ins1.Key, "STORY-001"); err != nil {
		t.Fatalf("UnlinkInsightStory: %v", err)
	}
	gaps2, err := st.GetDiscoveryTraceabilityGaps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps2.UnlinkedStories) != 2 {
		t.Fatalf("expected 2 unlinked stories after unlink, got %d", len(gaps2.UnlinkedStories))
	}
}
