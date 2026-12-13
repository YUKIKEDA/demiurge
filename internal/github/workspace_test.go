package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// @relation(SPEC-021)
// @relation(SPEC-022)
func TestRESTClientWorkspaceCRUDAndProjectsV2(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/demi/issues":
			_, _ = w.Write([]byte(`[
				{"number":10,"node_id":"I_10","title":"[SPEC-021] Issue一覧実装","body":"関連: STORY-001","state":"open","html_url":"https://github.com/acme/demi/issues/10","labels":[{"name":"ops"}],"assignees":[{"login":"alice"}],"milestone":{"number":1,"title":"v1.0","state":"open"}},
				{"number":11,"node_id":"PR_11","title":"PR should be filtered","state":"open","pull_request":{"url":"https://api.github.com/repos/acme/demi/pulls/11"}}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/demi/issues":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"number":12,"node_id":"I_12","title":"[SPEC-022] リリース作成","body":"","state":"open","html_url":"https://github.com/acme/demi/issues/12"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/demi/issues/12":
			_, _ = w.Write([]byte(`{"number":12,"node_id":"I_12","title":"[SPEC-022] リリース作成","state":"closed","state_reason":"completed","html_url":"https://github.com/acme/demi/issues/12"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/demi/milestones":
			_, _ = w.Write([]byte(`[
				{"number":1,"title":"v1.0","description":"計画線先行","state":"open","due_on":"2026-06-30T00:00:00Z","open_issues":2,"closed_issues":3,"html_url":"https://github.com/acme/demi/milestone/1"},
				{"number":2,"title":"認証刷新","description":"機能先行","state":"open","due_on":null,"open_issues":1,"closed_issues":0,"html_url":"https://github.com/acme/demi/milestone/2"}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/demi/milestones":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"number":3,"title":"v1.1","state":"open","due_on":"2026-07-15T00:00:00Z","html_url":"https://github.com/acme/demi/milestone/3"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/acme/demi/milestones/3":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/demi/releases":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":99,"tag_name":"v1.0.0","name":"v1.0.0","draft":true,"html_url":"https://github.com/acme/demi/releases/tag/v1.0.0"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/graphql":
			var req gqlRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Variables["projectId"] == "PVT_1" && req.Variables["contentId"] != nil {
				_, _ = w.Write([]byte(`{"data":{"addProjectV2ItemById":{"item":{"id":"PVTI_99"}}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"repository":{"projectsV2":{"nodes":[{"id":"PVT_1","number":1,"title":"Roadmap","url":"https://github.com/orgs/acme/projects/1","field":{"id":"F_ST","options":[{"id":"OPT_TODO","name":"Todo"},{"id":"OPT_DONE","name":"Done"}]},"items":{"nodes":[{"id":"PVTI_1","fieldValueByName":{"optionId":"OPT_TODO","name":"Todo"},"content":{"__typename":"Issue","number":10,"title":"[SPEC-021] Issue一覧実装","state":"OPEN","url":"https://github.com/acme/demi/issues/10","repository":{"name":"demi","owner":{"login":"acme"}}}}]}}]}}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cl := &RESTClient{BaseURL: srv.URL, Token: "ghp_test"}
	ctx := context.Background()

	issues, err := cl.ListIssues(ctx, "acme", "demi", "all", "")
	if err != nil {
		t.Fatalf("ListIssues failed: %v", err)
	}
	if len(issues) != 1 || issues[0].Number != 10 {
		t.Fatalf("expected 1 pure issue (PR excluded), got %+v", issues)
	}
	if len(issues[0].LinkedKeys) != 2 {
		t.Fatalf("expected SPEC-021 and STORY-001 extracted, got %v", issues[0].LinkedKeys)
	}

	created, err := cl.CreateIssueFull(ctx, "acme", "demi", IssueCreateInput{Title: "[SPEC-022] リリース作成"})
	if err != nil || created.Number != 12 {
		t.Fatalf("CreateIssueFull failed: %v %+v", err, created)
	}
	closedState := "closed"
	closedReason := "completed"
	updated, err := cl.UpdateIssue(ctx, "acme", "demi", 12, IssueUpdateInput{State: &closedState, StateReason: &closedReason})
	if err != nil || updated.State != "closed" {
		t.Fatalf("UpdateIssue failed: %v %+v", err, updated)
	}

	ms, err := cl.ListMilestones(ctx, "acme", "demi", "all")
	if err != nil || len(ms) != 2 {
		t.Fatalf("ListMilestones failed: %v %+v", err, ms)
	}
	if ms[0].PlanningMode != "time_boxed" || ms[1].PlanningMode != "scope_boxed" {
		t.Fatalf("unexpected planning modes: %s, %s", ms[0].PlanningMode, ms[1].PlanningMode)
	}
	due := "2026-07-15"
	m3, err := cl.CreateMilestone(ctx, "acme", "demi", MilestoneInput{Title: "v1.1", DueOn: &due})
	if err != nil || m3.Number != 3 {
		t.Fatalf("CreateMilestone failed: %v %+v", err, m3)
	}
	if err := cl.DeleteMilestone(ctx, "acme", "demi", 3); err != nil {
		t.Fatalf("DeleteMilestone failed: %v", err)
	}

	rel, err := cl.CreateRelease(ctx, "acme", "demi", ReleaseCreateInput{TagName: "v1.0.0", Name: "v1.0.0", Draft: true})
	if err != nil || !rel.Draft {
		t.Fatalf("CreateRelease failed: %v %+v", err, rel)
	}

	projs, err := cl.ListProjectsV2(ctx, "acme", "demi")
	if err != nil || len(projs) != 1 || len(projs[0].Items) != 1 {
		t.Fatalf("ListProjectsV2 failed: %v %+v", err, projs)
	}
	itemID, err := cl.AddIssueToProjectV2(ctx, "PVT_1", "I_12")
	if err != nil || itemID != "PVTI_99" {
		t.Fatalf("AddIssueToProjectV2 failed: %v %s", err, itemID)
	}
}

// @relation(SPEC-021)
func TestProjectsV2ScopeMissingDegradesGracefully(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errors":[{"type":"INSUFFICIENT_SCOPES","message":"Your token has not been granted the required scopes (read:project)."}]}`))
	}))
	defer srv.Close()

	cl := &RESTClient{BaseURL: srv.URL, Token: "ghp_limited"}
	_, err := cl.ListProjectsV2(context.Background(), "acme", "demi")
	if !errors.Is(err, ErrProjectScopeMissing) {
		t.Fatalf("expected ErrProjectScopeMissing, got %v", err)
	}
}
