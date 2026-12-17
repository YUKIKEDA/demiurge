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

	"demiurge/internal/db"
	"demiurge/internal/verify"
)

func TestStrategyAPI_ProductEditThemesProgressAndGitOpsSync(t *testing.T) {
	ctx := context.Background()
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	specsDir := t.TempDir()
	for _, sub := range []string{"story", "req", "spec", "strategy"} {
		if mkErr := os.MkdirAll(filepath.Join(specsDir, sub), 0o755); mkErr != nil {
			t.Fatalf("MkdirAll: %v", mkErr)
		}
	}
	_, err = verify.SaveProductCharter(specsDir, verify.ProductCharter{
		Name:       "Demiurge",
		Tagline:    "QA Platform",
		Version:    "1.0.0",
		Purpose:    "品質保証を自動化する",
		Personas:   []verify.ProductPersona{{Role: "PO", Goal: "整合性を把握する"}},
		Principles: []string{"Single Binary"},
		NonGoals:   []string{"No generic Kanban"},
		BodyMD:     "## Mission\n初期ミッション",
	})
	if err != nil {
		t.Fatalf("SaveProductCharter: %v", err)
	}
	if err = os.WriteFile(filepath.Join(specsDir, "story", "STORY-001.md"), []byte(`---
key: STORY-001
item_type: story
title: 品質監査ストーリー
component: verify
priority: 1
status: approved
---
ストーリー
`), 0o644); err != nil {
		t.Fatalf("write STORY-001: %v", err)
	}
	if err = os.WriteFile(filepath.Join(specsDir, "req", "REQ-001.md"), []byte(`---
key: REQ-001
item_type: req
title: 品質要件
component: verify
priority: 1
status: approved
links:
  - target: STORY-001
    type: derives_from
---
要件
`), 0o644); err != nil {
		t.Fatalf("write REQ-001: %v", err)
	}
	if err = os.WriteFile(filepath.Join(specsDir, "spec", "SPEC-001.md"), []byte(`---
key: SPEC-001
item_type: spec
title: 構造検証仕様
component: verify
priority: 1
status: approved
links:
  - target: REQ-001
    type: derives_from
---
## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** ユーザーが品質監査を実行したとき
- **対象:** 検証エンジン
- **事後条件:** 構造検証結果を返却する
`), 0o644); err != nil {
		t.Fatalf("write SPEC-001: %v", err)
	}

	if _, err = verify.BootstrapFromDir(ctx, st, specsDir); err != nil {
		t.Fatalf("BootstrapFromDir: %v", err)
	}
	assurance := verify.NewAssuranceEngine(st, specsDir, t.TempDir())
	if err = assurance.ScanStatic(); err != nil {
		t.Fatalf("ScanStatic: %v", err)
	}

	srv := &Server{
		Store:     st,
		Assurance: assurance,
		SpecsDir:  specsDir,
		Admin:     NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Diff + Update product.md
	updatedCharter := verify.ProductCharter{
		Name:       "Demiurge",
		Tagline:    "Mechanical QA Platform",
		Version:    "1.1.0",
		Purpose:    "戦略からテストまでを接続する",
		Personas:   []verify.ProductPersona{{Role: "PO", Goal: "戦略KPIを追跡する"}},
		Principles: []string{"Single Binary"},
		NonGoals:   []string{"No generic Kanban"},
		BodyMD:     "## Mission\n更新後ミッション",
	}
	chBody, _ := json.Marshal(updatedCharter)

	reqDiff := httptest.NewRequest(http.MethodPost, "/api/strategy/product/diff", bytes.NewReader(chBody))
	recDiff := httptest.NewRecorder()
	mux.ServeHTTP(recDiff, reqDiff)
	if recDiff.Code != http.StatusOK {
		t.Fatalf("POST /api/strategy/product/diff status=%d body=%s", recDiff.Code, recDiff.Body.String())
	}
	var diffResp verify.ProductCharterDiff
	if err = json.Unmarshal(recDiff.Body.Bytes(), &diffResp); err != nil || !diffResp.HasChanges {
		t.Fatalf("expected has_changes=true, err=%v resp=%+v", err, diffResp)
	}

	reqPutAnon := httptest.NewRequest(http.MethodPut, "/api/strategy/product", bytes.NewReader(chBody))
	recPutAnon := httptest.NewRecorder()
	mux.ServeHTTP(recPutAnon, reqPutAnon)
	if recPutAnon.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthenticated PUT /api/strategy/product, got %d", recPutAnon.Code)
	}

	reqPut := httptest.NewRequest(http.MethodPut, "/api/strategy/product", bytes.NewReader(chBody))
	reqPut.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	recPut := httptest.NewRecorder()
	mux.ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusOK {
		t.Fatalf("PUT /api/strategy/product status=%d body=%s", recPut.Code, recPut.Body.String())
	}
	rawDisk, err := os.ReadFile(filepath.Join(specsDir, "product.md"))
	if err != nil || !strings.Contains(string(rawDisk), "更新後ミッション") {
		t.Fatalf("expected product.md updated on disk, err=%v", err)
	}

	// 2. Guardrail: reject strategy theme without target_persona / KPI
	reqBad := httptest.NewRequest(http.MethodPost, "/api/strategy/themes", strings.NewReader(`{"title":"Only title"}`))
	recBad := httptest.NewRecorder()
	reqBad.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid strategy theme, got %d", recBad.Code)
	}

	// 3. Create valid strategy theme linked to STORY-001
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/strategy/themes", strings.NewReader(`{
		"title": "品質保証スコア向上",
		"objective": "全仕様のEARS準拠を達成する",
		"target_persona": "PO",
		"kpi_name": "EARS準拠率",
		"kpi_target": "100",
		"kpi_current": "80",
		"kpi_unit": "%",
		"priority_score": 90,
		"timeframe": "2026-Q4",
		"linked_stories": ["STORY-001"]
	}`))
	recCreate := httptest.NewRecorder()
	reqCreate.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("POST /api/strategy/themes status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}

	// 4. List themes and verify aggregated downstream STORY -> REQ -> SPEC progress
	reqList := httptest.NewRequest(http.MethodGet, "/api/strategy/themes", nil)
	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("GET /api/strategy/themes status=%d body=%s", recList.Code, recList.Body.String())
	}
	var listResp struct {
		Themes []verify.StrategyThemeWithProgress `json:"themes"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(listResp.Themes) != 1 || listResp.Themes[0].Progress.SpecCount != 1 || listResp.Themes[0].Progress.EARSCompliancePct != 100 {
		t.Fatalf("unexpected theme progress: %+v", listResp.Themes)
	}

	// 5. GitOps export -> diff in_sync
	reqExp := httptest.NewRequest(http.MethodPost, "/api/strategy/sync/export", nil)
	recExp := httptest.NewRecorder()
	reqExp.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusOK {
		t.Fatalf("POST /api/strategy/sync/export status=%d body=%s", recExp.Code, recExp.Body.String())
	}
	reqSyncDiff := httptest.NewRequest(http.MethodGet, "/api/strategy/sync/diff", nil)
	recSyncDiff := httptest.NewRecorder()
	mux.ServeHTTP(recSyncDiff, reqSyncDiff)
	if recSyncDiff.Code != http.StatusOK || !strings.Contains(recSyncDiff.Body.String(), `"in_sync"`) {
		t.Fatalf("GET /api/strategy/sync/diff status=%d body=%s", recSyncDiff.Code, recSyncDiff.Body.String())
	}
}
