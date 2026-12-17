package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/db"
)

func newUpstreamTestServer(t *testing.T) *Server {
	t.Helper()
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	mockAI := &ai.MockClient{}
	return &Server{
		Store:    st,
		AI:       mockAI,
		Grill:    ai.NewGrillEngine(st, mockAI),
		SpecsDir: "../../specs",
		Admin:    NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
	}
}

func TestUpstreamPipelineAPI_GenerateListApproveAndDefer(t *testing.T) {
	srv := newUpstreamTestServer(t)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Generate proposal from voice
	genBody := `{"source_type":"voice","source_ref":"INSIGHT-42","source_text":"品質チェックの履歴をCSVで出力したい"}`
	req := httptest.NewRequest(http.MethodPost, "/api/upstream/proposals/generate", bytes.NewBufferString(genBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var genResp ai.UpstreamProposalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &genResp); err != nil {
		t.Fatalf("decode generate response: %v", err)
	}
	if genResp.QueueItem.Status != "proposed" {
		t.Fatalf("expected status=proposed, got %q", genResp.QueueItem.Status)
	}
	if len(genResp.Cascade.Items) < 3 {
		t.Fatalf("expected >=3 drafted items (STORY/REQ/SPEC), got %d", len(genResp.Cascade.Items))
	}

	// Verify SPEC passed ParseAndLintEARS
	foundValidSpec := false
	for _, it := range genResp.Cascade.Items {
		if it.ItemType == "spec" && it.EARSLint != nil && it.EARSLint.Valid {
			foundValidSpec = true
		}
	}
	if !foundValidSpec {
		t.Fatalf("expected drafted spec to have valid EARS lint result")
	}

	// 2. List proposed queue
	listReq := httptest.NewRequest(http.MethodGet, "/api/upstream/proposals?status=proposed", nil)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listRec.Code)
	}

	// 3. Reject approval if user edits SPEC to invalid EARS
	badCascade := genResp.Cascade
	for i := range badCascade.Items {
		if badCascade.Items[i].ItemType == "spec" {
			badCascade.Items[i].BodyMD = "システムは適切に動くべきである。"
		}
	}
	badApprovePayload, _ := json.Marshal(map[string]any{
		"cascade": badCascade,
	})
	badReq := httptest.NewRequest(http.MethodPost, "/api/upstream/proposals/"+genResp.QueueItem.ID+"/approve", bytes.NewReader(badApprovePayload))
	badReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when approving invalid EARS spec, got %d: %s", badRec.Code, badRec.Body.String())
	}

	// 4. Approve valid proposal
	okReq := httptest.NewRequest(http.MethodPost, "/api/upstream/proposals/"+genResp.QueueItem.ID+"/approve", bytes.NewBufferString(`{}`))
	okReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	okRec := httptest.NewRecorder()
	mux.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on approve, got %d: %s", okRec.Code, okRec.Body.String())
	}

	// 5. Generate second proposal and defer it
	req2 := httptest.NewRequest(http.MethodPost, "/api/upstream/proposals/generate", bytes.NewBufferString(`{"source_type":"diagnosis","source_ref":"DIAG-1","source_text":"モバイルアプリ対応"}`))
	req2.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("expected 201 for 2nd generate, got %d", rec2.Code)
	}
	var gen2 ai.UpstreamProposalResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &gen2)

	deferReq := httptest.NewRequest(http.MethodPost, "/api/upstream/proposals/"+gen2.QueueItem.ID+"/defer", bytes.NewBufferString(`{"defer_reason":"次期マイルストーン送り"}`))
	deferReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	deferRec := httptest.NewRecorder()
	mux.ServeHTTP(deferRec, deferReq)
	if deferRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on defer, got %d: %s", deferRec.Code, deferRec.Body.String())
	}
}

func TestUpstreamPipelineAPI_RequiresAdminOnMutations(t *testing.T) {
	srv := newUpstreamTestServer(t)
	srv.Admin = NewAdminAuth("test-admin-token", "127.0.0.1:8080")
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Read-only list & stateless lint remain accessible
	listReq := httptest.NewRequest(http.MethodGet, "/api/upstream/proposals", nil)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/upstream/proposals, got %d", listRec.Code)
	}

	lintReq := httptest.NewRequest(http.MethodPost, "/api/upstream/proposals/lint", bytes.NewBufferString(`{"items":[]}`))
	lintRec := httptest.NewRecorder()
	mux.ServeHTTP(lintRec, lintReq)
	if lintRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/upstream/proposals/lint, got %d", lintRec.Code)
	}

	// Mutating endpoints reject unauthenticated callers with 403
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/api/upstream/proposals/generate", `{"source_type":"voice","source_text":"test"}`},
		{"/api/upstream/proposals/nonexistent/approve", `{}`},
		{"/api/upstream/proposals/nonexistent/defer", `{"defer_reason":"later"}`},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBufferString(tc.body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for unauthenticated POST %s, got %d: %s", tc.path, rec.Code, rec.Body.String())
		}
	}
}
