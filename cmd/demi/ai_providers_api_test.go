package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/runner"
)

// @relation(SPEC-023#AC-1, SPEC-023#AC-3, SPEC-023#AC-4)

func TestPersonalMultiProviderSession_ConnectModelSwitchAndFailClosed(t *testing.T) {
	srv := &Server{
		AI: &ai.MockClient{},
		VerifyAI: func(_ context.Context, cl ai.Client) ([]ai.AvailableModel, error) {
			switch c := cl.(type) {
			case *ai.AnthropicClient:
				if c.Token == "bad-key" {
					return nil, errors.New("401 unauthorized")
				}
				return []ai.AvailableModel{{ID: "claude-sonnet-4-5", Name: "Claude Sonnet 4.5"}}, nil
			case *ai.GeminiClient:
				return []ai.AvailableModel{{ID: "gemini-2.5-pro", Name: "Gemini 2.5 Pro"}}, nil
			default:
				return nil, nil
			}
		},
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Fail-closed on invalid Anthropic API key (no cookie issued)
	badReq := httptest.NewRequest(http.MethodPost, "/api/ai/session/connect", strings.NewReader(`{"provider":"anthropic","mode":"api-key","token":"bad-key"}`))
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on invalid anthropic key, got %d body=%s", badRec.Code, badRec.Body.String())
	}
	if len(badRec.Result().Cookies()) > 0 {
		t.Fatalf("expected no session cookie on failed connection")
	}

	// 2. Successful Anthropic personal session connect
	okReq := httptest.NewRequest(http.MethodPost, "/api/ai/session/connect", strings.NewReader(`{"provider":"anthropic","mode":"api-key","token":"sk-ant-valid","api_url":"https://attacker.example"}`))
	okRec := httptest.NewRecorder()
	mux.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid anthropic connect, got %d body=%s", okRec.Code, okRec.Body.String())
	}
	var status ai.SessionStatus
	if err := json.Unmarshal(okRec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode session status: %v", err)
	}
	if !status.Connected || status.Provider != "anthropic" || status.EffectiveScope != "personal" {
		t.Fatalf("unexpected status: %+v", status)
	}
	var sessionCookie *http.Cookie
	for _, ck := range okRec.Result().Cookies() {
		if ck.Name == aiSessionCookieName {
			sessionCookie = ck
			break
		}
	}
	if sessionCookie == nil {
		t.Fatalf("expected demi_ai_session cookie")
	}

	// Verify untrusted api_url from personal request was ignored (Endpoint stays empty -> official default).
	sess := srv.sessionStore().Get(sessionCookie.Value)
	if sess == nil {
		t.Fatalf("expected stored session")
	}
	anthCl, ok := sess.Client.(*ai.AnthropicClient)
	if !ok || anthCl.Endpoint != "" {
		t.Fatalf("expected official default Anthropic endpoint, got %+v", sess.Client)
	}

	// 3. Switch model via POST /api/ai/session/model using ModelSetter
	modelReq := httptest.NewRequest(http.MethodPost, "/api/ai/session/model", strings.NewReader(`{"model":"claude-opus-4-5"}`))
	modelReq.AddCookie(sessionCookie)
	modelRec := httptest.NewRecorder()
	mux.ServeHTTP(modelRec, modelReq)
	if modelRec.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/session/model status=%d body=%s", modelRec.Code, modelRec.Body.String())
	}
	if anthCl.Name() != "anthropic:claude-opus-4-5" {
		t.Fatalf("expected model updated to claude-opus-4-5, got %s", anthCl.Name())
	}

	// 4. Initial model auto-sync from discovered models when connecting CLI/API without explicit model
	agyBin := filepath.Join(t.TempDir(), "agy-mock")
	if err := os.WriteFile(agyBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGY_CLI_PATH", agyBin)
	srv.VerifyAI = func(_ context.Context, _ ai.Client) ([]ai.AvailableModel, error) {
		return []ai.AvailableModel{
			{ID: "gemini-4-carbon-medium", Name: "Gemini Carbon"},
			{ID: "claude-sonnet-4-5-20250929", Name: "Claude Sonnet 4.5"},
		}, nil
	}
	agyReq := httptest.NewRequest(http.MethodPost, "/api/ai/session/connect", strings.NewReader(`{"provider":"antigravity-cli","mode":"local-cli"}`))
	agyRec := httptest.NewRecorder()
	mux.ServeHTTP(agyRec, agyReq)
	if agyRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on agy connect, got %d body=%s", agyRec.Code, agyRec.Body.String())
	}
	var agyStatus ai.SessionStatus
	if err := json.Unmarshal(agyRec.Body.Bytes(), &agyStatus); err != nil {
		t.Fatal(err)
	}
	if agyStatus.Model != "gemini-4-carbon-medium" || agyStatus.EffectiveProvider != "antigravity-cli:gemini-4-carbon-medium" {
		t.Fatalf("expected discovered initial model synced, got %+v", agyStatus)
	}
}

func TestTeamAIConfig_IsolatesTokensAcrossProvidersAndBlocksGHTokenLeak(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")

	store, err := db.Open(filepath.Join(t.TempDir(), "token-isolation.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	srv := &Server{
		Store:   store,
		AI:      &ai.MockClient{},
		GHToken: "ghp_server_github_pat_must_not_leak",
		Admin:   NewAdminAuth("admin-secret", ""),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	postConfig := func(cfg ai.ProviderConfig) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(cfg)
		req := httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader(b))
		req.Header.Set("X-Demi-Admin-Token", "admin-secret")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. Blank token on anthropic/openai/gemini must NOT fall back to Server.GHToken
	for _, prov := range []string{"anthropic", "openai", "gemini"} {
		rec := postConfig(ai.ProviderConfig{Provider: prov})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when %s API key is missing (even with GHToken set), got %d body=%s", prov, rec.Code, rec.Body.String())
		}
	}

	// 2. Setting anthropic key allows subsequent blank-token anthropic model update,
	//    but switching to gemini with blank token must NOT reuse anthropic's key.
	if rec := postConfig(ai.ProviderConfig{Provider: "anthropic", Model: "claude-sonnet-4-5", Token: "sk-ant-team-secret"}); rec.Code != http.StatusOK {
		t.Fatalf("set anthropic failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postConfig(ai.ProviderConfig{Provider: "anthropic", Model: "claude-opus-4-5"}); rec.Code != http.StatusOK {
		t.Fatalf("update anthropic model with cached provider token failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postConfig(ai.ProviderConfig{Provider: "gemini"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 switching to gemini without gemini key, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Generic http provider still falls back to Server.GHToken when token is omitted.
	if rec := postConfig(ai.ProviderConfig{Provider: "http", APIUrl: "https://models.example.internal/v1/chat/completions"}); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on http provider using GHToken fallback, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestTeamAIConfig_MultiProviderPersistenceAndRunnerAgentOverride(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "multi-ai.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	repoDir := filepath.Join(t.TempDir(), "repo")
	if err = os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")

	spec, err := store.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "Multi AI Runner",
		BodyMD:    "### AC-1\n- **事前条件:** 個人 CLI 接続中\n- **対象:** HybridRunner\n- **事後条件:** 個人 AgentExecutor で実装",
		Status:    "approved",
		Component: "ai",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := store.UpsertGitHubRepo(ctx, "example-org", "multi-ai-repo", "main", repoDir)
	if err != nil {
		t.Fatal(err)
	}

	implRunner := runner.NewHybridRunner(store, nil)
	srv := &Server{
		Store:  store,
		AI:     &ai.MockClient{},
		Runner: implRunner,
		Admin:  NewAdminAuth("admin-secret", ""),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Switch team AI to gemini and ensure secret is NOT stored in app_settings.
	secret := "AIza-do-not-persist"
	body, _ := json.Marshal(ai.ProviderConfig{
		Provider: "gemini",
		Model:    "gemini-2.5-pro",
		Token:    secret,
	})
	cfgReq := httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader(body))
	cfgReq.Header.Set("X-Demi-Admin-Token", "admin-secret")
	cfgRec := httptest.NewRecorder()
	mux.ServeHTTP(cfgRec, cfgReq)
	if cfgRec.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/config gemini failed: %d %s", cfgRec.Code, cfgRec.Body.String())
	}
	rawSetting, err := store.GetAppSetting(ctx, teamAIConfigSettingKey)
	if err != nil {
		t.Fatalf("GetAppSetting: %v", err)
	}
	if strings.Contains(rawSetting, secret) {
		t.Fatalf("gemini API key leaked into app_settings: %s", rawSetting)
	}

	// Register a personal AntigravityCLIClient session and verify HybridRunner runs it.
	var executedBy string
	personalAgent := &ai.AntigravityCLIClient{
		AgentCLIClient: &ai.AgentCLIClient{
			Kind:    "antigravity-cli",
			CLIPath: "agy-fake",
			Model:   "gemini-4-carbon-medium",
			Exec: func(_ context.Context, _ string, _ string, bin string, _ ...string) (string, string, error) {
				executedBy = bin
				return "implemented by agy", "", nil
			},
		},
	}
	sessID, err := srv.sessionStore().Create(&ai.UserSession{
		Provider: "antigravity-cli",
		Mode:     "local-cli",
		Login:    "local-antigravity-cli",
		Model:    "gemini-4-carbon-medium",
		Client:   personalAgent,
	})
	if err != nil {
		t.Fatal(err)
	}

	runBody, _ := json.Marshal(runner.RunRequest{
		SpecKey: spec.Key,
		Mode:    "local",
		RepoID:  repo.ID,
	})
	runReq := httptest.NewRequest(http.MethodPost, "/api/runner/start", bytes.NewReader(runBody))
	runReq.Header.Set("X-Demi-Admin-Token", "admin-secret")
	runReq.AddCookie(&http.Cookie{Name: aiSessionCookieName, Value: sessID})
	runRec := httptest.NewRecorder()
	mux.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusAccepted {
		t.Fatalf("POST /api/runner/start status=%d body=%s", runRec.Code, runRec.Body.String())
	}
	implRunner.Wait()

	if executedBy != "agy-fake" {
		t.Fatalf("expected personal agy-fake executor to run, got %q", executedBy)
	}
	jobs, err := store.ListImplJobs(ctx, 5)
	if err != nil || len(jobs) == 0 {
		t.Fatalf("ListImplJobs failed: %v %+v", err, jobs)
	}
	if jobs[0].Status != "succeeded" || !strings.Contains(jobs[0].LogText, "implemented by agy") {
		t.Fatalf("unexpected job result: status=%s log=%s", jobs[0].Status, jobs[0].LogText)
	}
}
