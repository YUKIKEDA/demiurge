package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/github"
	"demiurge/internal/logging"
	"demiurge/internal/runner"
)

// @relation(SPEC-019)
// @relation(SPEC-021)
// @relation(SPEC-022)
func TestAdminRBACProtectsDestructiveAndServerMutatingRoutes(t *testing.T) {
	var logBuf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(logging.New(&logBuf, "info", "json"))
	defer slog.SetDefault(prev)

	store, err := db.Open(filepath.Join(t.TempDir(), "rbac_routes.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	_, err = store.UpsertGitHubRepo(ctx, "acme", "demi", "main", "")
	if err != nil {
		t.Fatalf("UpsertGitHubRepo: %v", err)
	}
	specItem, err := store.CreateItem(ctx, db.Item{
		Key:       "SPEC-901",
		ItemType:  "spec",
		Title:     "RBAC検証用仕様",
		BodyMD:    "## 受け入れ条件 (EARS)\n### AC-1 (Ubiquitous)\n- **対象:** システム\n- **事後条件:** 応答する",
		Status:    "approved",
		Component: "ops",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("CreateItem SPEC-901: %v", err)
	}
	delItem, err := store.CreateItem(ctx, db.Item{
		Key:       "SPEC-902",
		ItemType:  "spec",
		Title:     "削除対象仕様",
		BodyMD:    "削除テスト",
		Status:    "draft",
		Component: "ops",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("CreateItem SPEC-902: %v", err)
	}

	stubGH := &stubWorkspaceGH{
		issues: []github.IssueInfo{
			{Number: 10, NodeID: "I_10", Title: "既存Issue", State: "open"},
		},
		milestones: []github.MilestoneInfo{
			{Number: 1, Title: "v1.0", State: "open", PlanningMode: "scope_boxed"},
		},
	}

	const adminToken = "test-rbac-secret-token"
	srv := &Server{
		Store:       store,
		AI:          &ai.MockClient{},
		Runner:      runner.NewHybridRunner(store, nil),
		GHToken:     "ghp_test",
		GHWorkspace: stubGH,
		Admin:       NewAdminAuth(adminToken, "0.0.0.0:8080"),
	}
	defer srv.Runner.Wait()
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	handler := WrapHTTP(mux)

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		action     string
		wantStatus int
	}{
		{
			name:       "runner start",
			method:     http.MethodPost,
			path:       "/api/runner/start",
			body:       `{"spec_key":"` + specItem.Key + `","mode":"github"}`,
			action:     "runner.start",
			wantStatus: http.StatusAccepted,
		},
		{
			name:       "runner cancel",
			method:     http.MethodPost,
			path:       "/api/runner/jobs/job-rbac-test/cancel",
			body:       `{}`,
			action:     "runner.cancel",
			wantStatus: http.StatusOK,
		},
		{
			name:       "github mock toggle",
			method:     http.MethodPost,
			path:       "/api/github/mock",
			body:       `{"enabled":false}`,
			action:     "github.mock.toggle",
			wantStatus: http.StatusOK,
		},
		{
			name:       "demo seed",
			method:     http.MethodPost,
			path:       "/api/demo/seed",
			body:       `{}`,
			action:     "demo.seed",
			wantStatus: http.StatusOK,
		},
		{
			name:       "delete item",
			method:     http.MethodDelete,
			path:       "/api/items/" + delItem.Key,
			action:     "item.delete",
			wantStatus: http.StatusOK,
		},
		{
			name:       "create github issue",
			method:     http.MethodPost,
			path:       "/api/github/issues",
			body:       `{"title":"[SPEC-901] RBACテストIssue","body":"test"}`,
			action:     "github.issue.create",
			wantStatus: http.StatusCreated,
		},
		{
			name:       "update github issue",
			method:     http.MethodPatch,
			path:       "/api/github/issues/10",
			body:       `{"title":"更新後タイトル"}`,
			action:     "github.issue.update",
			wantStatus: http.StatusOK,
		},
		{
			name:       "close github issue",
			method:     http.MethodPost,
			path:       "/api/github/issues/10/close",
			body:       `{"state_reason":"completed"}`,
			action:     "github.issue.close",
			wantStatus: http.StatusOK,
		},
		{
			name:       "add project item",
			method:     http.MethodPost,
			path:       "/api/github/projects/items",
			body:       `{"project_id":"PVT_1","content_node_id":"I_10"}`,
			action:     "github.project.item.add",
			wantStatus: http.StatusCreated,
		},
		{
			name:       "update project item status",
			method:     http.MethodPatch,
			path:       "/api/github/projects/items/status",
			body:       `{"project_id":"PVT_1","item_id":"PVTI_1","field_id":"F_1","option_id":"OPT_1"}`,
			action:     "github.project.item.status",
			wantStatus: http.StatusOK,
		},
		{
			name:       "delete project item",
			method:     http.MethodDelete,
			path:       "/api/github/projects/items",
			body:       `{"project_id":"PVT_1","item_id":"PVTI_1"}`,
			action:     "github.project.item.delete",
			wantStatus: http.StatusOK,
		},
		{
			name:       "create github milestone",
			method:     http.MethodPost,
			path:       "/api/github/milestones",
			body:       `{"title":"v2.0.0","description":"test"}`,
			action:     "github.milestone.create",
			wantStatus: http.StatusCreated,
		},
		{
			name:       "update github milestone",
			method:     http.MethodPatch,
			path:       "/api/github/milestones/1",
			body:       `{"title":"v1.0.1","state":"open"}`,
			action:     "github.milestone.update",
			wantStatus: http.StatusOK,
		},
		{
			name:       "delete github milestone",
			method:     http.MethodDelete,
			path:       "/api/github/milestones/1",
			action:     "github.milestone.delete",
			wantStatus: http.StatusOK,
		},
		{
			name:       "create github release",
			method:     http.MethodPost,
			path:       "/api/github/releases",
			body:       `{"tag_name":"v1.0.0","body":"# v1.0.0"}`,
			action:     "github.release.create",
			wantStatus: http.StatusCreated,
		},
	}

	// Obtain an admin session cookie via POST /api/admin/login
	loginReq := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"token":"`+adminToken+`"}`))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("admin login failed: status=%d body=%s", loginRec.Code, loginRec.Body.String())
	}
	var adminCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == adminSessionCookieName {
			adminCookie = c
		}
	}
	if adminCookie == nil {
		t.Fatalf("missing admin session cookie")
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logBuf.Reset()

			// 1. Unauthenticated request must return 403 Forbidden with code=admin_required and denied audit log
			unauthReq := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			unauthRec := httptest.NewRecorder()
			handler.ServeHTTP(unauthRec, unauthReq)
			if unauthRec.Code != http.StatusForbidden {
				t.Fatalf("unauthenticated %s %s: expected 403, got %d body=%s", tc.method, tc.path, unauthRec.Code, unauthRec.Body.String())
			}
			var errResp map[string]string
			if err := json.Unmarshal(unauthRec.Body.Bytes(), &errResp); err != nil {
				t.Fatalf("decode 403 json: %v", err)
			}
			if errResp["code"] != "admin_required" {
				t.Fatalf("expected code=admin_required, got %+v", errResp)
			}
			deniedLogs := logBuf.String()
			for _, want := range []string{`"event_type":"audit"`, `"action":"` + tc.action + `"`, `"result":"denied"`} {
				if !strings.Contains(deniedLogs, want) {
					t.Fatalf("missing denied audit log %s in:\n%s", want, deniedLogs)
				}
			}

			// 2. Authenticated admin request must succeed and record success audit log
			logBuf.Reset()
			authReq := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			authReq.AddCookie(adminCookie)
			authRec := httptest.NewRecorder()
			handler.ServeHTTP(authRec, authReq)
			if authRec.Code != tc.wantStatus {
				t.Fatalf("authenticated %s %s: expected %d, got %d body=%s", tc.method, tc.path, tc.wantStatus, authRec.Code, authRec.Body.String())
			}
			okLogs := logBuf.String()
			for _, want := range []string{`"event_type":"audit"`, `"action":"` + tc.action + `"`, `"result":"success"`} {
				if !strings.Contains(okLogs, want) {
					t.Fatalf("missing success audit log %s in:\n%s", want, okLogs)
				}
			}
		})
	}
}

// @relation(SPEC-019)
func TestAdminRBACProxySSORoleEnforcementOnDestructiveRoutes(t *testing.T) {
	var logBuf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(logging.New(&logBuf, "info", "json"))
	defer slog.SetDefault(prev)

	store, err := db.Open(filepath.Join(t.TempDir(), "rbac_sso.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	auth := NewAdminAuth("", "0.0.0.0:8080")
	auth.Proxy.Enabled = true
	auth.Proxy.AdminGroups = []string{"demiurge-admins"}
	auth.Proxy.TrustedProxyCIDRs = []string{"127.0.0.1/32"}

	srv := &Server{
		Store: store,
		Admin: auth,
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	handler := WrapHTTP(mux)

	// Non-admin SSO user -> 403 Forbidden with actor=alice in audit log
	reqUser := httptest.NewRequest(http.MethodPost, "/api/github/mock", strings.NewReader(`{"enabled":true}`))
	reqUser.RemoteAddr = "127.0.0.1:54321"
	reqUser.Header.Set("X-Forwarded-User", "alice")
	reqUser.Header.Set("X-Forwarded-Groups", "developers")
	recUser := httptest.NewRecorder()
	handler.ServeHTTP(recUser, reqUser)
	if recUser.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin SSO user, got %d: %s", recUser.Code, recUser.Body.String())
	}
	if !strings.Contains(logBuf.String(), `"actor":"alice"`) || !strings.Contains(logBuf.String(), `"result":"denied"`) {
		t.Fatalf("expected denied audit log for alice, got:\n%s", logBuf.String())
	}

	// Admin SSO user -> 200 OK with actor=bob in audit log
	logBuf.Reset()
	reqAdmin := httptest.NewRequest(http.MethodPost, "/api/github/mock", strings.NewReader(`{"enabled":true}`))
	reqAdmin.RemoteAddr = "127.0.0.1:54321"
	reqAdmin.Header.Set("X-Forwarded-User", "bob")
	reqAdmin.Header.Set("X-Forwarded-Groups", "developers,demiurge-admins")
	recAdmin := httptest.NewRecorder()
	handler.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin SSO user, got %d: %s", recAdmin.Code, recAdmin.Body.String())
	}
	if !strings.Contains(logBuf.String(), `"actor":"bob"`) || !strings.Contains(logBuf.String(), `"result":"success"`) {
		t.Fatalf("expected success audit log for bob, got:\n%s", logBuf.String())
	}
}
