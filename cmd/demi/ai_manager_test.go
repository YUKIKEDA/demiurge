package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/config"
	"demiurge/internal/db"
	"demiurge/internal/runner"
	"demiurge/internal/verify"
)

type blockingClosableAI struct {
	name      string
	started   chan struct{}
	unblock   chan struct{}
	closed    atomic.Int32
	closedHit atomic.Bool
}

func (b *blockingClosableAI) Name() string { return b.name }

func (b *blockingClosableAI) Complete(_ context.Context, _, _ string) (string, error) {
	select {
	case <-b.started:
	default:
		close(b.started)
	}
	<-b.unblock
	if b.closed.Load() > 0 {
		b.closedHit.Store(true)
	}
	return `{"suggested_type":"spec","component":"ai","summary":"ok","conflicts":[],"questions":[]}`, nil
}

func (b *blockingClosableAI) Close() error {
	b.closed.Add(1)
	return nil
}

// @relation(SPEC-018)
func TestAIConfigSwap_ConcurrentConsumersAndDeferredClose(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "race.db")
	store, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	// Seed a spec + PR so verify.Pipeline runs semantic verification.
	spec, err := store.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "Concurrent AI Client Swap",
		BodyMD:    "### AC-1\n- **事前条件:** AI切替時\n- **対象:** Server\n- **事後条件:** 競合なし",
		Status:    "approved",
		Component: "ai",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	repo, err := store.UpsertGitHubRepo(ctx, "example-org", "race-repo", "main", "")
	if err != nil {
		t.Fatalf("UpsertGitHubRepo: %v", err)
	}
	_, err = store.DB.ExecContext(ctx, `
		INSERT INTO github_pull_requests (repo_id, pr_number, title, body, html_url, state, head_sha, ci_status, updated_at_gh)
		VALUES (?, 42, 'feat: test', ?, 'https://github.com/example-org/race-repo/pull/42', 'open', 'abcdef123456', 'success', ?)`,
		repo.ID, "Implements: "+spec.Key, time.Now().UTC(),
	)
	if err != nil {
		t.Fatalf("insert PR: %v", err)
	}

	blocking := &blockingClosableAI{
		name:    "blocking-ai",
		started: make(chan struct{}),
		unblock: make(chan struct{}),
	}
	aiMgr := ai.NewClientManager(blocking)
	defer func() { _ = aiMgr.Close() }()

	grill := ai.NewGrillEngine(store, blocking)
	grill.ClientProvider = aiMgr.Acquire

	verifier := verify.NewPipeline(store, nil, blocking)
	verifier.AIProvider = aiMgr.Acquire

	implRunner := runner.NewHybridRunner(store, nil)
	implRunner.AgentProvider = aiMgr.AcquireAgent

	adminAuth := NewAdminAuth("race-admin-secret", "")
	srv := &Server{
		Store:     store,
		AI:        blocking,
		aiMgr:     aiMgr,
		aiMgrSeed: blocking,
		Grill:     grill,
		Verifier:  verifier,
		Runner:    implRunner,
		Admin:     adminAuth,
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Start an in-flight Grill request using blocking AI client.
	triageDone := make(chan error, 1)
	go func() {
		_, tErr := srv.Grill.StartTriage(ctx, "動的AI切替のテスト要求", "tester")
		triageDone <- tErr
	}()
	<-blocking.started

	// Swap team AI via POST /api/ai/config while triage is in flight.
	postConfig := func(payload ai.ProviderConfig) {
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Demi-Admin-Token", "race-admin-secret")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("POST /api/ai/config status=%d body=%s", rec.Code, rec.Body.String())
		}
	}

	postConfig(ai.ProviderConfig{Provider: "mock"})
	if blocking.closed.Load() != 0 {
		t.Fatalf("in-flight AI client was closed before request finished")
	}

	// Unblock the in-flight request; it should complete cleanly and then trigger deferred Close().
	close(blocking.unblock)
	if err := <-triageDone; err != nil {
		t.Fatalf("in-flight StartTriage failed: %v", err)
	}
	if blocking.closedHit.Load() {
		t.Fatalf("in-flight Complete observed a closed client")
	}
	if blocking.closed.Load() != 1 {
		t.Fatalf("expected retired client Close() count=1 after release, got %d", blocking.closed.Load())
	}

	// Run concurrent config swaps alongside Grill, Verifier, Runner, and HTTP AI endpoints under -race.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			if i%2 == 0 {
				postConfig(ai.ProviderConfig{Provider: "copilot-sdk", Model: "gpt-5"})
			} else {
				postConfig(ai.ProviderConfig{Provider: "mock"})
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_, _ = srv.Verifier.VerifyPR(ctx, repo.ID, 42)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_, _ = srv.Grill.StartTriage(ctx, "同時実行テスト", "tester")
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			ag, rel := srv.Runner.AgentProvider()
			_ = ag
			rel()

			req := httptest.NewRequest(http.MethodGet, "/api/ai/config", nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			chatReq := httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(`{"message":"ping"}`))
			chatRec := httptest.NewRecorder()
			mux.ServeHTTP(chatRec, chatReq)
		}
	}()

	wg.Wait()
}

// @relation(SPEC-018)
func TestAIConfigSwap_SyncsHybridRunnerAgent(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "runner-sync.db")
	store, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	// Create a real local git repository so HybridRunner.runLocalWorktree exercises AgentProvider.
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
	if err = os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# demo\n"), 0o600); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")

	spec, err := store.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "Runner Sync Spec",
		BodyMD:    "### AC-1\n- **事前条件:** 切替後\n- **対象:** Runner\n- **事後条件:** 新Agentを利用",
		Status:    "approved",
		Component: "runner",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	repo, err := store.UpsertGitHubRepo(ctx, "example-org", "runner-sync", "main", repoDir)
	if err != nil {
		t.Fatalf("UpsertGitHubRepo: %v", err)
	}

	mockAI := &ai.MockClient{}
	implRunner := runner.NewHybridRunner(store, nil)
	adminAuth := NewAdminAuth("runner-admin-secret", "")
	srv := &Server{
		Store:  store,
		AI:     mockAI,
		Runner: implRunner,
		Admin:  adminAuth,
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Initially mock -> AgentProvider returns nil.
	if ag, rel := srv.Runner.AgentProvider(); ag != nil {
		rel()
		t.Fatalf("expected nil AgentExecutor when team AI is mock, got %v", ag)
	}

	// Switch to copilot-sdk via POST /api/ai/config -> HybridRunner must immediately see the new CopilotSDKClient.
	body, _ := json.Marshal(ai.ProviderConfig{
		Provider: "copilot-sdk",
		Model:    "claude-sonnet-4",
		CLIPath:  "/nonexistent/copilot-cli-for-test",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Demi-Admin-Token", "runner-admin-secret")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/config status=%d body=%s", rec.Code, rec.Body.String())
	}

	ag, rel := srv.Runner.AgentProvider()
	if ag == nil {
		t.Fatalf("expected non-nil AgentExecutor after switching to copilot-sdk")
	}
	sdkCl, ok := ag.(*ai.CopilotSDKClient)
	if !ok {
		rel()
		t.Fatalf("expected *ai.CopilotSDKClient, got %T", ag)
	}
	if sdkCl.Model != "claude-sonnet-4" || sdkCl.CLIPath != "/nonexistent/copilot-cli-for-test" {
		rel()
		t.Fatalf("unexpected CopilotSDKClient config: %+v", sdkCl)
	}
	rel()

	// Switch back to mock -> HybridRunner must stop using the old CopilotSDKClient and skip agent execution cleanly.
	mockBody, _ := json.Marshal(ai.ProviderConfig{Provider: "mock"})
	req2 := httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader(mockBody))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Demi-Admin-Token", "runner-admin-secret")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/config (mock) status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	if ag2, rel2 := srv.Runner.AgentProvider(); ag2 != nil {
		rel2()
		t.Fatalf("expected nil AgentExecutor after switching back to mock, got %v", ag2)
	}

	job, err := srv.Runner.Start(ctx, runner.RunRequest{
		SpecKey:   spec.Key,
		Mode:      "local",
		RepoID:    repo.ID,
		StartedBy: "tester",
	})
	if err != nil {
		t.Fatalf("HybridRunner.Start after switching back to mock failed: %v", err)
	}
	if job.Status != "succeeded" || !strings.Contains(job.LogText, "エージェント自動編集はスキップされました") {
		t.Fatalf("expected skipped agent log after switching to mock, got status=%s log=%s", job.Status, job.LogText)
	}
}

// @relation(SPEC-018)
func TestAIConfigPersistence_RestoredAcrossRestartWithoutSecrets(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "persist.db")

	// Session 1: Update team AI config via POST /api/ai/config with a secret token.
	store1, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open (1): %v", err)
	}
	adminAuth := NewAdminAuth("persist-admin-secret", "")
	srv1 := &Server{
		Store: store1,
		AI:    &ai.MockClient{},
		Admin: adminAuth,
	}
	mux1 := http.NewServeMux()
	srv1.RegisterRoutes(mux1)

	secretToken := "ghp_DO_NOT_PERSIST_IN_SQLITE_12345"
	body, _ := json.Marshal(ai.ProviderConfig{
		Provider: "http",
		Model:    "gpt-4o",
		APIUrl:   "https://models.example.internal/v1/chat/completions",
		Token:    secretToken,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Demi-Admin-Token", "persist-admin-secret")
	rec := httptest.NewRecorder()
	mux1.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/config status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Verify raw app_settings row does NOT contain the secret token.
	raw, err := store1.GetAppSetting(ctx, teamAIConfigSettingKey)
	if err != nil {
		t.Fatalf("GetAppSetting failed: %v", err)
	}
	if strings.Contains(raw, secretToken) {
		t.Fatalf("secret token was persisted in app_settings: %s", raw)
	}
	if err = store1.Close(); err != nil {
		t.Fatalf("store1.Close: %v", err)
	}

	// Session 2: Simulate process restart by reopening SQLite and calling initTeamAIClient.
	store2, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open (2): %v", err)
	}
	defer func() { _ = store2.Close() }()

	cfg := config.Config{}
	cfg.AI.Provider = "mock"
	cfg.GitHub.Token = "env-restored-token"

	restored := initTeamAIClient(ctx, store2, cfg)
	httpCl, ok := restored.(*ai.CopilotHTTPClient)
	if !ok {
		t.Fatalf("expected restored *ai.CopilotHTTPClient, got %T (%v)", restored, restored)
	}
	if httpCl.Model != "gpt-4o" || httpCl.Endpoint != "https://models.example.internal/v1/chat/completions" {
		t.Fatalf("unexpected restored client config: %+v", httpCl)
	}
	if httpCl.Token != "env-restored-token" {
		t.Fatalf("expected token restored from runtime config/env, got %q", httpCl.Token)
	}
}
