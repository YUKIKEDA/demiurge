package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/config"
	"demiurge/internal/db"
	"demiurge/internal/logging"
)

// @relation(SPEC-019)
func TestStructuredLoggingAndSecretRedaction(t *testing.T) {
	var buf bytes.Buffer
	logger := logging.New(&buf, "info", "json")
	logger.Debug("should_not_appear", "k", "v")
	logger.Info("auth_check",
		"token", "github_pat_secret12345",
		"api_key", "sk-live-secret999",
		"free_text", "ghp_rawtokenvalue",
		"safe", "demiurge",
	)
	out := buf.String()
	if strings.Contains(out, "should_not_appear") {
		t.Fatalf("debug log should be filtered at info level: %s", out)
	}
	for _, secret := range []string{"github_pat_secret12345", "sk-live-secret999", "ghp_rawtokenvalue"} {
		if strings.Contains(out, secret) {
			t.Fatalf("secret leaked into structured log: %s", out)
		}
	}
	if !strings.Contains(out, "[REDACTED]") || !strings.Contains(out, `"safe":"demiurge"`) {
		t.Fatalf("expected redacted structured JSON output, got: %s", out)
	}
}

// @relation(SPEC-019)
func TestHTTPMiddlewareRequestIDHeadersAndPanicRecovery(t *testing.T) {
	var logBuf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(logging.New(&logBuf, "info", "json"))
	defer slog.SetDefault(prev)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/ok", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"ok": "1"})
	})
	mux.HandleFunc("GET /api/boom", func(_ http.ResponseWriter, _ *http.Request) {
		panic("simulated handler crash")
	})

	h := WrapHTTP(mux)

	// 1. Normal request: headers + request ID propagation
	req := httptest.NewRequest(http.MethodGet, "/api/ok", nil)
	req.Header.Set("X-Request-ID", "trace-abc-123")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	if got := w.Header().Get("X-Request-ID"); got != "trace-abc-123" {
		t.Fatalf("X-Request-ID=%q", got)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %v", w.Header())
	}

	// 2. Panic recovery: structured 500 JSON with request_id
	req2 := httptest.NewRequest(http.MethodGet, "/api/boom", nil)
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req2)
	if w2.Code != http.StatusInternalServerError {
		t.Fatalf("panic status=%d body=%s", w2.Code, w2.Body.String())
	}
	var errResp map[string]string
	if err := json.Unmarshal(w2.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("unmarshal 500 json: %v", err)
	}
	if errResp["request_id"] == "" || errResp["error"] == "" {
		t.Fatalf("expected request_id and error in 500 response: %+v", errResp)
	}
}

// @relation(SPEC-019)
func TestAdminRBACRuntimeRepoLifecycleAndAuditLog(t *testing.T) {
	var logBuf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(logging.New(&logBuf, "info", "json"))
	defer slog.SetDefault(prev)

	store, err := db.Open(filepath.Join(t.TempDir(), "rbac.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	srv := &Server{
		Store: store,
		AI:    &ai.MockClient{},
		Admin: NewAdminAuth("super-secret-admin-token", "0.0.0.0:8080"),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	handler := WrapHTTP(mux)

	// 1. Unauthenticated repo add -> 403 Forbidden + denied audit log
	addBody := []byte(`{"owner":"YUKIKEDA","repo":"demiurge","default_branch":"main"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/github/repos", bytes.NewReader(addBody))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthenticated repo add, got %d: %s", w.Code, w.Body.String())
	}

	// 2. Wrong admin token -> 401
	badLogin := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewReader([]byte(`{"token":"wrong"}`)))
	wBad := httptest.NewRecorder()
	handler.ServeHTTP(wBad, badLogin)
	if wBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong admin token, got %d", wBad.Code)
	}

	// 3. Valid admin login -> HttpOnly session cookie
	okLogin := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewReader([]byte(`{"token":"super-secret-admin-token"}`)))
	wLogin := httptest.NewRecorder()
	handler.ServeHTTP(wLogin, okLogin)
	if wLogin.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin login, got %d: %s", wLogin.Code, wLogin.Body.String())
	}
	var adminCookie *http.Cookie
	for _, c := range wLogin.Result().Cookies() {
		if c.Name == adminSessionCookieName {
			adminCookie = c
		}
	}
	if adminCookie == nil || !adminCookie.HttpOnly {
		t.Fatalf("expected HttpOnly admin session cookie, got %+v", adminCookie)
	}

	// 4. Authenticated runtime repo add -> 201
	reqAdd := httptest.NewRequest(http.MethodPost, "/api/github/repos", bytes.NewReader(addBody))
	reqAdd.AddCookie(adminCookie)
	wAdd := httptest.NewRecorder()
	handler.ServeHTTP(wAdd, reqAdd)
	if wAdd.Code != http.StatusCreated {
		t.Fatalf("expected 201 on admin repo add, got %d: %s", wAdd.Code, wAdd.Body.String())
	}
	var created db.GitHubRepo
	if err := json.Unmarshal(wAdd.Body.Bytes(), &created); err != nil || created.ID == 0 {
		t.Fatalf("unexpected repo response: %s", wAdd.Body.String())
	}

	// 5. Authenticated runtime repo delete -> 200
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/github/repos/"+strconv.FormatInt(created.ID, 10), nil)
	reqDel.AddCookie(adminCookie)
	wDel := httptest.NewRecorder()
	handler.ServeHTTP(wDel, reqDel)
	if wDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin repo delete, got %d: %s", wDel.Code, wDel.Body.String())
	}

	// 6. Logout revokes session -> subsequent add returns 403
	reqOut := httptest.NewRequest(http.MethodPost, "/api/admin/logout", nil)
	reqOut.AddCookie(adminCookie)
	wOut := httptest.NewRecorder()
	handler.ServeHTTP(wOut, reqOut)
	if wOut.Code != http.StatusOK {
		t.Fatalf("logout status=%d", wOut.Code)
	}
	reqAfter := httptest.NewRequest(http.MethodPost, "/api/github/repos", bytes.NewReader(addBody))
	reqAfter.AddCookie(adminCookie)
	wAfter := httptest.NewRecorder()
	handler.ServeHTTP(wAfter, reqAfter)
	if wAfter.Code != http.StatusForbidden {
		t.Fatalf("expected 403 after admin logout, got %d", wAfter.Code)
	}

	logs := logBuf.String()
	for _, want := range []string{`"event_type":"audit"`, `"action":"github.repo.add"`, `"action":"github.repo.delete"`, `"result":"denied"`, `"result":"success"`} {
		if !strings.Contains(logs, want) {
			t.Fatalf("missing expected audit field %s in logs:\n%s", want, logs)
		}
	}
}

// @relation(SPEC-019)
func TestDynamicAIModelsEndpoint(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "models.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	// 1. Mock/unconnected returns connected=false and empty models
	srv := &Server{Store: store, AI: &ai.MockClient{}}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/ai/models", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("models status=%d", w.Code)
	}
	var mockRes struct {
		Connected bool                `json:"connected"`
		Models    []ai.AvailableModel `json:"models"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &mockRes); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if mockRes.Connected || len(mockRes.Models) != 0 {
		t.Fatalf("mock provider must not return hardcoded models: %+v", mockRes)
	}

	// 2. Connected OpenAI-compatible HTTP provider dynamically fetches /v1/models
	fakeAPI := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_, _ = rw.Write([]byte(`{"data":[{"id":"org-gpt-4o"},{"id":"org-claude-sonnet"}]}`))
	}))
	defer fakeAPI.Close()

	srv.AI = &ai.CopilotHTTPClient{
		Endpoint: fakeAPI.URL + "/v1/chat/completions",
		Model:    "org-gpt-4o",
		HTTP:     fakeAPI.Client(),
	}
	req2 := httptest.NewRequest(http.MethodGet, "/api/ai/models", nil)
	w2 := httptest.NewRecorder()
	mux.ServeHTTP(w2, req2)
	var liveRes struct {
		Connected bool                `json:"connected"`
		Models    []ai.AvailableModel `json:"models"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &liveRes); err != nil {
		t.Fatalf("unmarshal live: %v", err)
	}
	if !liveRes.Connected || len(liveRes.Models) != 2 || liveRes.Models[0].ID != "org-claude-sonnet" {
		t.Fatalf("expected 2 dynamically fetched models, got %+v", liveRes)
	}
}

// @relation(SPEC-019)
func TestPersonalAISessionConnectFailsClosed(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "failclosed.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	srv := &Server{
		Store: store,
		AI:    &ai.MockClient{},
		VerifyAI: func(_ context.Context, _ ai.Client) ([]ai.AvailableModel, error) {
			return nil, errors.New("copilot auth failed: unauthorized token")
		},
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodPost, "/api/ai/session/connect", strings.NewReader(`{"mode":"pat","token":"github_pat_invalid"}`))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on failed AI connect verification, got %d: %s", w.Code, w.Body.String())
	}
	for _, ck := range w.Result().Cookies() {
		if ck.Name == aiSessionCookieName && ck.Value != "" {
			t.Fatalf("must NOT issue session cookie on failed verification: %+v", ck)
		}
	}

	reqSt := httptest.NewRequest(http.MethodGet, "/api/ai/session", nil)
	wSt := httptest.NewRecorder()
	mux.ServeHTTP(wSt, reqSt)
	var st ai.SessionStatus
	if err := json.Unmarshal(wSt.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal session: %v", err)
	}
	if st.Connected || st.EffectiveScope == "personal" {
		t.Fatalf("failed connect must stay disconnected, got %+v", st)
	}
}

// @relation(SPEC-019)
func TestTrustedHeaderSSOAndDefaultGeneralUserView(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "sso.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	// 1. Default localhost without DEMI_ADMIN_TOKEN or proxy SSO must default to general-user view (CanManage=false)
	srvDefault := &Server{
		Store: store,
		AI:    &ai.MockClient{},
		Admin: NewAdminAuth("", "127.0.0.1:8080"),
	}
	muxDef := http.NewServeMux()
	srvDefault.RegisterRoutes(muxDef)
	reqDef := httptest.NewRequest(http.MethodGet, "/api/admin/status", nil)
	reqDef.RemoteAddr = "127.0.0.1:54321"
	wDef := httptest.NewRecorder()
	muxDef.ServeHTTP(wDef, reqDef)
	var stDef AdminStatus
	if err := json.Unmarshal(wDef.Body.Bytes(), &stDef); err != nil {
		t.Fatalf("unmarshal default status: %v", err)
	}
	if stDef.CanManage || stDef.Role != "user" {
		t.Fatalf("localhost must default to general user view (CanManage=false), got %+v", stDef)
	}

	// 2. Trusted Header SSO (Enterprise reverse proxy)
	cfg := config.Default()
	cfg.Auth.ProxyEnabled = true
	cfg.Auth.UserHeader = "X-Forwarded-User"
	cfg.Auth.GroupsHeader = "X-Forwarded-Groups"
	cfg.Auth.AdminUsers = []string{"alice@corp.local"}
	cfg.Auth.AdminGroups = []string{"demi-admins"}
	cfg.Auth.TrustedProxyCIDRs = []string{"127.0.0.1/32"}

	srvSSO := &Server{
		Store: store,
		AI:    &ai.MockClient{},
		Admin: NewAdminAuthFromConfig(cfg),
	}
	muxSSO := http.NewServeMux()
	srvSSO.RegisterRoutes(muxSSO)

	// 2a. Spoofed header from untrusted remote IP is ignored
	reqSpoof := httptest.NewRequest(http.MethodGet, "/api/admin/status", nil)
	reqSpoof.RemoteAddr = "198.51.100.20:44321"
	reqSpoof.Header.Set("X-Forwarded-User", "alice@corp.local")
	wSpoof := httptest.NewRecorder()
	muxSSO.ServeHTTP(wSpoof, reqSpoof)
	var stSpoof AdminStatus
	_ = json.Unmarshal(wSpoof.Body.Bytes(), &stSpoof)
	if stSpoof.CanManage || stSpoof.Authenticated {
		t.Fatalf("untrusted remote IP header must be ignored, got %+v", stSpoof)
	}

	// 2b. Regular QC user from trusted proxy -> authenticated user, CanManage=false
	reqQC := httptest.NewRequest(http.MethodGet, "/api/admin/status", nil)
	reqQC.RemoteAddr = "127.0.0.1:44321"
	reqQC.Header.Set("X-Forwarded-User", "tanaka-qc@corp.local")
	reqQC.Header.Set("X-Forwarded-Groups", "qc-team,all-staff")
	wQC := httptest.NewRecorder()
	muxSSO.ServeHTTP(wQC, reqQC)
	var stQC AdminStatus
	_ = json.Unmarshal(wQC.Body.Bytes(), &stQC)
	if !stQC.Authenticated || stQC.CanManage || stQC.Role != "user" || stQC.User != "tanaka-qc@corp.local" || stQC.AuthMethod != "proxy_sso" {
		t.Fatalf("unexpected QC proxy SSO status: %+v", stQC)
	}

	// 2c. Admin group member from trusted proxy -> CanManage=true, 201 on repo add
	reqAdmin := httptest.NewRequest(http.MethodPost, "/api/github/repos", strings.NewReader(`{"owner":"corp","repo":"app","default_branch":"main"}`))
	reqAdmin.RemoteAddr = "127.0.0.1:44321"
	reqAdmin.Header.Set("X-Forwarded-User", "sato-ops@corp.local")
	reqAdmin.Header.Set("X-Forwarded-Groups", "all-staff,demi-admins")
	wAdmin := httptest.NewRecorder()
	muxSSO.ServeHTTP(wAdmin, reqAdmin)
	if wAdmin.Code != http.StatusCreated {
		t.Fatalf("expected 201 for proxy SSO admin group, got %d: %s", wAdmin.Code, wAdmin.Body.String())
	}
}

func TestAdminAuthBootstrapToken(t *testing.T) {
	a := NewAdminAuth("", "127.0.0.1:8080")
	tok, gen := a.EnsureBootstrapToken()
	if !gen || !strings.HasPrefix(tok, "demi_adm_") {
		t.Fatalf("expected generated demi_adm_ bootstrap token, got gen=%v tok=%q", gen, tok)
	}
	st := a.Status(httptest.NewRequest(http.MethodGet, "/api/admin/status", nil))
	if !st.Configured || !st.BootstrapToken || st.CanManage {
		t.Fatalf("expected configured=true bootstrap_token=true can_manage=false before login, got %+v", st)
	}
	if !a.verifyToken(tok) {
		t.Fatalf("bootstrap token should verify")
	}
	// Proxy SSO enabled should NOT generate a bootstrap token
	p := NewAdminAuth("", "127.0.0.1:8080")
	p.Proxy.Enabled = true
	if _, gen2 := p.EnsureBootstrapToken(); gen2 {
		t.Fatalf("proxy-enabled auth should not generate bootstrap token")
	}
}
