package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"demiurge/internal/db"
	"demiurge/internal/github"
)

type stubWorkspaceGH struct {
	issues     []github.IssueInfo
	milestones []github.MilestoneInfo
	releases   []github.ReleaseInfo
	projects   []github.ProjectV2Info
	projErr    error
	lastDraft  bool
}

func (s *stubWorkspaceGH) ListIssues(_ context.Context, _, _, _, _ string) ([]github.IssueInfo, error) {
	return s.issues, nil
}
func (s *stubWorkspaceGH) CreateIssueFull(_ context.Context, _, _ string, in github.IssueCreateInput) (github.IssueInfo, error) {
	iss := github.IssueInfo{
		Number:     len(s.issues) + 100,
		NodeID:     "I_NEW",
		Title:      in.Title,
		Body:       in.Body,
		State:      "open",
		Labels:     in.Labels,
		LinkedKeys: github.ExtractSpecKeys(in.Title, in.Body),
	}
	s.issues = append(s.issues, iss)
	return iss, nil
}
func (s *stubWorkspaceGH) UpdateIssue(_ context.Context, _, _ string, number int, in github.IssueUpdateInput) (github.IssueInfo, error) {
	for i := range s.issues {
		if s.issues[i].Number == number {
			if in.Title != nil {
				s.issues[i].Title = *in.Title
			}
			if in.State != nil {
				s.issues[i].State = *in.State
			}
			if in.StateReason != nil {
				s.issues[i].StateReason = *in.StateReason
			}
			return s.issues[i], nil
		}
	}
	return github.IssueInfo{Number: number, State: "closed"}, nil
}
func (s *stubWorkspaceGH) ListMilestones(_ context.Context, _, _, _ string) ([]github.MilestoneInfo, error) {
	return s.milestones, nil
}
func (s *stubWorkspaceGH) CreateMilestone(_ context.Context, _, _ string, in github.MilestoneInput) (github.MilestoneInfo, error) {
	mode := "scope_boxed"
	var due *time.Time
	if in.DueOn != nil && *in.DueOn != "" {
		t, _ := time.Parse("2006-01-02", *in.DueOn)
		due = &t
		mode = "time_boxed"
	}
	m := github.MilestoneInfo{Number: len(s.milestones) + 1, Title: in.Title, Description: in.Description, State: "open", DueOn: due, PlanningMode: mode}
	s.milestones = append(s.milestones, m)
	return m, nil
}
func (s *stubWorkspaceGH) UpdateMilestone(_ context.Context, _, _ string, number int, in github.MilestoneInput) (github.MilestoneInfo, error) {
	return github.MilestoneInfo{Number: number, Title: in.Title, State: in.State, PlanningMode: "scope_boxed"}, nil
}
func (s *stubWorkspaceGH) DeleteMilestone(_ context.Context, _, _ string, _ int) error { return nil }
func (s *stubWorkspaceGH) ListReleases(_ context.Context, _, _ string) ([]github.ReleaseInfo, error) {
	return s.releases, nil
}
func (s *stubWorkspaceGH) CreateRelease(_ context.Context, _, _ string, in github.ReleaseCreateInput) (github.ReleaseInfo, error) {
	s.lastDraft = in.Draft
	r := github.ReleaseInfo{ID: 1, TagName: in.TagName, Name: in.Name, Body: in.Body, Draft: in.Draft, HTMLURL: "https://github.com/acme/demi/releases/tag/" + in.TagName}
	s.releases = append(s.releases, r)
	return r, nil
}
func (s *stubWorkspaceGH) ListProjectsV2(_ context.Context, _, _ string) ([]github.ProjectV2Info, error) {
	if s.projErr != nil {
		return nil, s.projErr
	}
	return s.projects, nil
}
func (s *stubWorkspaceGH) AddIssueToProjectV2(_ context.Context, _, _ string) (string, error) {
	return "PVTI_1", nil
}
func (s *stubWorkspaceGH) UpdateProjectV2ItemStatus(_ context.Context, _, _, _, _ string) error {
	return nil
}
func (s *stubWorkspaceGH) DeleteProjectV2Item(_ context.Context, _, _ string) error { return nil }

// @relation(SPEC-021)
// @relation(SPEC-022)
func TestGitHubWorkspaceAPIOverviewReadinessAndReleaseDraft(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	repoRec, _ := st.UpsertGitHubRepo(ctx, "acme", "demi", "main", "")
	res, _ := st.DB.ExecContext(ctx, `INSERT INTO github_pull_requests (repo_id, pr_number, title, body, html_url, state, head_sha, ci_status, updated_at_gh, synced_at) VALUES (?, 1, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, repoRec.ID, "PR1", "", "https://github.com/acme/demi/pull/1", "open", "abc123", "success")
	prID, _ := res.LastInsertId()
	_, _ = st.CreateItem(ctx, db.Item{Key: "STORY-001", ItemType: "story", Title: "品質保証フロー", Status: "approved", Component: "verify"})
	spec21, _ := st.CreateItem(ctx, db.Item{Key: "SPEC-021", ItemType: "spec", Title: "Issue連携", Status: "approved", Component: "ops"})
	_, _ = st.SaveConsistencyCheck(ctx, db.ConsistencyCheck{ItemID: spec21.ID, PRID: prID, CheckedSHA: "abc123", Verdict: "consistent", Summary: "OK", DetailsJSON: `{}`})

	due := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	stub := &stubWorkspaceGH{
		issues: []github.IssueInfo{
			{
				Number:     42,
				NodeID:     "I_42",
				Title:      "[SPEC-021] Issue CRUD",
				Body:       "STORY-001 向け",
				State:      "closed",
				Milestone:  &github.MilestoneRef{Number: 1, Title: "v1.0", State: "open", DueOn: &due},
				LinkedKeys: []string{"SPEC-021", "STORY-001"},
			},
		},
		milestones: []github.MilestoneInfo{
			{Number: 1, Title: "v1.0", State: "open", DueOn: &due, PlanningMode: "time_boxed", OpenIssues: 1, ClosedIssues: 1},
		},
		projErr: github.ErrProjectScopeMissing,
	}

	srv := &Server{Store: st, GHToken: "ghp_test", GHWorkspace: stub, Admin: NewAdminAuth("test-admin-token", "127.0.0.1:8080")}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/github/workspace/overview", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview status=%d body=%s", rec.Code, rec.Body.String())
	}
	var ov GitHubWorkspaceOverview
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if !ov.Configured || ov.ProjectsAvailable || !strings.Contains(ov.ProjectsReason, "Projects v2") {
		t.Fatalf("expected configured=true and graceful projects degradation, got %+v", ov)
	}
	if len(ov.Readiness) != 1 || ov.Readiness[0].SpecPassPct != 100 || ov.Readiness[0].IssueCompletionPct != 50 {
		t.Fatalf("unexpected readiness: %+v", ov.Readiness)
	}

	previewReq := httptest.NewRequest(http.MethodPost, "/api/github/releases/notes-preview", bytes.NewBufferString(`{"milestone_number":1,"tag_name":"v1.0.0"}`))
	previewRec := httptest.NewRecorder()
	mux.ServeHTTP(previewRec, previewReq)
	if previewRec.Code != http.StatusOK || !strings.Contains(previewRec.Body.String(), "SPEC-021") || !strings.Contains(previewRec.Body.String(), "整合済") {
		t.Fatalf("unexpected notes preview: %d %s", previewRec.Code, previewRec.Body.String())
	}

	relReq := httptest.NewRequest(http.MethodPost, "/api/github/releases", bytes.NewBufferString(`{"tag_name":"v1.0.0","body":"# v1.0.0"}`))
	relReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	relRec := httptest.NewRecorder()
	mux.ServeHTTP(relRec, relReq)
	if relRec.Code != http.StatusCreated || !stub.lastDraft {
		t.Fatalf("expected 201 and default draft=true, got %d draft=%v", relRec.Code, stub.lastDraft)
	}
}

func TestGitHubMockModeToggleAndMatrixOverlay(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()
	_, _ = st.CreateItem(ctx, db.Item{Key: "SPEC-021", ItemType: "spec", Title: "Issue連携", Status: "approved", Component: "ops"})
	_, _ = st.CreateItem(ctx, db.Item{Key: "SPEC-015", ItemType: "spec", Title: "同期検証", Status: "approved", Component: "verify"})

	srv := &Server{Store: st, Admin: NewAdminAuth("test-admin-token", "127.0.0.1:8080")}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Default: mock mode is OFF and GitHub is unconfigured
	ovOffRec := httptest.NewRecorder()
	mux.ServeHTTP(ovOffRec, httptest.NewRequest(http.MethodGet, "/api/github/workspace/overview", nil))
	var ovOff GitHubWorkspaceOverview
	_ = json.Unmarshal(ovOffRec.Body.Bytes(), &ovOff)
	if ovOff.Configured || ovOff.MockMode {
		t.Fatalf("expected unconfigured & mock_mode=false by default, got %+v", ovOff)
	}

	// 2. Toggle mock mode ON via POST /api/github/mock
	onRec := httptest.NewRecorder()
	onReq := httptest.NewRequest(http.MethodPost, "/api/github/mock", bytes.NewBufferString(`{"enabled":true}`))
	onReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(onRec, onReq)
	if onRec.Code != http.StatusOK {
		t.Fatalf("enable mock status=%d body=%s", onRec.Code, onRec.Body.String())
	}

	// 3. Health reports github_mock_mode=true & github_configured=true
	hRec := httptest.NewRecorder()
	mux.ServeHTTP(hRec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if !strings.Contains(hRec.Body.String(), `"github_mock_mode":true`) || !strings.Contains(hRec.Body.String(), `"github_configured":true`) {
		t.Fatalf("unexpected health in mock mode: %s", hRec.Body.String())
	}

	// 4. Overview returns seeded issues, projects, milestones, releases
	ovOnRec := httptest.NewRecorder()
	mux.ServeHTTP(ovOnRec, httptest.NewRequest(http.MethodGet, "/api/github/workspace/overview", nil))
	var ovOn GitHubWorkspaceOverview
	_ = json.Unmarshal(ovOnRec.Body.Bytes(), &ovOn)
	if !ovOn.Configured || !ovOn.MockMode || !ovOn.ProjectsAvailable || len(ovOn.Issues) < 5 || len(ovOn.Milestones) < 2 {
		t.Fatalf("unexpected mock overview: configured=%v mock=%v proj=%v issues=%d ms=%d", ovOn.Configured, ovOn.MockMode, ovOn.ProjectsAvailable, len(ovOn.Issues), len(ovOn.Milestones))
	}

	// 5. Create an issue in mock mode, then reset and verify count returns to seed
	seedCount := len(ovOn.Issues)
	createRec := httptest.NewRecorder()
	createReq := httptest.NewRequest(http.MethodPost, "/api/github/issues", bytes.NewBufferString(`{"title":"[SPEC-021] モック新規タスク","body":"テスト"}`))
	createReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create mock issue status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	resetRec := httptest.NewRecorder()
	resetReq := httptest.NewRequest(http.MethodPost, "/api/github/mock", bytes.NewBufferString(`{"enabled":true,"reset":true}`))
	resetReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(resetRec, resetReq)
	if resetRec.Code != http.StatusOK {
		t.Fatalf("reset mock status=%d", resetRec.Code)
	}
	ovResetRec := httptest.NewRecorder()
	mux.ServeHTTP(ovResetRec, httptest.NewRequest(http.MethodGet, "/api/github/workspace/overview", nil))
	var ovReset GitHubWorkspaceOverview
	_ = json.Unmarshal(ovResetRec.Body.Bytes(), &ovReset)
	if len(ovReset.Issues) != seedCount {
		t.Fatalf("expected issue count %d after reset, got %d", seedCount, len(ovReset.Issues))
	}

	// 6. Matrix overlays mock PR #42 on SPEC-021 and PR #43 warning on SPEC-015
	matRec := httptest.NewRecorder()
	mux.ServeHTTP(matRec, httptest.NewRequest(http.MethodGet, "/api/matrix", nil))
	matBody := matRec.Body.String()
	if !strings.Contains(matBody, `"pr_number":42`) || !strings.Contains(matBody, `"pr_number":43`) {
		t.Fatalf("expected mock PR #42 and #43 in matrix, got %s", matBody)
	}

	// 7. Turn mock mode OFF and verify clean return
	offRec := httptest.NewRecorder()
	offReq := httptest.NewRequest(http.MethodPost, "/api/github/mock", bytes.NewBufferString(`{"enabled":false}`))
	offReq.Header.Set("X-Demi-Admin-Token", "test-admin-token")
	mux.ServeHTTP(offRec, offReq)
	if offRec.Code != http.StatusOK {
		t.Fatalf("disable mock status=%d", offRec.Code)
	}
	ovAfterRec := httptest.NewRecorder()
	mux.ServeHTTP(ovAfterRec, httptest.NewRequest(http.MethodGet, "/api/github/workspace/overview", nil))
	var ovAfter GitHubWorkspaceOverview
	_ = json.Unmarshal(ovAfterRec.Body.Bytes(), &ovAfter)
	if ovAfter.Configured || ovAfter.MockMode {
		t.Fatalf("expected unconfigured after disabling mock, got %+v", ovAfter)
	}
}

// @relation(SPEC-008)
// @relation(SPEC-010)
// @relation(SPEC-014)
// @relation(SPEC-022)
func TestExportEvidencePackAPI(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	story, err := st.CreateItem(ctx, db.Item{
		Key: "STORY-010", ItemType: "story", Title: "リリース品質証明書", BodyMD: "品質証明書を出力したい", Status: "approved", Component: "verify",
	})
	if err != nil {
		t.Fatal(err)
	}
	reqItem, err := st.CreateItem(ctx, db.Item{
		Key: "REQ-010", ItemType: "req", Title: "Evidence Pack API", BodyMD: "HTML/MD/JSON 出力", Status: "approved", Component: "verify",
	})
	if err != nil {
		t.Fatal(err)
	}
	specBody := `## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件**: クライアントが GET /api/evidence-pack を呼び出したとき
- **対象**: Demiurge API サーバー
- **事後条件**: 自己完結 HTML・Markdown・JSON のいずれかを返却する`
	specItem, err := st.CreateItem(ctx, db.Item{
		Key: "SPEC-022", ItemType: "spec", Title: "リリース証明書出力", BodyMD: specBody, Status: "approved", Component: "ops",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.CreateLink(ctx, reqItem.ID, story.ID, "derives_from", "test")
	_ = st.CreateLink(ctx, specItem.ID, reqItem.ID, "derives_from", "test")

	srv := &Server{
		Store:    st,
		SpecsDir: t.TempDir(),
		RepoRoot: t.TempDir(),
		Admin:    NewAdminAuth("test-admin-token", "127.0.0.1:8080"),
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. HTML export with download header
	htmlRec := httptest.NewRecorder()
	mux.ServeHTTP(htmlRec, httptest.NewRequest(http.MethodGet, "/api/evidence-pack?format=html&download=1", nil))
	if htmlRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for html, got %d: %s", htmlRec.Code, htmlRec.Body.String())
	}
	if !strings.Contains(htmlRec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("expected text/html content-type, got %q", htmlRec.Header().Get("Content-Type"))
	}
	if !strings.Contains(htmlRec.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("expected attachment header, got %q", htmlRec.Header().Get("Content-Disposition"))
	}
	htmlBody := htmlRec.Body.String()
	if !strings.Contains(htmlBody, "<!DOCTYPE html>") || !strings.Contains(htmlBody, "SPEC-022") {
		t.Fatalf("HTML response missing expected content")
	}

	// 2. Markdown export
	mdRec := httptest.NewRecorder()
	mux.ServeHTTP(mdRec, httptest.NewRequest(http.MethodGet, "/api/evidence-pack?format=markdown", nil))
	if mdRec.Code != http.StatusOK || !strings.Contains(mdRec.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("unexpected markdown response: status=%d ct=%q", mdRec.Code, mdRec.Header().Get("Content-Type"))
	}
	if !strings.Contains(mdRec.Body.String(), "SPEC-022") {
		t.Fatalf("markdown response missing SPEC-022")
	}

	// 3. JSON export
	jsonRec := httptest.NewRecorder()
	mux.ServeHTTP(jsonRec, httptest.NewRequest(http.MethodGet, "/api/evidence-pack?format=json", nil))
	if jsonRec.Code != http.StatusOK || !strings.Contains(jsonRec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unexpected json response: status=%d ct=%q", jsonRec.Code, jsonRec.Header().Get("Content-Type"))
	}
	var parsed map[string]any
	if err := json.Unmarshal(jsonRec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if parsed["schema_version"] != "1.0" {
		t.Fatalf("unexpected schema_version: %v", parsed["schema_version"])
	}

	// 4. Invalid format returns 400
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, "/api/evidence-pack?format=xml", nil))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid format, got %d", badRec.Code)
	}
}
