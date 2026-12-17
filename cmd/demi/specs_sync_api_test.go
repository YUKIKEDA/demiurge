package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/verify"
)

func TestSpecsExportPreviewAndAdminProtectedAPI(t *testing.T) {
	tmp := t.TempDir()
	specsDir := filepath.Join(tmp, "specs")
	store, err := db.Open(filepath.Join(tmp, "specs_sync.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	_, err = store.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "Web UI 書き出し仕様",
		BodyMD:    "本文テスト",
		Status:    "approved",
		Component: "verify",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	srv := &Server{
		Store:    store,
		AI:       ai.NewDefaultClient(),
		Admin:    NewAdminAuth("secret-admin-token", "127.0.0.1:8080"),
		SpecsDir: specsDir,
		RepoRoot: tmp,
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. GET /api/specs/export/preview succeeds without admin auth
	prevReq := httptest.NewRequest(http.MethodGet, "/api/specs/export/preview", nil)
	prevRec := httptest.NewRecorder()
	mux.ServeHTTP(prevRec, prevReq)
	if prevRec.Code != http.StatusOK {
		t.Fatalf("GET preview status=%d body=%s", prevRec.Code, prevRec.Body.String())
	}
	var plan verify.SpecsExportPlan
	if decErr := json.Unmarshal(prevRec.Body.Bytes(), &plan); decErr != nil {
		t.Fatalf("decode plan: %v", decErr)
	}
	if plan.Summary.Added != 1 || len(plan.Files) != 1 || plan.Files[0].Key != "SPEC-001" {
		t.Fatalf("unexpected preview plan: %+v", plan)
	}

	// 2. POST /api/specs/export without admin token returns 403
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/specs/export", bytes.NewBufferString(`{}`))
	unauthRec := httptest.NewRecorder()
	mux.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without admin token, got %d", unauthRec.Code)
	}

	// 3. POST /api/specs/export with admin token writes specs/spec/SPEC-001.md
	expReq := httptest.NewRequest(http.MethodPost, "/api/specs/export", bytes.NewBufferString(`{}`))
	expReq.Header.Set("X-Demi-Admin-Token", "secret-admin-token")
	expRec := httptest.NewRecorder()
	mux.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("POST export status=%d body=%s", expRec.Code, expRec.Body.String())
	}
	var expRes verify.SpecsExportResult
	if decErr := json.Unmarshal(expRec.Body.Bytes(), &expRes); decErr != nil {
		t.Fatalf("decode export result: %v", decErr)
	}
	if expRes.WrittenCount != 1 || expRes.WrittenFiles[0] != "spec/SPEC-001.md" {
		t.Fatalf("unexpected export result: %+v", expRes)
	}
	if _, statErr := os.Stat(filepath.Join(specsDir, "spec", "SPEC-001.md")); statErr != nil {
		t.Fatalf("exported file not found on disk: %v", statErr)
	}

	// 4. Subsequent preview reports 0 added / 0 modified / 1 unchanged
	prevReq2 := httptest.NewRequest(http.MethodGet, "/api/specs/export/preview", nil)
	prevRec2 := httptest.NewRecorder()
	mux.ServeHTTP(prevRec2, prevReq2)
	var plan2 verify.SpecsExportPlan
	if decErr := json.Unmarshal(prevRec2.Body.Bytes(), &plan2); decErr != nil {
		t.Fatalf("decode plan2: %v", decErr)
	}
	if plan2.Summary.Added != 0 || plan2.Summary.Modified != 0 || plan2.Summary.Unchanged != 1 {
		t.Fatalf("expected clean plan after export, got %+v", plan2.Summary)
	}

	// 5. Update item and test POST /api/specs/export/pr in GitHub Mock Mode (requires admin)
	if _, updErr := store.UpdateItem(ctx, "SPEC-001", "Web UI 書き出し仕様 (改訂)", "本文改訂", "approved", "", 0, "tester", "改訂"); updErr != nil {
		t.Fatalf("update item: %v", updErr)
	}
	srv.setGitHubMockMode(true, false)

	unauthPR := httptest.NewRequest(http.MethodPost, "/api/specs/export/pr", bytes.NewBufferString(`{}`))
	unauthPRRec := httptest.NewRecorder()
	mux.ServeHTTP(unauthPRRec, unauthPR)
	if unauthPRRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for export/pr without admin, got %d", unauthPRRec.Code)
	}

	prReq := httptest.NewRequest(http.MethodPost, "/api/specs/export/pr", bytes.NewBufferString(`{"branch_name":"docs/test-pr","pr_title":"仕様更新PR"}`))
	prReq.Header.Set("X-Demi-Admin-Token", "secret-admin-token")
	prRec := httptest.NewRecorder()
	mux.ServeHTTP(prRec, prReq)
	if prRec.Code != http.StatusCreated {
		t.Fatalf("POST export/pr status=%d body=%s", prRec.Code, prRec.Body.String())
	}
	var prRes verify.SpecsPRResult
	if decErr := json.Unmarshal(prRec.Body.Bytes(), &prRes); decErr != nil {
		t.Fatalf("decode pr result: %v", decErr)
	}
	if prRes.Mode != "mock" || prRes.Branch != "docs/test-pr" || prRes.PRNumber == 0 {
		t.Fatalf("unexpected mock PR result: %+v", prRes)
	}

	// 6. Reject leading '-' in branch_name or base_branch to prevent git option injection
	for _, payload := range []string{
		`{"branch_name":"-upload-pack"}`,
		`{"branch_name":"docs/ok","base_branch":"--exec"}`,
	} {
		badReq := httptest.NewRequest(http.MethodPost, "/api/specs/export/pr", bytes.NewBufferString(payload))
		badReq.Header.Set("X-Demi-Admin-Token", "secret-admin-token")
		badRec := httptest.NewRecorder()
		mux.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for payload %s, got %d (%s)", payload, badRec.Code, badRec.Body.String())
		}
	}
}
