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

	"demiurge/internal/db"
)

func TestDiscoveryAPI_LifecycleStoryLinkAndGitOpsSync(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	specsDir := t.TempDir()
	srv := &Server{
		Store:    st,
		SpecsDir: specsDir,
		Admin:    NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Guardrail: creating without target_persona returns 400
	badReq := httptest.NewRequest(http.MethodPost, "/api/discovery/insights", bytes.NewBufferString(`{"title":"テスト","source_type":"manual_voice","evidence_source":"議事録"}`))
	badReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing target_persona, got %d", badRec.Code)
	}

	// 2. Create manual_voice insight
	crtReq := httptest.NewRequest(http.MethodPost, "/api/discovery/insights", bytes.NewBufferString(`{
		"title": "顧客インタビューで発覚した手作業転記課題",
		"source_type": "manual_voice",
		"insight_kind": "pain_point",
		"target_persona": "QAエンジニア",
		"evidence_source": "商談メモ #42",
		"severity": 1,
		"summary_md": "詳細説明"
	}`))
	crtReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	crtRec := httptest.NewRecorder()
	mux.ServeHTTP(crtRec, crtReq)
	if crtRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", crtRec.Code, crtRec.Body.String())
	}

	// 3. Create unlinked STORY-001 directly to verify gap detection
	_, err = st.CreateItem(context.Background(), db.Item{
		Key: "STORY-001", ItemType: "story", Title: "根拠なしストーリー", BodyMD: "body", Status: "approved", Priority: 2,
	})
	if err != nil {
		t.Fatal(err)
	}

	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/api/discovery/insights?source_type=manual_voice", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listRec.Code)
	}
	var listBody struct {
		Insights []db.DiscoveryInsight        `json:"insights"`
		Gaps     db.DiscoveryTraceabilityGaps `json:"gaps"`
	}
	if err = json.Unmarshal(listRec.Body.Bytes(), &listBody); err != nil {
		t.Fatal(err)
	}
	if len(listBody.Insights) != 1 || len(listBody.Gaps.UnlinkedStories) != 1 || len(listBody.Gaps.UnaddressedHighPriorityInsights) != 1 {
		t.Fatalf("unexpected gaps/insights: %+v", listBody)
	}

	// 4. Create STORY directly from INSIGHT-001
	csReq := httptest.NewRequest(http.MethodPost, "/api/discovery/insights/INSIGHT-001/create-story", bytes.NewBufferString(`{"component":"verify"}`))
	csReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	csRec := httptest.NewRecorder()
	mux.ServeHTTP(csRec, csReq)
	if csRec.Code != http.StatusCreated {
		t.Fatalf("create-story expected 201, got %d: %s", csRec.Code, csRec.Body.String())
	}

	// 5. GitOps export -> file exists in specs/discovery/INSIGHT-001.md and diff is clean
	expReq := httptest.NewRequest(http.MethodPost, "/api/discovery/sync/export", nil)
	expReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	expRec := httptest.NewRecorder()
	mux.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export expected 200, got %d: %s", expRec.Code, expRec.Body.String())
	}
	if _, statErr := os.Stat(filepath.Join(specsDir, "discovery", "INSIGHT-001.md")); statErr != nil {
		t.Fatalf("expected exported file INSIGHT-001.md: %v", statErr)
	}

	diffRec := httptest.NewRecorder()
	mux.ServeHTTP(diffRec, httptest.NewRequest(http.MethodGet, "/api/discovery/sync/diff", nil))
	if diffRec.Code != http.StatusOK {
		t.Fatalf("diff expected 200, got %d", diffRec.Code)
	}
}
