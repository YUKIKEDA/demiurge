package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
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

// @relation(SPEC-001)
// @relation(SPEC-002)
func TestFreshDatabaseSetsUserVersionAndIdempotentReopen(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "fresh.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}

	ver, err := st.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if ver != LatestSchemaVersion() {
		t.Fatalf("expected user_version %d, got %d", LatestSchemaVersion(), ver)
	}

	applied, err := st.AppliedMigrations(ctx)
	if err != nil {
		t.Fatalf("list applied migrations: %v", err)
	}
	if len(applied) != LatestSchemaVersion() || applied[0].Version != 1 || applied[0].Name != "initial_schema" {
		t.Fatalf("unexpected applied migrations: %#v", applied)
	}

	created, err := st.CreateItem(ctx, Item{
		ItemType:  "spec",
		Title:     "永続化確認テスト",
		BodyMD:    "再オープン後も保持されること",
		Status:    "approved",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	if closeErr := st.Close(); closeErr != nil {
		t.Fatalf("close db: %v", closeErr)
	}

	// Re-open the same DB to verify migration idempotency.
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer func() { _ = st2.Close() }()

	ver2, err := st2.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("read schema version on reopen: %v", err)
	}
	if ver2 != LatestSchemaVersion() {
		t.Fatalf("expected user_version %d after reopen, got %d", LatestSchemaVersion(), ver2)
	}

	applied2, err := st2.AppliedMigrations(ctx)
	if err != nil {
		t.Fatalf("list applied migrations on reopen: %v", err)
	}
	if len(applied2) != LatestSchemaVersion() {
		t.Fatalf("expected %d applied migration records after reopen, got %d", LatestSchemaVersion(), len(applied2))
	}

	got, err := st2.GetItemByKey(ctx, created.Key)
	if err != nil {
		t.Fatalf("get item after reopen: %v", err)
	}
	if got.Title != created.Title {
		t.Fatalf("expected title %q, got %q", created.Title, got.Title)
	}
}

// @relation(SPEC-001)
func TestLegacyUnmanagedV0DatabaseAdoptsBaselineSafely(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy_v0.db")

	// Simulate a legacy v0 database created directly with schema.sql and PRAGMA user_version = 0.
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", dbPath)
	rawConn, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	if _, execErr := rawConn.ExecContext(ctx, schemaSQL); execErr != nil {
		_ = rawConn.Close()
		t.Fatalf("seed legacy schema: %v", execErr)
	}
	if _, execErr := rawConn.ExecContext(
		ctx,
		`INSERT INTO items(id, key, item_type, title, body_md, status, component, priority, created_by)
		 VALUES ('legacy-1', 'SPEC-001', 'spec', '既存レガシー仕様', 'マイグレーション前から存在するデータ', 'approved', 'db', 1, 'legacy')`,
	); execErr != nil {
		_ = rawConn.Close()
		t.Fatalf("insert legacy row: %v", execErr)
	}
	if _, execErr := rawConn.ExecContext(ctx, `UPDATE key_sequences SET next_val = 2 WHERE item_type = 'spec'`); execErr != nil {
		_ = rawConn.Close()
		t.Fatalf("bump legacy sequence: %v", execErr)
	}
	legacyVer, err := readUserVersion(ctx, rawConn)
	if err != nil || legacyVer != 0 {
		_ = rawConn.Close()
		t.Fatalf("expected legacy user_version=0, got %d (err=%v)", legacyVer, err)
	}
	_ = rawConn.Close()

	// Open with db.Open() and verify safe adoption to baseline v1 without data loss.
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open legacy db via Store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if ver != LatestSchemaVersion() {
		t.Fatalf("expected user_version %d, got %d", LatestSchemaVersion(), ver)
	}

	applied, err := st.AppliedMigrations(ctx)
	if err != nil {
		t.Fatalf("list applied migrations: %v", err)
	}
	if len(applied) == 0 || !strings.Contains(applied[0].Name, "adopted legacy v0") {
		t.Fatalf("expected v1 record to indicate legacy adoption, got %#v", applied)
	}

	got, err := st.GetItemByKey(ctx, "SPEC-001")
	if err != nil {
		t.Fatalf("legacy row should remain intact: %v", err)
	}
	if got.Title != "既存レガシー仕様" {
		t.Fatalf("unexpected legacy row title: %q", got.Title)
	}

	// Ensure FTS5 and key sequence still work cleanly after adoption.
	hits, err := st.SearchSimilar(ctx, "レガシー仕様", 5)
	if err != nil || len(hits) != 1 {
		t.Fatalf("expected FTS5 search to find legacy row, got len=%d err=%v", len(hits), err)
	}
	nextItem, err := st.CreateItem(ctx, Item{
		ItemType:  "spec",
		Title:     "移行後新規仕様",
		Status:    "draft",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("create item after adoption: %v", err)
	}
	if nextItem.Key != "SPEC-002" {
		t.Fatalf("expected sequence to continue at SPEC-002, got %s", nextItem.Key)
	}
}

func TestSequentialMigrationUpgradeAndTransactionalRollback(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	baseVer := LatestSchemaVersion()
	step1Ver := baseVer + 1
	step2Ver := baseVer + 2
	brokenVer := baseVer + 3

	// Upgrade sequentially beyond defaultMigrations.
	customUpgrades := append(append([]Migration{}, defaultMigrations...),
		Migration{
			Version: step1Ver,
			Name:    "add_audit_notes_table",
			SQL:     `CREATE TABLE audit_notes (id INTEGER PRIMARY KEY AUTOINCREMENT, note TEXT NOT NULL);`,
		},
		Migration{
			Version: step2Ver,
			Name:    "seed_audit_note",
			Fn: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `INSERT INTO audit_notes(note) VALUES ('migrated')`)
				return err
			},
		},
	)

	if err := applyMigrations(ctx, st.DB, customUpgrades); err != nil {
		t.Fatalf("apply sequential upgrades: %v", err)
	}
	ver, err := st.SchemaVersion(ctx)
	if err != nil || ver != step2Ver {
		t.Fatalf("expected user_version=%d, got %d (err=%v)", step2Ver, ver, err)
	}
	var note string
	if scanErr := st.DB.QueryRowContext(ctx, `SELECT note FROM audit_notes LIMIT 1`).Scan(&note); scanErr != nil || note != "migrated" {
		t.Fatalf("expected seeded audit note, got %q (err=%v)", note, scanErr)
	}

	// Re-applying the same migration set must be idempotent (no duplicate seed row).
	if reErr := applyMigrations(ctx, st.DB, customUpgrades); reErr != nil {
		t.Fatalf("idempotent re-apply failed: %v", reErr)
	}
	var noteCount int
	if countErr := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_notes`).Scan(&noteCount); countErr != nil || noteCount != 1 {
		t.Fatalf("expected exactly 1 audit note after idempotent re-apply, got %d (err=%v)", noteCount, countErr)
	}

	// Now attempt a broken migration that performs valid DDL then fails: verify full transaction rollback.
	withBroken := append(append([]Migration{}, customUpgrades...), Migration{
		Version: brokenVer,
		Name:    "broken_migration",
		SQL: `
			CREATE TABLE should_be_rolled_back (id INTEGER PRIMARY KEY);
			INSERT INTO non_existent_table(x) VALUES (1);
		`,
	})
	if failErr := applyMigrations(ctx, st.DB, withBroken); failErr == nil {
		t.Fatalf("expected broken migration v%d to fail", brokenVer)
	}

	verAfterFail, err := st.SchemaVersion(ctx)
	if err != nil || verAfterFail != step2Ver {
		t.Fatalf("expected user_version to remain %d after rollback, got %d (err=%v)", step2Ver, verAfterFail, err)
	}

	var rolledBackTable string
	err = st.DB.QueryRowContext(
		ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'should_be_rolled_back'`,
	).Scan(&rolledBackTable)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected should_be_rolled_back table to be rolled back, got name=%q err=%v", rolledBackTable, err)
	}

	applied, err := st.AppliedMigrations(ctx)
	if err != nil {
		t.Fatalf("list applied migrations after rollback: %v", err)
	}
	if len(applied) != step2Ver {
		t.Fatalf("expected %d applied migrations after rollback, got %d: %#v", step2Ver, len(applied), applied)
	}
}

func TestRejectsNewerSchemaVersion(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "future.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, execErr := st.DB.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", LatestSchemaVersion()+10)); execErr != nil {
		_ = st.Close()
		t.Fatalf("bump user_version: %v", execErr)
	}
	_ = st.Close()

	_, err = Open(dbPath)
	if !errors.Is(err, ErrSchemaVersionTooNew) {
		t.Fatalf("expected ErrSchemaVersionTooNew, got %v", err)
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

func TestGetComponentStats_CanonicalBucketsAndAliasFiltering(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	mustCreate := func(it Item) Item {
		t.Helper()
		created, err := st.CreateItem(ctx, it)
		if err != nil {
			t.Fatalf("CreateItem(%s/%s): %v", it.ItemType, it.Component, err)
		}
		return created
	}

	req1 := mustCreate(Item{ItemType: "req", Title: "運用要件1", Component: "ops", Status: "approved", CreatedBy: "tester"})
	req2 := mustCreate(Item{ItemType: "req", Title: "設定要件2", Component: "config", Status: "approved", CreatedBy: "tester"})
	_ = mustCreate(Item{ItemType: "story", Title: "コアストーリー", Component: "core", Status: "approved", CreatedBy: "tester"})
	specOps := mustCreate(Item{ItemType: "spec", Title: "運用・設定仕様", Component: "config", Status: "approved", CreatedBy: "tester"})
	_ = mustCreate(Item{ItemType: "spec", Title: "検証仕様1", Component: "verify", Status: "approved", CreatedBy: "tester"})
	_ = mustCreate(Item{ItemType: "spec", Title: "検証仕様2", Component: "github", Status: "approved", CreatedBy: "tester"})
	_ = mustCreate(Item{ItemType: "spec", Title: "UI仕様1", Component: "ui", Status: "approved", CreatedBy: "tester"})
	_ = mustCreate(Item{ItemType: "spec", Title: "UI仕様2", Component: "web-ui", Status: "approved", CreatedBy: "tester"})
	_ = mustCreate(Item{ItemType: "req", Title: "未分類要件", Component: "", Status: "draft", CreatedBy: "tester"})

	// Link specOps to two REQs so GetTraceMatrix emits two rows for the same SPEC.
	if err := st.CreateLink(ctx, specOps.ID, req1.ID, "derives_from", "tester"); err != nil {
		t.Fatalf("link req1: %v", err)
	}
	if err := st.CreateLink(ctx, specOps.ID, req2.ID, "derives_from", "tester"); err != nil {
		t.Fatalf("link req2: %v", err)
	}

	repo, err := st.UpsertGitHubRepo(ctx, "example-org", "stats-repo", "main", "")
	if err != nil {
		t.Fatalf("UpsertGitHubRepo: %v", err)
	}
	res, err := st.DB.ExecContext(ctx, `
		INSERT INTO github_pull_requests (repo_id, pr_number, title, body, html_url, state, head_sha, ci_status, updated_at_gh)
		VALUES (?, 1, 'feat: ops', 'Implements SPEC', 'https://example.com/pr/1', 'open', 'abc123', 'success', CURRENT_TIMESTAMP)`,
		repo.ID,
	)
	if err != nil {
		t.Fatalf("insert pr: %v", err)
	}
	prID, _ := res.LastInsertId()
	if err = st.LinkItemPR(ctx, specOps.ID, prID, "pr_body"); err != nil {
		t.Fatalf("LinkItemPR: %v", err)
	}
	if _, err = st.SaveConsistencyCheck(ctx, ConsistencyCheck{
		ItemID:     specOps.ID,
		PRID:       prID,
		CheckedSHA: "abc123",
		Verdict:    "consistent",
		Summary:    "ok",
	}); err != nil {
		t.Fatalf("SaveConsistencyCheck: %v", err)
	}

	stats, err := st.GetComponentStats(ctx)
	if err != nil {
		t.Fatalf("GetComponentStats: %v", err)
	}

	byComp := make(map[string]ComponentStat, len(stats))
	for _, s := range stats {
		if _, dup := byComp[s.Component]; dup {
			t.Fatalf("duplicate component bucket %q in %+v", s.Component, stats)
		}
		byComp[s.Component] = s
		if s.Consistent+s.Warning+s.Inconsistent+s.Unverified != s.SpecCount {
			t.Fatalf("verdict sum mismatch for %q: %+v", s.Component, s)
		}
	}

	if len(stats) != 4 {
		t.Fatalf("expected 4 canonical buckets [ops, verify, ui, (未分類)], got %d: %+v", len(stats), stats)
	}
	if stats[len(stats)-1].Component != "(未分類)" {
		t.Fatalf("expected (未分類) last, got %+v", stats)
	}

	ops := byComp["ops"]
	if ops.TotalItems != 4 || ops.ReqCount != 2 || ops.SpecCount != 1 || ops.Consistent != 1 {
		t.Fatalf("unexpected ops bucket: %+v", ops)
	}
	if v := byComp["verify"]; v.TotalItems != 2 || v.SpecCount != 2 {
		t.Fatalf("unexpected verify bucket: %+v", v)
	}
	if u := byComp["ui"]; u.TotalItems != 2 || u.SpecCount != 2 {
		t.Fatalf("unexpected ui bucket: %+v", u)
	}

	opsItems, err := st.ListItems(ctx, "", "", "ops")
	if err != nil {
		t.Fatalf("ListItems(ops): %v", err)
	}
	if len(opsItems) != 4 {
		t.Fatalf("expected ListItems(ops) to match ops+config+core (4 items), got %d", len(opsItems))
	}
}
