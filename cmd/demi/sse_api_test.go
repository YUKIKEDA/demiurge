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
	"demiurge/internal/runner"
	"demiurge/internal/verify"
)

// @relation(SPEC-019)
func TestWrapHTTP_StatusRecorderUnwrapFlush(t *testing.T) {
	var flushErr error
	handler := WrapHTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: ping\ndata: {\"ok\":true}\n\n"))
		rc := http.NewResponseController(w)
		flushErr = rc.Flush()
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/stream-test", nil)
	handler.ServeHTTP(rec, req)

	if flushErr != nil {
		t.Fatalf("expected ResponseController.Flush() to succeed through WrapHTTP, got: %v", flushErr)
	}
	if !rec.Flushed {
		t.Fatalf("expected underlying ResponseRecorder to be flushed")
	}
	if !strings.Contains(rec.Body.String(), "event: ping") {
		t.Fatalf("unexpected body: %q", rec.Body.String())
	}
}

func newSSETestServer(t *testing.T, repoRoot string) (*Server, http.Handler) {
	t.Helper()
	store, err := db.Open(filepath.Join(t.TempDir(), "sse.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	specsDir := filepath.Join(t.TempDir(), "specs")
	_ = os.MkdirAll(specsDir, 0o755)
	if repoRoot == "" {
		repoRoot = t.TempDir()
	}

	s := &Server{
		Store:     store,
		AI:        &ai.MockClient{},
		Assurance: verify.NewAssuranceEngine(store, specsDir, repoRoot),
		Runner:    runner.NewHybridRunner(store, nil),
		Admin:     NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
		SpecsDir:  specsDir,
		RepoRoot:  repoRoot,
	}
	mux := http.NewServeMux()
	s.RegisterRoutes(mux)
	return s, WrapHTTP(mux)
}

// @relation(SPEC-018)
func TestAIChatStream_EmitsMetaDeltaAndDone(t *testing.T) {
	_, h := newSSETestServer(t, "")
	body := bytes.NewBufferString(`{"message":"SPEC-018 の確認","active_tab":"仕様一覧"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/ai/chat/stream", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", rec.Header().Get("Content-Type"))
	}
	if !rec.Flushed {
		t.Fatalf("expected SSE response to flush")
	}
	raw := rec.Body.String()
	for _, want := range []string{"event: meta\n", "event: delta\n", "event: done\n"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("missing %q in SSE stream:\n%s", want, raw)
		}
	}
}

// @relation(SPEC-010)
func TestAssuranceVerifyStream_StreamsGoTestProgressAndDone(t *testing.T) {
	repoDir := t.TempDir()
	goMod := "module example.com/ssetest\n\ngo 1.22\n"
	goTest := `package ssetest

import "testing"

func TestSamplePass(t *testing.T) {}
`
	if err := os.WriteFile(filepath.Join(repoDir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "sample_test.go"), []byte(goTest), 0o600); err != nil {
		t.Fatal(err)
	}

	_, h := newSSETestServer(t, repoDir)
	req := httptest.NewRequest(http.MethodPost, "/api/assurance/verify/stream", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	if !strings.Contains(raw, "event: progress\n") {
		t.Fatalf("expected progress events, got:\n%s", raw)
	}
	if !strings.Contains(raw, "TestSamplePass") {
		t.Fatalf("expected TestSamplePass in streamed progress events, got:\n%s", raw)
	}
	if !strings.Contains(raw, "event: done\n") {
		t.Fatalf("expected done event, got:\n%s", raw)
	}
}

// @relation(SPEC-010)
func TestRunnerStream_StartAndJobStream(t *testing.T) {
	s, h := newSSETestServer(t, "")
	spec, err := s.Store.CreateItem(context.Background(), db.Item{
		ItemType:  "spec",
		Title:     "SSE ストリーミング検証仕様",
		Component: "verify",
		Priority:  2,
		Status:    "approved",
		BodyMD:    "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** 実行要求を受け付けたとき\n- **対象:** ランナー\n- **事後条件:** 進捗を SSE で配信する",
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	// 0. Unauthenticated runner start stream must be rejected with 403
	payload, _ := json.Marshal(map[string]string{"spec_key": spec.Key, "mode": "local"})
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/runner/start/stream", bytes.NewReader(payload))
	unauthReq.Header.Set("Content-Type", "application/json")
	unauthRec := httptest.NewRecorder()
	h.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without admin auth, got %d (%s)", unauthRec.Code, unauthRec.Body.String())
	}

	// 1. Stream runner start (dry-run local mode, authenticated admin)
	req := httptest.NewRequest(http.MethodPost, "/api/runner/start/stream", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	for _, want := range []string{"event: status\n", "event: log\n", "event: done\n"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("missing %q in runner start stream:\n%s", want, raw)
		}
	}

	// 2. Stream existing completed job by ID
	jobs, err := s.Store.ListImplJobs(context.Background(), 10)
	if err != nil || len(jobs) == 0 {
		t.Fatalf("expected at least 1 impl job, err=%v len=%d", err, len(jobs))
	}
	req2 := httptest.NewRequest(http.MethodGet, "/api/runner/jobs/"+jobs[0].ID+"/stream", nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for job stream, got %d (%s)", rec2.Code, rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), "event: done\n") {
		t.Fatalf("expected done event in job stream:\n%s", rec2.Body.String())
	}
}
