package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/discovery"
)

func TestMarketDiagnosisAPI_EndToEnd(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	mockAI := &ai.MockClient{}
	srv := &Server{
		Store:    st,
		AI:       mockAI,
		Grill:    ai.NewGrillEngine(st, mockAI),
		Admin:    NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
		SpecsDir: "../../specs",
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Create watchlist (admin required)
	wlReq := httptest.NewRequest(http.MethodPost, "/api/discovery/watchlists", bytes.NewBufferString(`{"name":"EARS競合","kind":"competitor_repo","target":"example/ears","interval_hours":168}`))
	wlReq.Header.Set("Content-Type", "application/json")
	wlReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	wlRec := httptest.NewRecorder()
	mux.ServeHTTP(wlRec, wlReq)
	if wlRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating watchlist, got %d: %s", wlRec.Code, wlRec.Body.String())
	}
	var wl db.MarketWatchlist
	_ = json.Unmarshal(wlRec.Body.Bytes(), &wl)

	// 2. Run watchlist manually
	runReq := httptest.NewRequest(http.MethodPost, "/api/discovery/watchlists/"+wl.ID+"/run", bytes.NewBufferString(`{}`))
	runReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	runRec := httptest.NewRecorder()
	mux.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusOK {
		t.Fatalf("expected 200 running watchlist, got %d: %s", runRec.Code, runRec.Body.String())
	}
	var runRes discovery.WatchlistRunResult
	_ = json.Unmarshal(runRec.Body.Bytes(), &runRes)
	if runRes.InsertedCount != 1 {
		t.Fatalf("expected 1 inserted signal, got %+v", runRes)
	}

	// 3. Record customer voice
	vcReq := httptest.NewRequest(http.MethodPost, "/api/discovery/voices", bytes.NewBufferString(`{"title":"証跡エクスポート","summary":"監査レポートを出したい"}`))
	vcReq.Header.Set("Content-Type", "application/json")
	vcRec := httptest.NewRecorder()
	mux.ServeHTTP(vcRec, vcReq)
	if vcRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 recording voice, got %d: %s", vcRec.Code, vcRec.Body.String())
	}

	// 4. Run product value diagnosis
	diagReq := httptest.NewRequest(http.MethodPost, "/api/discovery/diagnosis/run", nil)
	diagReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	diagRec := httptest.NewRecorder()
	mux.ServeHTTP(diagRec, diagReq)
	if diagRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 running diagnosis, got %d: %s", diagRec.Code, diagRec.Body.String())
	}
	var rep discovery.ParsedDiagnosisReport
	_ = json.Unmarshal(diagRec.Body.Bytes(), &rep)
	if len(rep.Gaps) == 0 || rep.Report.SignalCount != 1 || rep.Report.VoiceCount != 1 {
		t.Fatalf("unexpected diagnosis report: %+v", rep)
	}
}
