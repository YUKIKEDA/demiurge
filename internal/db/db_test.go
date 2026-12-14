package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// @relation(SPEC-001)
func TestFTS5JapaneseAndHyphenSanitization(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	spec, err := st.CreateItem(ctx, Item{
		ItemType:  "spec",
		Title:     "設定ファイル読み込みとリトライ制御",
		BodyMD:    "タイムアウト時に最大3回リトライすること。",
		Status:    "approved",
		Component: "config",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	if spec.Key != "SPEC-001" {
		t.Fatalf("expected SPEC-001, got %s", spec.Key)
	}

	// ハイフン付きキー検索でFTS5構文エラーにならないこと
	res, err := st.SearchSimilar(ctx, "SPEC-001", 10)
	if err != nil {
		t.Fatalf("search SPEC-001 failed: %v", err)
	}
	if len(res) != 1 || res[0].Key != "SPEC-001" {
		t.Fatalf("expected 1 hit for SPEC-001, got %d", len(res))
	}

	// 日本語部分一致（trigram）
	resJP, err := st.SearchSimilar(ctx, "リトライ制御", 10)
	if err != nil {
		t.Fatalf("search Japanese failed: %v", err)
	}
	if len(resJP) != 1 {
		t.Fatalf("expected 1 hit for Japanese trigram, got %d", len(resJP))
	}

	// 2文字クエリ（LIKEフォールバック）
	resShort, err := st.SearchSimilar(ctx, "設定", 10)
	if err != nil {
		t.Fatalf("search short Japanese failed: %v", err)
	}
	if len(resShort) != 1 {
		t.Fatalf("expected 1 hit for 2-char fallback, got %d", len(resShort))
	}

	// ヒット0件でも nil ではなく空スライスを返すこと
	resEmpty, err := st.SearchSimilar(ctx, "存在しないキーワード", 10)
	if err != nil {
		t.Fatalf("search empty failed: %v", err)
	}
	if resEmpty == nil || len(resEmpty) != 0 {
		t.Fatalf("expected empty non-nil slice, got %#v", resEmpty)
	}
}

// @relation(SPEC-002)
func TestDAGCyclePreventionAndTraceDown(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	req, _ := st.CreateItem(ctx, Item{ItemType: "req", Title: "上位要件", Status: "approved", CreatedBy: "tester"})
	spec, _ := st.CreateItem(ctx, Item{ItemType: "spec", Title: "外部仕様", Status: "approved", CreatedBy: "tester"})

	if err := st.CreateLink(ctx, spec.ID, req.ID, "derives_from", "tester"); err != nil {
		t.Fatalf("create valid link: %v", err)
	}
	// 逆方向リンクで循環を発生させようとすると ErrCycleDetected
	if err := st.CreateLink(ctx, req.ID, spec.ID, "derives_from", "tester"); !errors.Is(err, ErrCycleDetected) {
		t.Fatalf("expected ErrCycleDetected, got %v", err)
	}

	traced, err := st.TraceDown(ctx, req.Key)
	if err != nil {
		t.Fatalf("TraceDown failed: %v", err)
	}
	if len(traced) != 2 {
		t.Fatalf("expected 2 traced items, got %d", len(traced))
	}
}

// @relation(SPEC-010)
func TestAssuranceSnapshotDeduplicationAndTrendOrder(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	s1 := AssuranceSnapshot{
		CommitSHA:       "abc1234",
		Source:          "live_verify",
		AssuranceScore:  82.5,
		EARSValidSpecs:  9,
		TotalSpecs:      10,
		ImplCovered:     10,
		TestCovered:     8,
		LiveTestsTotal:  8,
		LiveTestsPassed: 7,
		LiveTestsFailed: 1,
	}
	rec1, inserted, err := st.RecordAssuranceSnapshot(ctx, s1)
	if err != nil || !inserted || rec1.ID == 0 {
		t.Fatalf("expected first snapshot insert, got inserted=%v id=%d err=%v", inserted, rec1.ID, err)
	}

	// Exact duplicate (same SHA + same metrics) must be suppressed.
	_, dupInserted, err := st.RecordAssuranceSnapshot(ctx, s1)
	if err != nil || dupInserted {
		t.Fatalf("expected duplicate snapshot to be suppressed, got inserted=%v err=%v", dupInserted, err)
	}

	// Same SHA with improved metrics must be recorded.
	s2 := s1
	s2.AssuranceScore = 95.0
	s2.LiveTestsPassed = 8
	s2.LiveTestsFailed = 0
	_, ins2, err := st.RecordAssuranceSnapshot(ctx, s2)
	if err != nil || !ins2 {
		t.Fatalf("expected changed metric snapshot to be recorded, got ins=%v err=%v", ins2, err)
	}

	// Different SHA with same metrics must be recorded.
	s3 := s2
	s3.CommitSHA = "def5678"
	s3.Source = "self_check"
	_, ins3, err := st.RecordAssuranceSnapshot(ctx, s3)
	if err != nil || !ins3 {
		t.Fatalf("expected new commit snapshot to be recorded, got ins=%v err=%v", ins3, err)
	}

	snaps, err := st.ListAssuranceSnapshots(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 3 {
		t.Fatalf("expected 3 snapshots, got %d", len(snaps))
	}
	if snaps[0].AssuranceScore != 82.5 || snaps[1].AssuranceScore != 95.0 || snaps[2].CommitSHA != "def5678" {
		t.Fatalf("unexpected chronological order: %+v", snaps)
	}

	// Verify limit returns latest N in chronological order.
	latest2, err := st.ListAssuranceSnapshots(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(latest2) != 2 || latest2[0].CommitSHA != "abc1234" || latest2[1].CommitSHA != "def5678" {
		t.Fatalf("unexpected limited snapshots: %+v", latest2)
	}
}
