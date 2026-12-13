package github

import (
	"context"
	"testing"
)

// @relation(SPEC-021)
// @relation(SPEC-022)
func TestMockWorkspaceClientFullLifecycle(t *testing.T) {
	ctx := context.Background()
	mock := NewMockWorkspaceClient()

	// Seeded issues, milestones, releases, projects
	issues, err := mock.ListIssues(ctx, MockDefaultOwner, MockDefaultRepo, "all", "")
	if err != nil || len(issues) < 5 {
		t.Fatalf("expected seeded issues, got len=%d err=%v", len(issues), err)
	}
	milestones, err := mock.ListMilestones(ctx, MockDefaultOwner, MockDefaultRepo, "all")
	if err != nil || len(milestones) != 2 {
		t.Fatalf("expected 2 seeded milestones, got len=%d err=%v", len(milestones), err)
	}
	projects, err := mock.ListProjectsV2(ctx, MockDefaultOwner, MockDefaultRepo)
	if err != nil || len(projects) != 1 || len(projects[0].StatusOptions) != 4 {
		t.Fatalf("expected 1 seeded project with 4 options, got %+v err=%v", projects, err)
	}

	// Create Issue + add to Project + update status + close
	ms1 := 1
	created, err := mock.CreateIssueFull(ctx, MockDefaultOwner, MockDefaultRepo, IssueCreateInput{
		Title:     "[SPEC-021] モック検証用テストIssue",
		Body:      "関連仕様: SPEC-021",
		Labels:    []string{"ops"},
		Milestone: &ms1,
	})
	if err != nil || created.Number < 107 || len(created.LinkedKeys) != 1 || created.LinkedKeys[0] != "SPEC-021" {
		t.Fatalf("unexpected created issue: %+v err=%v", created, err)
	}

	itemID, err := mock.AddIssueToProjectV2(ctx, projects[0].ID, created.NodeID)
	if err != nil || itemID == "" {
		t.Fatalf("add to project failed: itemID=%q err=%v", itemID, err)
	}
	if err := mock.UpdateProjectV2ItemStatus(ctx, projects[0].ID, itemID, projects[0].StatusFieldID, "opt_inprog"); err != nil {
		t.Fatalf("update project status failed: %v", err)
	}
	if err := mock.DeleteProjectV2Item(ctx, projects[0].ID, itemID); err != nil {
		t.Fatalf("delete project item failed: %v", err)
	}

	closedState := "closed"
	closedReason := "completed"
	updated, err := mock.UpdateIssue(ctx, MockDefaultOwner, MockDefaultRepo, created.Number, IssueUpdateInput{
		State:       &closedState,
		StateReason: &closedReason,
	})
	if err != nil || updated.State != "closed" || updated.StateReason != "completed" {
		t.Fatalf("close issue failed: %+v err=%v", updated, err)
	}

	// Create Milestone + Draft Release + Reset
	msCreated, err := mock.CreateMilestone(ctx, MockDefaultOwner, MockDefaultRepo, MilestoneInput{
		Title:       "v0.6.0 テスト計画",
		Description: "機能先行",
	})
	if err != nil || msCreated.PlanningMode != "scope_boxed" {
		t.Fatalf("create milestone failed: %+v err=%v", msCreated, err)
	}
	if err := mock.DeleteMilestone(ctx, MockDefaultOwner, MockDefaultRepo, msCreated.Number); err != nil {
		t.Fatalf("delete milestone failed: %v", err)
	}

	rel, err := mock.CreateRelease(ctx, MockDefaultOwner, MockDefaultRepo, ReleaseCreateInput{
		TagName: "v0.5.0-mock",
		Name:    "Mock Release",
		Body:    "Release body",
		Draft:   true,
	})
	if err != nil || !rel.Draft || rel.TagName != "v0.5.0-mock" {
		t.Fatalf("create release failed: %+v err=%v", rel, err)
	}

	mock.Reset()
	afterReset, _ := mock.ListIssues(ctx, MockDefaultOwner, MockDefaultRepo, "all", "")
	if len(afterReset) != len(issues) {
		t.Fatalf("expected reset to restore %d issues, got %d", len(issues), len(afterReset))
	}
}
