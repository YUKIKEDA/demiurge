package verify

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"demiurge/internal/db"
	"demiurge/internal/github"
)

type stubSpecsGHAPI struct {
	createdOwner string
	createdRepo  string
	createdTitle string
	createdBody  string
	createdHead  string
	createdBase  string
}

func (s *stubSpecsGHAPI) ListPullRequests(context.Context, string, string, string) ([]github.PRInfo, string, bool, error) {
	return nil, "", false, nil
}
func (s *stubSpecsGHAPI) GetPRFiles(context.Context, string, string, int) ([]github.PRFile, error) {
	return nil, nil
}
func (s *stubSpecsGHAPI) GetCommitCIStatus(context.Context, string, string, string) (github.CIStatusResult, error) {
	return github.CIStatusResult{}, nil
}
func (s *stubSpecsGHAPI) CreateIssue(context.Context, string, string, string, string, []string, []string) (github.IssueResult, error) {
	return github.IssueResult{}, nil
}
func (s *stubSpecsGHAPI) CreatePullRequest(_ context.Context, owner, repo, title, body, head, base string) (github.PRInfo, error) {
	s.createdOwner = owner
	s.createdRepo = repo
	s.createdTitle = title
	s.createdBody = body
	s.createdHead = head
	s.createdBase = base
	return github.PRInfo{
		Number:  42,
		Title:   title,
		HTMLURL: "https://github.com/" + owner + "/" + repo + "/pull/42",
		State:   "open",
	}, nil
}

// @relation(SPEC-008)
func TestSpecsExportRoundTripIdempotency(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	specsDir := filepath.Join(tmp, "specs")

	st, err := db.Open(filepath.Join(tmp, "roundtrip.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Seed a REQ and a SPEC linked via derives_from
	req, err := st.CreateItem(ctx, db.Item{
		ItemType:  "req",
		Title:     "双方向同期要件",
		BodyMD:    "Web UI の変更を specs/*.md へ反映できること。",
		Status:    "approved",
		Component: "verify",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("create req: %v", err)
	}
	spec, err := st.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "双方向同期仕様",
		BodyMD:    "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** 同期を実行したとき\n- **対象:** 同期エンジン\n- **事後条件:** Markdown を書き出す",
		Status:    "approved",
		Component: "verify",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("create spec: %v", err)
	}
	if linkErr := st.CreateLink(ctx, spec.ID, req.ID, "derives_from", "tester"); linkErr != nil {
		t.Fatalf("create link: %v", linkErr)
	}

	// 1. Plan before export -> both added
	plan1, err := PlanSpecsExport(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("plan1: %v", err)
	}
	if plan1.Summary.Added != 2 || plan1.Summary.Modified != 0 || plan1.Summary.Unchanged != 0 {
		t.Fatalf("unexpected plan1 summary: %+v", plan1.Summary)
	}

	// 2. Export all changed items
	expRes, err := ExportSpecs(ctx, st, specsDir, nil)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if expRes.WrittenCount != 2 {
		t.Fatalf("expected 2 written files, got %d", expRes.WrittenCount)
	}

	// 3. Plan after export -> 0 added, 0 modified, 2 unchanged
	plan2, err := PlanSpecsExport(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("plan2: %v", err)
	}
	if plan2.Summary.Added != 0 || plan2.Summary.Modified != 0 || plan2.Summary.Unchanged != 2 {
		t.Fatalf("expected clean plan after export, got %+v", plan2.Summary)
	}

	// 4. Re-bootstrap into the SAME DB -> zero new items and zero spurious revisions
	var revCountBefore int
	if scanErr := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM item_revisions WHERE item_id = ?`, spec.ID).Scan(&revCountBefore); scanErr != nil {
		t.Fatalf("count revisions before: %v", scanErr)
	}
	importedSame, err := BootstrapFromDir(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("re-bootstrap same db: %v", err)
	}
	if importedSame != 0 {
		t.Fatalf("expected 0 newly imported on same db, got %d", importedSame)
	}
	var revCountAfter int
	if scanErr := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM item_revisions WHERE item_id = ?`, spec.ID).Scan(&revCountAfter); scanErr != nil {
		t.Fatalf("count revisions after: %v", scanErr)
	}
	if revCountAfter != revCountBefore {
		t.Fatalf("expected no spurious revision on idempotent bootstrap: before=%d after=%d", revCountBefore, revCountAfter)
	}

	// 5. Bootstrap into a FRESH DB -> content, links, and key_sequences match cleanly
	st2, err := db.Open(filepath.Join(tmp, "fresh.db"))
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer func() { _ = st2.Close() }()

	importedFresh, err := BootstrapFromDir(ctx, st2, specsDir)
	if err != nil {
		t.Fatalf("bootstrap fresh db: %v", err)
	}
	if importedFresh != 2 {
		t.Fatalf("expected 2 imported in fresh db, got %d", importedFresh)
	}
	reloadedSpec, err := st2.GetItemByKey(ctx, spec.Key)
	if err != nil {
		t.Fatalf("get reloaded spec: %v", err)
	}
	if reloadedSpec.Title != spec.Title || strings.TrimSpace(reloadedSpec.BodyMD) != strings.TrimSpace(spec.BodyMD) {
		t.Fatalf("reloaded spec mismatch: got %+v", reloadedSpec)
	}
	links2, err := st2.ListLinksForItem(ctx, reloadedSpec.ID)
	if err != nil || len(links2) != 1 || links2[0].TargetKey != req.Key || links2[0].LinkType != "derives_from" {
		t.Fatalf("reloaded links mismatch: %+v err=%v", links2, err)
	}
	// Creating a new spec on fresh DB must advance sequence (SPEC-002, not collide with SPEC-001)
	nextSpec, err := st2.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "追加仕様",
		BodyMD:    "body",
		Status:    "draft",
		Component: "verify",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("create next spec: %v", err)
	}
	if nextSpec.Key != "SPEC-002" {
		t.Fatalf("expected SPEC-002 after bootstrap sequence sync, got %s", nextSpec.Key)
	}
}

func TestCreateSpecsPRFromWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	ctx := context.Background()
	tmp := t.TempDir()
	bareDir := filepath.Join(tmp, "remote.git")
	repoDir := filepath.Join(tmp, "repo")
	specsDir := filepath.Join(repoDir, "specs")

	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}

	if err := os.MkdirAll(bareDir, 0o755); err != nil {
		t.Fatal(err)
	}
	run(bareDir, "init", "--bare", "-b", "main")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	run(repoDir, "init", "-b", "main")
	run(repoDir, "config", "user.email", "test@example.com")
	run(repoDir, "config", "user.name", "Test User")
	run(repoDir, "remote", "add", "origin", bareDir)
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(repoDir, "add", "README.md")
	run(repoDir, "commit", "-m", "init")
	run(repoDir, "push", "-u", "origin", "main")

	// Export a spec into repoDir/specs
	st, err := db.Open(filepath.Join(tmp, "pr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	_, err = st.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "GitOps PR テスト仕様",
		BodyMD:    "本文",
		Status:    "approved",
		Component: "verify",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	expRes, err := ExportSpecs(ctx, st, specsDir, nil)
	if err != nil {
		t.Fatalf("export specs: %v", err)
	}

	stubGH := &stubSpecsGHAPI{}
	prRes, err := CreateSpecsPRFromWorktree(
		ctx,
		repoDir,
		specsDir,
		expRes.WrittenFiles,
		"docs/specs-sync-test",
		"main",
		"docs(specs): sync specs from Web UI",
		"docs(specs): Web UI からの仕様同期",
		"Exported SPEC-001",
		stubGH,
		"YUKIKEDA",
		"demiurge",
	)
	if err != nil {
		t.Fatalf("CreateSpecsPRFromWorktree failed: %v", err)
	}
	if prRes.PRNumber != 42 || prRes.Branch != "docs/specs-sync-test" || prRes.CommitSHA == "" {
		t.Fatalf("unexpected PR result: %+v", prRes)
	}
	if stubGH.createdHead != "docs/specs-sync-test" || stubGH.createdBase != "main" {
		t.Fatalf("unexpected GH PR call: %+v", stubGH)
	}

	// Verify main branch in repoDir was NOT switched
	curBranch, err := runGit(ctx, repoDir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || curBranch != "main" {
		t.Fatalf("expected repoDir to stay on main, got %q (err=%v)", curBranch, err)
	}
	// Verify remote branch exists on bareDir
	if _, err := runGit(ctx, bareDir, "rev-parse", "--verify", "refs/heads/docs/specs-sync-test"); err != nil {
		t.Fatalf("expected pushed branch on remote bare repo: %v", err)
	}
}

// @relation(SPEC-008)
func TestPlanSpecsExportExcludesDiscoveryAndStrategyManagedFiles(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	specsDir := filepath.Join(tmp, "specs")

	st, err := db.Open(filepath.Join(tmp, "managed.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = st.Close() }()

	managedFiles := []string{
		"product.md",
		"glossary.md",
		"discovery/INSIGHT-001.md",
		"INSIGHT-002.md",
		"strategy/STRAT-001.md", //nolint:misspell
		"STRAT-002.md",          //nolint:misspell
	}
	for _, rel := range managedFiles {
		p := filepath.Join(specsDir, filepath.FromSlash(rel))
		if mkErr := os.MkdirAll(filepath.Dir(p), 0o755); mkErr != nil {
			t.Fatal(mkErr)
		}
		if wErr := os.WriteFile(p, []byte("---\nkey: TEST\n---\nbody\n"), 0o644); wErr != nil {
			t.Fatal(wErr)
		}
	}

	plan, err := PlanSpecsExport(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("PlanSpecsExport: %v", err)
	}
	if plan.Summary.DiskOnly != 0 || len(plan.Files) != 0 {
		t.Fatalf("expected 0 disk_only files for managed non-item files, got summary=%+v files=%+v", plan.Summary, plan.Files)
	}

	// A genuine unmanaged orphan under specs/spec/ must still be detected as disk_only.
	orphanPath := filepath.Join(specsDir, "spec", "SPEC-999.md")
	if mkErr := os.MkdirAll(filepath.Dir(orphanPath), 0o755); mkErr != nil {
		t.Fatal(mkErr)
	}
	if wErr := os.WriteFile(orphanPath, []byte("---\nkey: SPEC-999\nitem_type: spec\ntitle: Orphan\n---\n"), 0o644); wErr != nil {
		t.Fatal(wErr)
	}
	plan2, err := PlanSpecsExport(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("PlanSpecsExport with orphan: %v", err)
	}
	if plan2.Summary.DiskOnly != 1 || len(plan2.Files) != 1 || plan2.Files[0].Key != "SPEC-999" {
		t.Fatalf("expected SPEC-999 disk_only orphan, got summary=%+v files=%+v", plan2.Summary, plan2.Files)
	}

	// A misplaced insight or strategy markdown file under specs/spec/ must NOT be silently ignored.
	misplacedPath := filepath.Join(specsDir, "spec", "INSIGHT-999.md")
	if wErr := os.WriteFile(misplacedPath, []byte("# misplaced\n"), 0o644); wErr != nil {
		t.Fatal(wErr)
	}
	plan3, err := PlanSpecsExport(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("PlanSpecsExport with misplaced insight: %v", err)
	}
	if plan3.Summary.DiskOnly != 2 || len(plan3.Files) != 2 {
		t.Fatalf("expected 2 disk_only orphans including misplaced spec/INSIGHT-999.md, got summary=%+v files=%+v", plan3.Summary, plan3.Files)
	}
}
