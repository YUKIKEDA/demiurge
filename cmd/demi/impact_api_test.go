package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/verify"
)

// @relation(SPEC-002)
func TestItemImpactAPI_DownstreamCycleSafeEvidencePRAndIssues(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	specsDir := filepath.Join(tmp, "specs")
	store, err := db.Open(filepath.Join(tmp, "impact.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()

	// Build STORY-001 <- REQ-001 <- SPEC-001 -> ADR-001 (decided_by)
	story, err := store.CreateItem(ctx, db.Item{ItemType: "story", Title: "ユーザーストーリー", Status: "approved", Component: "ui", CreatedBy: "tester"})
	if err != nil {
		t.Fatal(err)
	}
	req, err := store.CreateItem(ctx, db.Item{ItemType: "req", Title: "要件1", Status: "approved", Component: "ui", CreatedBy: "tester"})
	if err != nil {
		t.Fatal(err)
	}
	spec, err := store.CreateItem(ctx, db.Item{ItemType: "spec", Title: "仕様1", Status: "approved", Component: "ui", CreatedBy: "tester"})
	if err != nil {
		t.Fatal(err)
	}
	adr, err := store.CreateItem(ctx, db.Item{ItemType: "adr", Title: "設計判断1", Status: "approved", Component: "ui", CreatedBy: "tester"})
	if err != nil {
		t.Fatal(err)
	}

	if linkErr := store.CreateLink(ctx, req.ID, story.ID, "derives_from", "tester"); linkErr != nil {
		t.Fatal(linkErr)
	}
	if linkErr := store.CreateLink(ctx, spec.ID, req.ID, "derives_from", "tester"); linkErr != nil {
		t.Fatal(linkErr)
	}
	if linkErr := store.CreateLink(ctx, spec.ID, adr.ID, "decided_by", "tester"); linkErr != nil {
		t.Fatal(linkErr)
	}
	// Inject a non-derives_from cycle directly into SQLite to verify cycle-safe termination.
	if _, execErr := store.DB.ExecContext(ctx,
		`INSERT INTO item_links (source_id, target_id, link_type, created_by) VALUES (?, ?, 'derives_from', 'tester')`,
		story.ID, spec.ID,
	); execErr != nil {
		t.Fatalf("inject cycle: %v", execErr)
	}

	// Write sample impl + test files with @relation(SPEC-001)
	if mkErr := os.MkdirAll(filepath.Join(tmp, "pkg"), 0o755); mkErr != nil {
		t.Fatal(mkErr)
	}
	if wErr := os.WriteFile(filepath.Join(tmp, "pkg", "impl.go"), []byte("package pkg\n// @relation(SPEC-001)\nfunc DoWork() {}\n"), 0o644); wErr != nil {
		t.Fatal(wErr)
	}
	if wErr := os.WriteFile(filepath.Join(tmp, "pkg", "impl_test.go"), []byte("package pkg\nimport \"testing\"\n// @relation(SPEC-001)\nfunc TestDoWork(t *testing.T) {}\n"), 0o644); wErr != nil {
		t.Fatal(wErr)
	}

	assurance := verify.NewAssuranceEngine(store, specsDir, tmp)
	if scanErr := assurance.ScanStatic(); scanErr != nil {
		t.Fatalf("ScanStatic: %v", scanErr)
	}

	// Link an open Pull Request to SPEC-001
	repoRec, err := store.UpsertGitHubRepo(ctx, "YUKIKEDA", "demiurge", "main", tmp)
	if err != nil {
		t.Fatal(err)
	}
	resPR, err := store.DB.ExecContext(ctx, `
		INSERT INTO github_pull_requests (repo_id, pr_number, title, body, html_url, state, head_sha, ci_status, updated_at_gh, synced_at)
		VALUES (?, 101, 'Implements SPEC-001', 'Implements: SPEC-001', 'https://github.com/YUKIKEDA/demiurge/pull/101', 'open', 'abc123', 'success', ?, ?)`,
		repoRec.ID, time.Now().UTC(), time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}
	prID, _ := resPR.LastInsertId()
	prRec := db.PullRequest{ID: prID}
	if linkErr := store.LinkItemPR(ctx, spec.ID, prRec.ID, "pr_body"); linkErr != nil {
		t.Fatal(linkErr)
	}

	srv := &Server{
		Store:     store,
		AI:        ai.NewDefaultClient(),
		Assurance: assurance,
		Admin:     NewAdminAuth("tok", "127.0.0.1:8080"),
		SpecsDir:  specsDir,
		RepoRoot:  tmp,
	}
	srv.setGitHubMockMode(true, false)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Impact analysis for STORY-001 must safely terminate under cycle and include REQ-001, SPEC-001, impl, test, PR #101, and mock Issues
	httpReq := httptest.NewRequest(http.MethodGet, "/api/items/"+story.Key+"/impact", nil)
	httpRec := httptest.NewRecorder()
	mux.ServeHTTP(httpRec, httpReq)
	if httpRec.Code != http.StatusOK {
		t.Fatalf("GET impact status=%d body=%s", httpRec.Code, httpRec.Body.String())
	}
	var resp ItemImpactResponse
	if decErr := json.Unmarshal(httpRec.Body.Bytes(), &resp); decErr != nil {
		t.Fatalf("decode impact resp: %v", decErr)
	}
	if resp.Root.Key != story.Key {
		t.Fatalf("expected root %s, got %s", story.Key, resp.Root.Key)
	}
	if len(resp.DownstreamItems) != 2 {
		t.Fatalf("expected 2 downstream items (REQ-001, SPEC-001), got %d: %+v", len(resp.DownstreamItems), resp.DownstreamItems)
	}
	if len(resp.Implementations) != 1 || len(resp.Tests) != 1 {
		t.Fatalf("expected 1 impl & 1 test evidence, got impl=%d test=%d", len(resp.Implementations), len(resp.Tests))
	}
	if len(resp.PullRequests) != 1 || resp.PullRequests[0].PRNumber != 101 || resp.Summary.OpenPRs != 1 {
		t.Fatalf("expected linked open PR #101, got %+v", resp.PullRequests)
	}

	// 2. Impact analysis for ADR-001 must find SPEC-001 via decided_by
	adrReq := httptest.NewRequest(http.MethodGet, "/api/items/"+adr.Key+"/impact", nil)
	adrRec := httptest.NewRecorder()
	mux.ServeHTTP(adrRec, adrReq)
	if adrRec.Code != http.StatusOK {
		t.Fatalf("GET ADR impact status=%d body=%s", adrRec.Code, adrRec.Body.String())
	}
	var adrResp ItemImpactResponse
	if decErr := json.Unmarshal(adrRec.Body.Bytes(), &adrResp); decErr != nil {
		t.Fatal(decErr)
	}
	if len(adrResp.DownstreamItems) == 0 || adrResp.DownstreamItems[0].Item.Key != spec.Key {
		t.Fatalf("expected ADR downstream to include SPEC-001, got %+v", adrResp.DownstreamItems)
	}

	// 3. Unknown key returns 404
	nfReq := httptest.NewRequest(http.MethodGet, "/api/items/SPEC-999/impact", nil)
	nfRec := httptest.NewRecorder()
	mux.ServeHTTP(nfRec, nfReq)
	if nfRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown key, got %d", nfRec.Code)
	}
}
