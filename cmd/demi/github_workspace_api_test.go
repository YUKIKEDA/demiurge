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

	srv := &Server{Store: st, GHToken: "ghp_test", GHWorkspace: stub}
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
	relRec := httptest.NewRecorder()
	mux.ServeHTTP(relRec, relReq)
	if relRec.Code != http.StatusCreated || !stub.lastDraft {
		t.Fatalf("expected 201 and default draft=true, got %d draft=%v", relRec.Code, stub.lastDraft)
	}
}
