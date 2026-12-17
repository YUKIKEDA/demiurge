package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"demiurge/internal/db"
	"demiurge/internal/github"
)

func TestReleaseStrategyAndCoverageDiagnostics_MockMode(t *testing.T) {
	ctx := context.Background()
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Seed STORY-001 (with REQ-001 -> SPEC-001) and STORY-002 (no specs yet -> unstarted gap).
	s1, err := st.CreateItem(ctx, db.Item{
		Key: "STORY-001", ItemType: "story", Title: "6層品質保証", Status: "approved", Component: "verify", Priority: 1, CreatedBy: "test",
	})
	if err != nil {
		t.Fatalf("CreateItem STORY-001: %v", err)
	}
	if _, err = st.CreateItem(ctx, db.Item{
		Key: "STORY-002", ItemType: "story", Title: "未着手ストーリー", Status: "approved", Component: "ui", Priority: 2, CreatedBy: "test",
	}); err != nil {
		t.Fatalf("CreateItem STORY-002: %v", err)
	}
	r1, err := st.CreateItem(ctx, db.Item{
		Key: "REQ-001", ItemType: "req", Title: "要件1", Status: "approved", Component: "verify", Priority: 1, CreatedBy: "test",
	})
	if err != nil {
		t.Fatalf("CreateItem REQ-001: %v", err)
	}
	sp1, err := st.CreateItem(ctx, db.Item{
		Key: "SPEC-001", ItemType: "spec", Title: "仕様1", Status: "approved", Component: "verify", Priority: 1, CreatedBy: "test",
	})
	if err != nil {
		t.Fatalf("CreateItem SPEC-001: %v", err)
	}
	if err = st.CreateLink(ctx, r1.ID, s1.ID, "derives_from", "test"); err != nil {
		t.Fatalf("link r1->s1: %v", err)
	}
	if err = st.CreateLink(ctx, sp1.ID, r1.ID, "derives_from", "test"); err != nil {
		t.Fatalf("link sp1->r1: %v", err)
	}

	srv := &Server{
		Store:        st,
		ghMockMode:   true,
		ghMockClient: github.NewMockWorkspaceClient(),
		Admin:        NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Diagnostics in mock mode: Milestone #1 is auto-seeded to STORY-001, Milestone #2 is unlinked, STORY-002 is unstarted.
	reqDiag := httptest.NewRequest(http.MethodGet, "/api/strategy/coverage-diagnostics", nil)
	recDiag := httptest.NewRecorder()
	mux.ServeHTTP(recDiag, reqDiag)
	if recDiag.Code != http.StatusOK {
		t.Fatalf("GET /api/strategy/coverage-diagnostics status=%d body=%s", recDiag.Code, recDiag.Body.String())
	}
	var diag StrategyCoverageDiagnostics
	if err = json.Unmarshal(recDiag.Body.Bytes(), &diag); err != nil {
		t.Fatalf("unmarshal diagnostics: %v", err)
	}
	if !diag.MockMode || !diag.GitHubConfigured {
		t.Fatalf("expected mock_mode=true & github_configured=true, got %+v", diag)
	}
	if diag.Summary.UnlinkedMilestonesCount != 1 || diag.UnlinkedMilestones[0].Number != 2 {
		t.Fatalf("expected milestone #2 unlinked, got %+v", diag.UnlinkedMilestones)
	}
	if diag.Summary.UnstartedStrategies != 1 || diag.Unstarted[0].Key != "STORY-002" {
		t.Fatalf("expected STORY-002 unstarted, got %+v", diag.Unstarted)
	}

	// 2. Upsert release strategy for Milestone #2
	reqPut := httptest.NewRequest(http.MethodPut, "/api/release-strategies/2", strings.NewReader(`{
		"strategy_key": "STORY-002",
		"planning_mode": "scope_boxed",
		"planning_rationale": "機能完結を優先するため機能先行を採用",
		"deferred_items": [
			{"title": "バッチ自動通知", "category": "deferred", "reason": "次期リリースへ延期"}
		]
	}`))
	reqPut.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	recPut := httptest.NewRecorder()
	mux.ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusOK {
		t.Fatalf("PUT /api/release-strategies/2 status=%d body=%s", recPut.Code, recPut.Body.String())
	}

	// 3. Re-check diagnostics: unlinked_milestones should now be 0
	reqDiag2 := httptest.NewRequest(http.MethodGet, "/api/strategy/coverage-diagnostics", nil)
	recDiag2 := httptest.NewRecorder()
	mux.ServeHTTP(recDiag2, reqDiag2)
	var diag2 StrategyCoverageDiagnostics
	if err = json.Unmarshal(recDiag2.Body.Bytes(), &diag2); err != nil {
		t.Fatalf("unmarshal diag2: %v", err)
	}
	if diag2.Summary.UnlinkedMilestonesCount != 0 {
		t.Fatalf("expected 0 unlinked milestones after linking #2, got %+v", diag2.UnlinkedMilestones)
	}
}
