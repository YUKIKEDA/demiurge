package verify

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/github"
)

type fakeGH struct {
	files []github.PRFile
	ci    github.CIStatusResult
}

func (f *fakeGH) ListPullRequests(context.Context, string, string, string) ([]github.PRInfo, string, bool, error) {
	return nil, "", false, nil
}
func (f *fakeGH) GetPRFiles(context.Context, string, string, int) ([]github.PRFile, error) {
	return f.files, nil
}
func (f *fakeGH) GetCommitCIStatus(context.Context, string, string, string) (github.CIStatusResult, error) {
	return f.ci, nil
}
func (f *fakeGH) CreateIssue(context.Context, string, string, string, string, []string, []string) (github.IssueResult, error) {
	return github.IssueResult{}, nil
}
func (f *fakeGH) CreatePullRequest(context.Context, string, string, string, string, string, string) (github.PRInfo, error) {
	return github.PRInfo{}, nil
}

// @relation(SPEC-006)
func TestThreeStagePipeline(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "verify.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	spec, _ := st.CreateItem(ctx, db.Item{
		ItemType: "spec", Title: "設定リトライ", BodyMD: "AC-2: 失敗時は終了コード1で終了すること", Status: "approved", CreatedBy: "tester",
	})
	repo, _ := st.UpsertGitHubRepo(ctx, "org", "app", "main", "")
	_, _ = st.DB.ExecContext(ctx, `
		INSERT INTO github_pull_requests (repo_id, pr_number, title, body, html_url, state, head_sha, ci_status, updated_at_gh)
		VALUES (?, 10, 'feat: config', ?, 'https://example.com/pr/10', 'open', 'sha111', 'unknown', ?)`,
		repo.ID, "Implements: "+spec.Key, time.Now().UTC())

	// Case 1: CI failure -> fast-fail inconsistent without AI call
	pFail := NewPipeline(st, &fakeGH{
		files: []github.PRFile{
			{Filename: "internal/config/loader.go", Patch: "+ // @relation(SPEC-001)\n"},
			{Filename: "internal/config/loader_test.go", Patch: "+ // @relation(SPEC-001)\n"},
		},
		ci: github.CIStatusResult{Status: "failure", Summary: "unit test failed"},
	}, &ai.MockClient{})

	checks, err := pFail.VerifyPR(ctx, repo.ID, 10)
	if err != nil || len(checks) != 1 {
		t.Fatalf("expected 1 check, got %d (err=%v)", len(checks), err)
	}
	if checks[0].Verdict != "inconsistent" {
		t.Fatalf("expected inconsistent on CI failure, got %s", checks[0].Verdict)
	}

	// Case 2: CI success + semantic mismatch (os.Exit(2)) -> inconsistent
	pSem := NewPipeline(st, &fakeGH{
		files: []github.PRFile{
			{Filename: "internal/config/loader.go", Patch: "+ // @relation(SPEC-001)\n+ os.Exit(2)\n+ // DEBUG_BYPASS\n"},
			{Filename: "internal/config/loader_test.go", Patch: "+ // @relation(SPEC-001)\n"},
		},
		ci: github.CIStatusResult{Status: "success", Summary: "all green"},
	}, &ai.MockClient{})

	checks2, err := pSem.VerifyPR(ctx, repo.ID, 10)
	if err != nil || len(checks2) != 1 || checks2[0].Verdict != "inconsistent" {
		t.Fatalf("expected semantic inconsistent, got %+v (err=%v)", checks2, err)
	}

	// Case 3: Clean PR -> consistent
	pOK := NewPipeline(st, &fakeGH{
		files: []github.PRFile{
			{Filename: "internal/config/loader.go", Patch: "+ // @relation(SPEC-001)\n+ os.Exit(1)\n"},
			{Filename: "internal/config/loader_test.go", Patch: "+ // @relation(SPEC-001)\n"},
		},
		ci: github.CIStatusResult{Status: "success", Summary: "all green"},
	}, &ai.MockClient{})

	checks3, err := pOK.VerifyPR(ctx, repo.ID, 10)
	if err != nil || len(checks3) != 1 || checks3[0].Verdict != "consistent" {
		t.Fatalf("expected consistent, got %+v (err=%v)", checks3, err)
	}
}
