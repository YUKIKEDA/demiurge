package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/db"
)

func TestFlowAnalyticsAPI_MockModeAndNoIndividualMetrics(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	mockAI := &ai.MockClient{}
	srv := &Server{
		Store: st,
		AI:    mockAI,
		Grill: ai.NewGrillEngine(st, mockAI),
	}
	srv.setGitHubMockMode(true, false)

	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/analytics/flow", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	bodyStr := rec.Body.String()
	// Guardrail: must NEVER contain individual developer rankings or assignees
	for _, forbidden := range []string{`"assignees"`, `"author_ranking"`, `"developer_score"`} {
		if strings.Contains(bodyStr, forbidden) {
			t.Fatalf("flow analytics response must not contain individual metric %s", forbidden)
		}
	}

	var rep FlowBottleneckReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !rep.MockMode {
		t.Fatalf("expected mock_mode=true")
	}
	if len(rep.Stages) != 4 {
		t.Fatalf("expected 4 process stages, got %d", len(rep.Stages))
	}
	if len(rep.ByComponent) != 5 {
		t.Fatalf("expected 5 canonical feature components, got %d", len(rep.ByComponent))
	}
	if len(rep.Bottlenecks) == 0 || len(rep.Bottlenecks) > 3 {
		t.Fatalf("expected 1..3 bottlenecks in mock mode, got %d", len(rep.Bottlenecks))
	}
}
