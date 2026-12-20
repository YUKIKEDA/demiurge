package verify

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"demiurge/internal/db"
)

// @relation(SPEC-006)
// @relation(SPEC-010)
func TestAssuranceEngine_ReportCacheInvalidationWorktreeAndDeepClone(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	runGitTestCmd(t, repo, "init")
	runGitTestCmd(t, repo, "config", "user.name", "Test User")
	runGitTestCmd(t, repo, "config", "user.email", "test@example.com")

	specsDir := filepath.Join(repo, "specs")
	if err := os.MkdirAll(filepath.Join(specsDir, "spec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "internal", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}

	earsBody := "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** リクエストを受信したとき\n- **対象:** サーバー\n- **事後条件:** 応答を返却する\n"
	specPath := filepath.Join(specsDir, "spec", "SPEC-001.md")
	implPath := filepath.Join(repo, "internal", "demo", "demo.go")
	testPath := filepath.Join(repo, "internal", "demo", "demo_test.go")

	if err := os.WriteFile(specPath, []byte("---\nkey: SPEC-001\nitem_type: spec\ntitle: 初回仕様\nstatus: approved\ncomponent: verify\n---\n"+earsBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(implPath, []byte("package demo\n\n// @relation(SPEC-001)\nfunc Handle() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(testPath, []byte("package demo\n\nimport \"testing\"\n\n// @relation(SPEC-001)\nfunc TestHandle(t *testing.T) { _ = Handle() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, repo, "add", ".")
	runGitTestCmd(t, repo, "commit", "-m", "initial commit")

	st, err := db.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	if _, bootErr := BootstrapFromDir(ctx, st, specsDir); bootErr != nil {
		t.Fatalf("BootstrapFromDir: %v", bootErr)
	}

	eng := NewAssuranceEngine(st, specsDir, repo)
	if scanErr := eng.ScanStatic(); scanErr != nil {
		t.Fatalf("ScanStatic: %v", scanErr)
	}

	// 1. Concurrent cold BuildReport calls must coalesce safely without data races.
	const workers = 10
	var wg sync.WaitGroup
	reports := make([]AssuranceReport, workers)
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			reports[idx], errs[idx] = eng.BuildReport(ctx)
		}(i)
	}
	wg.Wait()
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("concurrent BuildReport[%d]: %v", i, errs[i])
		}
		if reports[i].Summary.TotalSpecs != 1 {
			t.Fatalf("expected 1 spec, got %d", reports[i].Summary.TotalSpecs)
		}
	}

	// 2. Caller slice mutation must not corrupt cached AssuranceReport.
	if len(reports[0].UnlinkedSpecs) != 1 || len(reports[0].UnlinkedSpecs[0].Implementations) != 1 {
		t.Fatalf("unexpected unlinked specs: %+v", reports[0].UnlinkedSpecs)
	}
	reports[0].UnlinkedSpecs[0].Implementations[0].Symbol = "MUTATED_BY_CALLER"

	freshRep, err := eng.BuildReport(ctx)
	if err != nil {
		t.Fatalf("warm BuildReport: %v", err)
	}
	if freshRep.UnlinkedSpecs[0].Implementations[0].Symbol != "Handle" {
		t.Fatalf("cache was corrupted by caller slice mutation: got %q", freshRep.UnlinkedSpecs[0].Implementations[0].Symbol)
	}

	_, etag1, err := eng.BuildReportJSON(ctx)
	if err != nil || etag1 == "" {
		t.Fatalf("BuildReportJSON: etag=%q err=%v", etag1, err)
	}

	// 3. Two new commits on implPath must invalidate Git HEAD cache and surface drift warning.
	for step, body := range []string{
		"package demo\n\n// @relation(SPEC-001)\nfunc Handle() int { return 2 }\n",
		"package demo\n\n// @relation(SPEC-001)\nfunc Handle() int { return 3 }\n",
	} {
		if wErr := os.WriteFile(implPath, []byte(body), 0o644); wErr != nil {
			t.Fatal(wErr)
		}
		runGitTestCmd(t, repo, "add", ".")
		runGitTestCmd(t, repo, "commit", "-m", "impl update "+string(rune('1'+step)))
	}

	driftRep, err := eng.BuildReport(ctx)
	if err != nil {
		t.Fatalf("BuildReport after git commits: %v", err)
	}
	if driftRep.Summary.DriftWarningSpecs != 1 || driftRep.UnlinkedSpecs[0].Drift.ImplCommitsSinceSpec != 2 {
		t.Fatalf("expected drift warning after 2 impl commits, got %+v", driftRep.UnlinkedSpecs[0].Drift)
	}
	_, etag2, err := eng.BuildReportJSON(ctx)
	if err != nil || etag2 == etag1 {
		t.Fatalf("expected ETag to change after git commits: etag1=%q etag2=%q err=%v", etag1, etag2, err)
	}

	// 4. Linked git worktree (.git file pointing to gitdir) must resolve HEAD cleanly in pure Go.
	wtDir := filepath.Join(t.TempDir(), "linked-wt")
	runGitTestCmd(t, repo, "worktree", "add", "--detach", wtDir, "HEAD")
	headSHA, shallow, status := inspectGitHeadPureGo(wtDir)
	if status != pureGitOK || shallow || len(headSHA) != 40 {
		t.Fatalf("expected pureGitOK in linked worktree, got status=%v shallow=%v sha=%q", status, shallow, headSHA)
	}

	// 5. DB UpdateItem (manual revision > 1) must immediately invalidate report cache and clear drift.
	if _, uErr := st.UpdateItem(ctx, "SPEC-001", "更新後タイトル", earsBody, "approved", "verify", 2, "tester", "sync spec"); uErr != nil {
		t.Fatalf("UpdateItem: %v", uErr)
	}
	afterDBRep, err := eng.BuildReport(ctx)
	if err != nil {
		t.Fatalf("BuildReport after UpdateItem: %v", err)
	}
	if afterDBRep.UnlinkedSpecs[0].Spec.Title != "更新後タイトル" {
		t.Fatalf("expected updated spec title, got %q", afterDBRep.UnlinkedSpecs[0].Spec.Title)
	}
}

// @relation(SPEC-006)
// @relation(SPEC-010)
func TestBuildGitHistoryGraph_SameSecondMergedBranchesDateOrder(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	t.Setenv("GIT_AUTHOR_DATE", "2026-12-20T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-20T00:00:00Z")

	runGitTestCmd(t, repo, "init", "-b", "main")
	runGitTestCmd(t, repo, "config", "user.name", "Test User")
	runGitTestCmd(t, repo, "config", "user.email", "test@example.com")

	specsDir := filepath.Join(repo, "specs")
	if err := os.MkdirAll(filepath.Join(specsDir, "spec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "internal", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}

	earsBody := "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** 要求を受信したとき\n- **対象:** サーバー\n- **事後条件:** 応答を返す\n"
	spec1Path := filepath.Join(specsDir, "spec", "SPEC-001.md")
	spec2Path := filepath.Join(specsDir, "spec", "SPEC-002.md")
	impl1Path := filepath.Join(repo, "internal", "demo", "impl1.go")
	impl2Path := filepath.Join(repo, "internal", "demo", "impl2.go")

	writeOrFatal := func(p, content string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeOrFatal(spec1Path, "---\nkey: SPEC-001\nitem_type: spec\ntitle: 仕様1 v1\nstatus: approved\ncomponent: verify\n---\n"+earsBody)
	writeOrFatal(spec2Path, "---\nkey: SPEC-002\nitem_type: spec\ntitle: 仕様2 v1\nstatus: approved\ncomponent: verify\n---\n"+earsBody)
	writeOrFatal(impl1Path, "package demo\n\n// @relation(SPEC-001)\nfunc One() int { return 1 }\n")
	writeOrFatal(impl2Path, "package demo\n\n// @relation(SPEC-002)\nfunc Two() int { return 1 }\n")
	runGitTestCmd(t, repo, "add", ".")
	runGitTestCmd(t, repo, "commit", "-m", "C0: initial")

	// Feature branch updates SPEC-001 first, then impl1 once (1 commit since spec update -> should NOT trigger drift threshold 2).
	runGitTestCmd(t, repo, "checkout", "-b", "feat")
	writeOrFatal(spec1Path, "---\nkey: SPEC-001\nitem_type: spec\ntitle: 仕様1 v2\nstatus: approved\ncomponent: verify\n---\n"+earsBody)
	runGitTestCmd(t, repo, "add", spec1Path)
	runGitTestCmd(t, repo, "commit", "-m", "F1: update SPEC-001")

	writeOrFatal(impl1Path, "package demo\n\n// @relation(SPEC-001)\nfunc One() int { return 2 }\n")
	runGitTestCmd(t, repo, "add", impl1Path)
	runGitTestCmd(t, repo, "commit", "-m", "F2: update impl1 once")

	// Main branch updates impl2 and merges feat (--no-ff) within the exact same 1-second timestamp.
	runGitTestCmd(t, repo, "checkout", "main")
	writeOrFatal(impl2Path, "package demo\n\n// @relation(SPEC-002)\nfunc Two() int { return 2 }\n")
	runGitTestCmd(t, repo, "add", impl2Path)
	runGitTestCmd(t, repo, "commit", "-m", "M1: update impl2")
	runGitTestCmd(t, repo, "merge", "--no-ff", "-m", "M2: merge feat", "feat")

	st, err := db.Open(filepath.Join(t.TempDir(), "date_order.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	if _, bootErr := BootstrapFromDir(ctx, st, specsDir); bootErr != nil {
		t.Fatalf("BootstrapFromDir: %v", bootErr)
	}
	eng := NewAssuranceEngine(st, specsDir, repo)
	if scanErr := eng.ScanStatic(); scanErr != nil {
		t.Fatalf("ScanStatic: %v", scanErr)
	}

	rep, err := eng.BuildReport(ctx)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	var spec1 *SpecAssurance
	for i := range rep.UnlinkedSpecs {
		if rep.UnlinkedSpecs[i].Spec.Key == "SPEC-001" {
			spec1 = &rep.UnlinkedSpecs[i]
			break
		}
	}
	if spec1 == nil || spec1.Drift == nil {
		t.Fatalf("SPEC-001 drift missing: %+v", spec1)
	}
	single := DetectSpecDrift(ctx, repo, specsDir, spec1.Spec, spec1.Implementations, nil, nil, DriftOptions{})
	if spec1.Drift.ImplCommitsSinceSpec != 1 || single.ImplCommitsSinceSpec != 1 {
		t.Fatalf("expected exactly 1 impl commit since F1 spec update (topological --date-order), got batch=%d single=%d",
			spec1.Drift.ImplCommitsSinceSpec, single.ImplCommitsSinceSpec)
	}
}

// @relation(SPEC-010)
func TestAssuranceEngine_LeaderContextCancelDoesNotFailCoalescedFollower(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "coalesce_cancel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	earsBody := "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** リクエストを受信したとき\n- **対象:** サーバー\n- **事後条件:** 応答を返却する\n"
	if _, cErr := st.CreateItem(context.Background(), db.Item{
		Key: "SPEC-001", ItemType: "spec", Title: "合流キャンセル耐性", BodyMD: earsBody, Status: "approved", Component: "verify",
	}); cErr != nil {
		t.Fatal(cErr)
	}

	eng := NewAssuranceEngine(st, t.TempDir(), t.TempDir())
	entered := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	eng.testOnBuildUncached = func() {
		once.Do(func() {
			close(entered)
			<-proceed
		})
	}

	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	var (
		leaderErr   error
		followerRep AssuranceReport
		followerErr error
		wg          sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, leaderErr = eng.BuildReport(leaderCtx)
	}()

	<-entered

	// Launch follower and wait deterministically until it joins e.inflight before canceling leader.
	wg.Add(1)
	go func() {
		defer wg.Done()
		followerRep, followerErr = eng.BuildReport(context.Background())
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		eng.cacheMu.Lock()
		waiting := eng.inflight != nil && eng.inflight.waiters == 1
		eng.cacheMu.Unlock()
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for follower to join inflight BuildReport")
		}
		runtime.Gosched()
	}
	cancelLeader()
	close(proceed)
	wg.Wait()

	if !errors.Is(leaderErr, context.Canceled) {
		t.Fatalf("expected canceled leader to receive context.Canceled, got %v", leaderErr)
	}
	if followerErr != nil {
		t.Fatalf("expected coalesced follower with live context to succeed, got %v", followerErr)
	}
	if followerRep.Summary.TotalSpecs != 1 {
		t.Fatalf("expected 1 spec in follower report, got %d", followerRep.Summary.TotalSpecs)
	}
}
