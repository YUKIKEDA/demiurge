package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/verify"
)

// @relation(SPEC-016)
func TestHealthGitHubReasonAndRepoCount(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()

	srv := &Server{
		Store:       store,
		AI:          ai.NewDefaultClient(),
		GHToken:     "",
		Admin:       NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
		SpecsDir:    "specs",
		SpecsLoaded: true,
		RepoRoot:    ".",
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	fetchHealth := func() map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/health status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode health json: %v", err)
		}
		return out
	}

	// Case 1: no token, 0 repos
	h1 := fetchHealth()
	if h1["github_configured"] != false {
		t.Fatalf("expected github_configured=false, got %v", h1["github_configured"])
	}
	if h1["github_token_set"] != false {
		t.Fatalf("expected github_token_set=false, got %v", h1["github_token_set"])
	}
	if int(h1["github_repo_count"].(float64)) != 0 {
		t.Fatalf("expected github_repo_count=0, got %v", h1["github_repo_count"])
	}
	reason1, _ := h1["github_reason"].(string)
	if !strings.Contains(reason1, "GITHUB_TOKEN") {
		t.Fatalf("expected reason to mention GITHUB_TOKEN, got %q", reason1)
	}

	// Case 2: register repo via POST /api/github/repos, still no token
	body := bytes.NewBufferString(`{"owner":"YUKIKEDA","repo":"demiurge","default_branch":"main"}`)
	postReq := httptest.NewRequest(http.MethodPost, "/api/github/repos", body)
	postReq.RemoteAddr = "127.0.0.1:12345"
	postReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	postRec := httptest.NewRecorder()
	mux.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/github/repos status=%d body=%s", postRec.Code, postRec.Body.String())
	}

	h2 := fetchHealth()
	if h2["github_configured"] != false {
		t.Fatalf("expected github_configured=false without token, got %v", h2["github_configured"])
	}
	if int(h2["github_repo_count"].(float64)) != 1 {
		t.Fatalf("expected github_repo_count=1, got %v", h2["github_repo_count"])
	}
	reason2, _ := h2["github_reason"].(string)
	if !strings.Contains(reason2, "GITHUB_TOKEN") {
		t.Fatalf("expected reason to mention GITHUB_TOKEN, got %q", reason2)
	}

	// Case 3: token set + 1 repo => configured=true, empty reason
	srv.GHToken = "ghp_test_token_value"
	h3 := fetchHealth()
	if h3["github_configured"] != true {
		t.Fatalf("expected github_configured=true, got %v", h3["github_configured"])
	}
	if h3["github_token_set"] != true {
		t.Fatalf("expected github_token_set=true, got %v", h3["github_token_set"])
	}
	if reason3, _ := h3["github_reason"].(string); reason3 != "" {
		t.Fatalf("expected empty github_reason when configured, got %q", reason3)
	}

	// Case 4: token set + 0 repos => configured=false, reason mentions repository
	_, _ = store.DB.ExecContext(context.Background(), `DELETE FROM github_repos`)
	h4 := fetchHealth()
	if h4["github_configured"] != false {
		t.Fatalf("expected github_configured=false with 0 repos, got %v", h4["github_configured"])
	}
	reason4, _ := h4["github_reason"].(string)
	if !strings.Contains(reason4, "リポジトリ") {
		t.Fatalf("expected reason to mention repository, got %q", reason4)
	}
}

// @relation(SPEC-018)
func TestAIConfigSwitchAndChatAPI(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "ai_test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()

	_, err = store.CreateItem(context.Background(), db.Item{
		ItemType:  "spec",
		Title:     "テスト仕様",
		BodyMD:    "## 受け入れ条件 (EARS)\n### AC-1 (Ubiquitous)\n- **対象:** システム\n- **事後条件:** 応答する",
		Status:    "approved",
		Component: "ai",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	srv := &Server{
		Store:       store,
		AI:          &ai.MockClient{},
		Admin:       NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
		SpecsDir:    "specs",
		SpecsLoaded: true,
		RepoRoot:    ".",
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. GET /api/ai/config initially mock
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ai/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/ai/config status=%d", rec.Code)
	}
	var cfg ai.ProviderConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if cfg.Provider != "mock" || cfg.Configured {
		t.Fatalf("expected mock unconfigured, got %+v", cfg)
	}

	// 2. POST /api/ai/config switch to github-copilot-sdk
	body := bytes.NewBufferString(`{"provider":"copilot-sdk","model":"claude-sonnet-4"}`)
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/ai/config", body)
	req2.RemoteAddr = "127.0.0.1:12345"
	req2.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/config status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	var cfg2 ai.ProviderConfig
	if err := json.Unmarshal(rec2.Body.Bytes(), &cfg2); err != nil {
		t.Fatalf("decode config2: %v", err)
	}
	if cfg2.Provider != "copilot-sdk" || cfg2.ActiveName != "github-copilot-sdk:claude-sonnet-4" || !cfg2.Configured {
		t.Fatalf("unexpected copilot-sdk config: %+v", cfg2)
	}

	// 3. Switch back to mock and test POST /api/ai/test + POST /api/ai/chat
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewBufferString(`{"provider":"mock"}`))
	req3.RemoteAddr = "127.0.0.1:12345"
	req3.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("switch back to mock failed: %d", rec3.Code)
	}

	recTest := httptest.NewRecorder()
	mux.ServeHTTP(recTest, httptest.NewRequest(http.MethodPost, "/api/ai/test", nil))
	if recTest.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/test status=%d", recTest.Code)
	}
	var testOut map[string]any
	_ = json.Unmarshal(recTest.Body.Bytes(), &testOut)
	if testOut["ok"] != true {
		t.Fatalf("expected ai test ok=true, got %+v", testOut)
	}

	chatBody := bytes.NewBufferString(`{"message":"SPEC-001をレビューして","active_tab":"specs","selected_key":"SPEC-001"}`)
	recChat := httptest.NewRecorder()
	mux.ServeHTTP(recChat, httptest.NewRequest(http.MethodPost, "/api/ai/chat", chatBody))
	if recChat.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/chat status=%d body=%s", recChat.Code, recChat.Body.String())
	}
	var chatOut map[string]any
	_ = json.Unmarshal(recChat.Body.Bytes(), &chatOut)
	if reply, _ := chatOut["reply"].(string); !strings.Contains(reply, "SPEC-001") {
		t.Fatalf("expected chat reply to reference prompt, got %q", reply)
	}
	if ctxLabel, _ := chatOut["context_label"].(string); !strings.Contains(ctxLabel, "SPEC-001") {
		t.Fatalf("expected context_label with SPEC-001, got %q", ctxLabel)
	}
}

// @relation(SPEC-018)
func TestTwoTierAISessionAndFallbackIsolation(t *testing.T) {
	srv := &Server{
		AI: &ai.MockClient{},
		VerifyAI: func(_ context.Context, _ ai.Client) ([]ai.AvailableModel, error) {
			return []ai.AvailableModel{{ID: "claude-sonnet-4", Name: "Claude Sonnet 4"}}, nil
		},
	}
	handler := http.NewServeMux()
	srv.RegisterRoutes(handler)

	// 1. QC / Management user (no cookie) falls back to team/mock default
	reqQC := httptest.NewRequest(http.MethodGet, "/api/ai/session", nil)
	recQC := httptest.NewRecorder()
	handler.ServeHTTP(recQC, reqQC)
	if recQC.Code != http.StatusOK {
		t.Fatalf("GET /api/ai/session status=%d body=%s", recQC.Code, recQC.Body.String())
	}
	var qcStatus ai.SessionStatus
	if err := json.Unmarshal(recQC.Body.Bytes(), &qcStatus); err != nil {
		t.Fatalf("decode qc session: %v", err)
	}
	if qcStatus.Connected || qcStatus.EffectiveScope != "mock" {
		t.Fatalf("expected unauthenticated user to get mock fallback, got %+v", qcStatus)
	}

	// 2. Developer connects personal PAT -> receives HttpOnly session cookie
	connectBody := `{"mode":"pat","token":"github_pat_dev_secret_123","model":"claude-sonnet-4","login":"@dev1"}`
	reqConn := httptest.NewRequest(http.MethodPost, "/api/ai/session/connect", strings.NewReader(connectBody))
	recConn := httptest.NewRecorder()
	handler.ServeHTTP(recConn, reqConn)
	if recConn.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/session/connect status=%d body=%s", recConn.Code, recConn.Body.String())
	}
	var devCookie *http.Cookie
	for _, ck := range recConn.Result().Cookies() {
		if ck.Name == aiSessionCookieName {
			devCookie = ck
		}
	}
	if devCookie == nil || !devCookie.HttpOnly || devCookie.Value == "" {
		t.Fatalf("expected HttpOnly %s cookie, got %+v", aiSessionCookieName, devCookie)
	}

	// 3. Developer's session resolves to "personal" with isolated client
	reqDev := httptest.NewRequest(http.MethodGet, "/api/ai/session", nil)
	reqDev.AddCookie(devCookie)
	recDev := httptest.NewRecorder()
	handler.ServeHTTP(recDev, reqDev)
	var devStatus ai.SessionStatus
	if err := json.Unmarshal(recDev.Body.Bytes(), &devStatus); err != nil {
		t.Fatalf("decode dev session: %v", err)
	}
	if !devStatus.Connected || devStatus.EffectiveScope != "personal" || devStatus.Login != "@dev1" {
		t.Fatalf("expected personal session for dev, got %+v", devStatus)
	}

	// 4. QC user (without cookie) remains completely isolated and never sees dev's personal session
	reqQC2 := httptest.NewRequest(http.MethodGet, "/api/ai/session", nil)
	recQC2 := httptest.NewRecorder()
	handler.ServeHTTP(recQC2, reqQC2)
	var qcStatus2 ai.SessionStatus
	_ = json.Unmarshal(recQC2.Body.Bytes(), &qcStatus2)
	if qcStatus2.Connected || qcStatus2.EffectiveScope != "mock" {
		t.Fatalf("QC user leaked personal session: %+v", qcStatus2)
	}

	// 5. Developer disconnects -> cookie cleared and session reverts to fallback
	reqDisc := httptest.NewRequest(http.MethodPost, "/api/ai/session/disconnect", nil)
	reqDisc.AddCookie(devCookie)
	recDisc := httptest.NewRecorder()
	handler.ServeHTTP(recDisc, reqDisc)
	if recDisc.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/session/disconnect status=%d", recDisc.Code)
	}
	reqDevAfter := httptest.NewRequest(http.MethodGet, "/api/ai/session", nil)
	reqDevAfter.AddCookie(devCookie)
	recDevAfter := httptest.NewRecorder()
	handler.ServeHTTP(recDevAfter, reqDevAfter)
	var afterStatus ai.SessionStatus
	_ = json.Unmarshal(recDevAfter.Body.Bytes(), &afterStatus)
	if afterStatus.Connected || afterStatus.EffectiveScope != "mock" {
		t.Fatalf("expected session disconnected, got %+v", afterStatus)
	}
}

// @relation(SPEC-003)
// @relation(SPEC-004)
// @relation(SPEC-010)
func TestReverseOnboardingAPI(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	sampleRepo := t.TempDir()
	if err = os.WriteFile(filepath.Join(sampleRepo, "README.md"), []byte("# Demo\nSample service"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(sampleRepo, "service.go"), []byte("package demo\nfunc ComputeTotal(v int) int { return v }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(sampleRepo, "service_test.go"), []byte(`package demo
import "testing"
func TestComputeTotal(t *testing.T) {}
`), 0o600); err != nil {
		t.Fatal(err)
	}

	srv := &Server{
		Store:    st,
		RepoRoot: sampleRepo,
		AI:       ai.NewDefaultClient(),
		Admin:    NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Analyze (read-only)
	anRec := httptest.NewRecorder()
	anReq := httptest.NewRequest(http.MethodPost, "/api/onboard/analyze", bytes.NewBufferString(`{"use_ai":false}`))
	mux.ServeHTTP(anRec, anReq)
	if anRec.Code != http.StatusOK {
		t.Fatalf("analyze expected 200, got %d: %s", anRec.Code, anRec.Body.String())
	}
	var rep verify.OnboardReport
	if err = json.Unmarshal(anRec.Body.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if len(rep.Stories) == 0 || len(rep.Requirements) == 0 || len(rep.Specs) == 0 || !rep.Summary.AllEARSValid {
		t.Fatalf("unexpected onboard report summary: %+v", rep.Summary)
	}

	// 2. Save drafts requires admin auth
	unauthRec := httptest.NewRecorder()
	mux.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodPost, "/api/onboard/save-drafts", bytes.NewReader(anRec.Body.Bytes())))
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without admin token, got %d", unauthRec.Code)
	}

	// 3. Save drafts with admin token persists strictly draft items
	saveRec := httptest.NewRecorder()
	saveReq := httptest.NewRequest(http.MethodPost, "/api/onboard/save-drafts", bytes.NewReader(anRec.Body.Bytes()))
	saveReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(saveRec, saveReq)
	if saveRec.Code != http.StatusCreated {
		t.Fatalf("save-drafts expected 201, got %d: %s", saveRec.Code, saveRec.Body.String())
	}
	items, err := st.ListItems(context.Background(), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) < 3 {
		t.Fatalf("expected >=3 saved draft items, got %d", len(items))
	}
	for _, it := range items {
		if it.Status != "draft" {
			t.Fatalf("saved item %s must be draft, got %q", it.Key, it.Status)
		}
	}
}
