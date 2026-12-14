package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/runner"
)

type slowAsyncAgent struct {
	started chan struct{}
	unblock chan struct{}
}

func (s *slowAsyncAgent) RunAgentInWorkdir(ctx context.Context, _, _ string) (string, error) {
	select {
	case <-s.started:
	default:
		close(s.started)
	}
	select {
	case <-s.unblock:
		return "completed async edit", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// @relation(SPEC-019)
func TestHandleStartRunner_Returns202AndCompletesAfterHTTPDisconnect(t *testing.T) {
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	store, err := db.Open(filepath.Join(t.TempDir(), "runner-api.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	// Create a local git repo so runLocalWorktree executes our slowAsyncAgent.
	repoDir := filepath.Join(t.TempDir(), "repo")
	if err = os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=tester",
			"GIT_AUTHOR_EMAIL=tester@example.com",
			"GIT_COMMITTER_NAME=tester",
			"GIT_COMMITTER_EMAIL=tester@example.com",
		)
		if out, gErr := cmd.CombinedOutput(); gErr != nil {
			t.Fatalf("git %v failed: %v\n%s", args, gErr, string(out))
		}
	}
	runGit("init")
	if err = os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# async\n"), 0o600); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")

	repo, err := store.UpsertGitHubRepo(baseCtx, "example-org", "async-repo", "main", repoDir)
	if err != nil {
		t.Fatalf("UpsertGitHubRepo: %v", err)
	}
	spec, err := store.CreateItem(baseCtx, db.Item{
		ItemType:  "spec",
		Title:     "Async Runner HTTP 202",
		BodyMD:    "### AC-1\n- **事前条件:** POST /api/runner/start\n- **対象:** Server\n- **事後条件:** 202 Accepted を即返し完走する",
		Status:    "approved",
		Component: "runner",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	agent := &slowAsyncAgent{started: make(chan struct{}), unblock: make(chan struct{})}
	implRunner := runner.NewHybridRunner(store, nil)
	implRunner.Agent = agent
	implRunner.AgentProvider = func() (ai.AgentExecutor, func()) { return agent, func() {} }
	implRunner.LocalAgentCmd = ""
	implRunner.LocalTestCmd = ""
	implRunner.JobTimeout = 30 * time.Second

	srv := &Server{
		Store:   store,
		Runner:  implRunner,
		BaseCtx: baseCtx,
		Admin:   NewAdminAuth("async-admin-secret", ""),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Simulate an HTTP request whose client disconnects immediately after receiving 202 Accepted.
	reqCtx, cancelReq := context.WithCancel(context.Background())
	body := `{"spec_key":"` + spec.Key + `","mode":"local","repo_id":` + jsonNumber(repo.ID) + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/runner/start", strings.NewReader(body)).WithContext(reqCtx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Demi-Admin-Token", "async-admin-secret")
	rec := httptest.NewRecorder()

	startAt := time.Now()
	mux.ServeHTTP(rec, req)
	elapsed := time.Since(startAt)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d body=%s", rec.Code, rec.Body.String())
	}
	if elapsed > 2*time.Second {
		t.Fatalf("POST /api/runner/start blocked for %v; expected immediate return", elapsed)
	}

	var accepted db.ImplJob
	if err = json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil {
		t.Fatalf("unmarshal 202 response: %v", err)
	}
	if accepted.ID == "" || accepted.Status != "queued" {
		t.Fatalf("expected queued job with ID, got %+v", accepted)
	}

	// Wait until the background agent starts, then cancel the HTTP request context (client disconnect).
	<-agent.started
	cancelReq()

	// Unblock agent and verify the background job finishes with status=succeeded.
	close(agent.unblock)
	implRunner.Wait()

	getReq := httptest.NewRequest(http.MethodGet, "/api/runner/jobs/"+accepted.ID, nil)
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /api/runner/jobs/%s status=%d body=%s", accepted.ID, getRec.Code, getRec.Body.String())
	}
	var finished db.ImplJob
	if err = json.Unmarshal(getRec.Body.Bytes(), &finished); err != nil {
		t.Fatalf("unmarshal job: %v", err)
	}
	if finished.Status != "succeeded" {
		t.Fatalf("expected background job to succeed after HTTP disconnect, got status=%s log=%s", finished.Status, finished.LogText)
	}
}

func jsonNumber(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
