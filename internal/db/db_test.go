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

// @relation(SPEC-002)
func TestDeleteLink(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	req, err := st.CreateItem(ctx, Item{ItemType: "req", Title: "上位要件", Status: "approved", CreatedBy: "tester"})
	if err != nil {
		t.Fatalf("create req: %v", err)
	}
	spec, err := st.CreateItem(ctx, Item{ItemType: "spec", Title: "外部仕様", Status: "approved", CreatedBy: "tester"})
	if err != nil {
		t.Fatalf("create spec: %v", err)
	}
	if err = st.CreateLink(ctx, spec.ID, req.ID, "derives_from", "tester"); err != nil {
		t.Fatalf("create link: %v", err)
	}

	links, err := st.ListLinksForItem(ctx, spec.ID)
	if err != nil || len(links) != 1 {
		t.Fatalf("expected 1 link, got %d (err=%v)", len(links), err)
	}
	linkID := links[0].ID

	if err = st.DeleteLink(ctx, linkID); err != nil {
		t.Fatalf("delete link failed: %v", err)
	}
	linksAfter, err := st.ListLinksForItem(ctx, spec.ID)
	if err != nil || len(linksAfter) != 0 {
		t.Fatalf("expected 0 links after delete, got %d (err=%v)", len(linksAfter), err)
	}

	// Deleting again or non-existent ID returns ErrNotFound
	if err = st.DeleteLink(ctx, linkID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for deleted link, got %v", err)
	}
	if err = st.DeleteLink(ctx, 999999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown link, got %v", err)
	}
}
