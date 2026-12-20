package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"demiurge/internal/db"
	"demiurge/internal/github"
	"demiurge/internal/verify"
)

type delayedWorkspaceGH struct {
	delay time.Duration
}

func (d *delayedWorkspaceGH) ListIssues(_ context.Context, _, _, _, _ string) ([]github.IssueInfo, error) {
	time.Sleep(d.delay)
	return []github.IssueInfo{{Number: 1, Title: "[SPEC-001] Fast overview", State: "open", LinkedKeys: []string{"SPEC-001"}}}, nil
}

func (d *delayedWorkspaceGH) CreateIssueFull(_ context.Context, _, _ string, in github.IssueCreateInput) (github.IssueInfo, error) {
	return github.IssueInfo{Number: 2, Title: in.Title, State: "open"}, nil
}

func (d *delayedWorkspaceGH) UpdateIssue(_ context.Context, _, _ string, number int, _ github.IssueUpdateInput) (github.IssueInfo, error) {
	return github.IssueInfo{Number: number, State: "open"}, nil
}

func (d *delayedWorkspaceGH) ListMilestones(_ context.Context, _, _, _ string) ([]github.MilestoneInfo, error) {
	time.Sleep(d.delay)
	return []github.MilestoneInfo{{Number: 1, Title: "v1.0", State: "open"}}, nil
}

func (d *delayedWorkspaceGH) CreateMilestone(_ context.Context, _, _ string, in github.MilestoneInput) (github.MilestoneInfo, error) {
	return github.MilestoneInfo{Number: 1, Title: in.Title, State: "open"}, nil
}

func (d *delayedWorkspaceGH) UpdateMilestone(_ context.Context, _, _ string, number int, in github.MilestoneInput) (github.MilestoneInfo, error) {
	return github.MilestoneInfo{Number: number, Title: in.Title, State: in.State}, nil
}

func (d *delayedWorkspaceGH) DeleteMilestone(_ context.Context, _, _ string, _ int) error {
	return nil
}

func (d *delayedWorkspaceGH) ListReleases(_ context.Context, _, _ string) ([]github.ReleaseInfo, error) {
	time.Sleep(d.delay)
	return []github.ReleaseInfo{}, nil
}

func (d *delayedWorkspaceGH) CreateRelease(_ context.Context, _, _ string, in github.ReleaseCreateInput) (github.ReleaseInfo, error) {
	return github.ReleaseInfo{ID: 1, TagName: in.TagName}, nil
}

func (d *delayedWorkspaceGH) ListProjectsV2(_ context.Context, _, _ string) ([]github.ProjectV2Info, error) {
	time.Sleep(d.delay)
	return []github.ProjectV2Info{}, nil
}

func (d *delayedWorkspaceGH) AddIssueToProjectV2(_ context.Context, _, _ string) (string, error) {
	return "PVTI_1", nil
}

func (d *delayedWorkspaceGH) UpdateProjectV2ItemStatus(_ context.Context, _, _, _, _ string) error {
	return nil
}

func (d *delayedWorkspaceGH) DeleteProjectV2Item(_ context.Context, _, _ string) error {
	return nil
}

// @relation(SPEC-010)
// @relation(SPEC-021)
func TestAssuranceETagAndParallelGitHubWorkspaceOverview(t *testing.T) {
	ctx := context.Background()
	st, err := db.Open(filepath.Join(t.TempDir(), "perf_api.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	if _, repoErr := st.UpsertGitHubRepo(ctx, "acme", "demi", "main", ""); repoErr != nil {
		t.Fatal(repoErr)
	}
	earsBody := "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** API を呼んだとき\n- **対象:** サーバー\n- **事後条件:** 高速に応答する"
	if _, itemErr := st.CreateItem(ctx, db.Item{
		Key: "SPEC-001", ItemType: "spec", Title: "高速応答仕様", BodyMD: earsBody, Status: "approved", Component: "verify",
	}); itemErr != nil {
		t.Fatal(itemErr)
	}

	eng := verify.NewAssuranceEngine(st, t.TempDir(), t.TempDir())
	srv := &Server{
		Store:       st,
		Assurance:   eng,
		GHToken:     "ghp_test",
		GHWorkspace: &delayedWorkspaceGH{delay: 70 * time.Millisecond},
		Admin:       NewAdminAuth("admin-tok", "127.0.0.1:8080"),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. GET /api/assurance returns weak ETag and 304 Not Modified on If-None-Match.
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/assurance", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec1.Code)
	}
	etag := rec1.Header().Get("ETag")
	if !strings.HasPrefix(etag, `W/"`) {
		t.Fatalf("expected weak ETag header, got %q", etag)
	}

	req304 := httptest.NewRequest(http.MethodGet, "/api/assurance", nil)
	req304.Header.Set("If-None-Match", `W/"stale000000000000", `+etag)
	rec304 := httptest.NewRecorder()
	mux.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("expected 304 with empty body, got code=%d len=%d", rec304.Code, rec304.Body.Len())
	}

	// Mutating DB must yield 200 OK with a different ETag.
	if _, uErr := st.UpdateItem(ctx, "SPEC-001", "高速応答仕様 v2", earsBody, "approved", "verify", 2, "tester", "v2"); uErr != nil {
		t.Fatal(uErr)
	}
	reqAfter := httptest.NewRequest(http.MethodGet, "/api/assurance", nil)
	reqAfter.Header.Set("If-None-Match", etag)
	recAfter := httptest.NewRecorder()
	mux.ServeHTTP(recAfter, reqAfter)
	if recAfter.Code != http.StatusOK || recAfter.Header().Get("ETag") == etag {
		t.Fatalf("expected 200 and rotated ETag after DB mutation, got code=%d etag=%q", recAfter.Code, recAfter.Header().Get("ETag"))
	}

	// 2. GET /api/github/workspace/overview executes 4 GitHub calls concurrently (< 210ms instead of >= 280ms sequential).
	start := time.Now()
	recOV := httptest.NewRecorder()
	mux.ServeHTTP(recOV, httptest.NewRequest(http.MethodGet, "/api/github/workspace/overview", nil))
	elapsed := time.Since(start)
	if recOV.Code != http.StatusOK {
		t.Fatalf("overview status=%d body=%s", recOV.Code, recOV.Body.String())
	}
	if elapsed >= 250*time.Millisecond {
		t.Fatalf("expected concurrent GitHub fetches (<250ms for 4x70ms delays), took %v", elapsed)
	}
}
