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

func TestItemRevisionsListGetAndRollback(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	created, err := st.CreateItem(ctx, Item{
		ItemType:  "spec",
		Title:     "初期タイトル",
		BodyMD:    "v1 本文",
		Status:    "draft",
		Component: "specs",
		CreatedBy: "alice",
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	_, err = st.UpdateItem(ctx, created.Key, "改訂タイトル", "v2 本文", "approved", "", 0, "bob", "レビュー反映")
	if err != nil {
		t.Fatalf("update item v2: %v", err)
	}

	revs, err := st.ListItemRevisions(ctx, created.ID)
	if err != nil {
		t.Fatalf("list revisions: %v", err)
	}
	if len(revs) != 2 {
		t.Fatalf("expected 2 revisions, got %d", len(revs))
	}
	if revs[0].Version != 2 || revs[1].Version != 1 {
		t.Fatalf("expected descending versions [2, 1], got [%d, %d]", revs[0].Version, revs[1].Version)
	}
	if revs[0].ChangedBy != "bob" || revs[0].ChangeNote != "レビュー反映" {
		t.Fatalf("unexpected v2 metadata: %+v", revs[0])
	}

	rev1, err := st.GetItemRevision(ctx, created.ID, 1)
	if err != nil {
		t.Fatalf("get revision 1: %v", err)
	}
	if rev1.Title != "初期タイトル" || rev1.BodyMD != "v1 本文" || rev1.Status != "draft" {
		t.Fatalf("unexpected v1 content: %+v", rev1)
	}
	if _, missingErr := st.GetItemRevision(ctx, created.ID, 99); !errors.Is(missingErr, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing version, got %v", missingErr)
	}

	restored, newVer, err := st.RollbackItemToRevision(ctx, created.Key, 1, "carol", "")
	if err != nil {
		t.Fatalf("rollback to v1: %v", err)
	}
	if newVer != 3 {
		t.Fatalf("expected new version 3, got %d", newVer)
	}
	if restored.Title != "初期タイトル" || restored.BodyMD != "v1 本文" || restored.Status != "draft" {
		t.Fatalf("unexpected restored item: %+v", restored)
	}

	revsAfter, err := st.ListItemRevisions(ctx, created.ID)
	if err != nil {
		t.Fatalf("list revisions after rollback: %v", err)
	}
	if len(revsAfter) != 3 || revsAfter[0].Version != 3 {
		t.Fatalf("expected 3 revisions with v3 first, got %+v", revsAfter)
	}
	if revsAfter[0].ChangedBy != "carol" || revsAfter[0].ChangeNote != "v1 へロールバック" {
		t.Fatalf("unexpected rollback revision metadata: %+v", revsAfter[0])
	}

	if _, _, missingKeyErr := st.RollbackItemToRevision(ctx, "SPEC-999", 1, "carol", ""); !errors.Is(missingKeyErr, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing item key, got %v", missingKeyErr)
	}
	if _, _, missingVerErr := st.RollbackItemToRevision(ctx, created.Key, 99, "carol", ""); !errors.Is(missingVerErr, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing target version, got %v", missingVerErr)
	}
}
