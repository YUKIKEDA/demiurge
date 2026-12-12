package github

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"demiurge/internal/db"
)

type stubAPI struct {
	prs         []PRInfo
	etag        string
	notModified bool
	ciStatus    string
}

func (s *stubAPI) ListPullRequests(_ context.Context, _, _, _ string) ([]PRInfo, string, bool, error) {
	return s.prs, s.etag, s.notModified, nil
}
func (s *stubAPI) GetPRFiles(context.Context, string, string, int) ([]PRFile, error) { return nil, nil }
func (s *stubAPI) GetCommitCIStatus(context.Context, string, string, string) (CIStatusResult, error) {
	return CIStatusResult{Status: s.ciStatus}, nil
}
func (s *stubAPI) CreateIssue(context.Context, string, string, string, string, []string, []string) (IssueResult, error) {
	return IssueResult{}, nil
}
func (s *stubAPI) CreatePullRequest(context.Context, string, string, string, string, string, string) (PRInfo, error) {
	return PRInfo{}, nil
}

// @relation(SPEC-005)
func TestPollerPendingCITransitionTriggersVerify(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "poller.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, _ = st.UpsertGitHubRepo(ctx, "org", "repo", "main", "")
	api := &stubAPI{
		prs: []PRInfo{{
			Number: 7, Title: "PR7", Body: "Implements: SPEC-001", HTMLURL: "https://example.com/7",
			State: "open", HeadSHA: "abc1234", UpdatedAt: time.Now().UTC(),
		}},
		etag:     `"e1"`,
		ciStatus: "pending",
	}

	var calls atomic.Int32
	p := &Poller{
		Store: st,
		API:   api,
		OnPRUpdated: func(_ context.Context, _ int64, _ int, _ string) {
			calls.Add(1)
		},
	}

	// 1回目: 新規SHA検出で1回発火（CIはまだpending）
	p.PollAll(ctx)
	time.Sleep(100 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("expected 1 verify trigger on new SHA, got %d", calls.Load())
	}

	// 2回目: PR一覧は304 Not Modifiedだが、CIがpending->successに変化したので再検証が発火すること
	api.notModified = true
	api.ciStatus = "success"
	p.PollAll(ctx)
	time.Sleep(100 * time.Millisecond)
	if calls.Load() != 2 {
		t.Fatalf("expected 2nd verify trigger when CI transitions pending->success, got %d", calls.Load())
	}
}
