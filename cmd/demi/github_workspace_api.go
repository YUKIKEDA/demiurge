package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"demiurge/internal/db"
	"demiurge/internal/github"
	"demiurge/internal/logging"
	"demiurge/internal/verify"
)

// @relation(SPEC-021)
// @relation(SPEC-022)

type LinkedSpecSummary struct {
	Key       string `json:"key"`
	ItemType  string `json:"item_type"`
	Title     string `json:"title"`
	Component string `json:"component"`
	Verdict   string `json:"verdict,omitempty"`
}

type IssueProjectBinding struct {
	ProjectID     string `json:"project_id"`
	ProjectTitle  string `json:"project_title"`
	ItemID        string `json:"item_id"`
	StatusFieldID string `json:"status_field_id,omitempty"`
	StatusID      string `json:"status_id,omitempty"`
	StatusName    string `json:"status_name,omitempty"`
}

type EnrichedIssue struct {
	github.IssueInfo
	FeatureComponent string               `json:"feature_component,omitempty"`
	LinkedSpecs      []LinkedSpecSummary  `json:"linked_specs"`
	ProjectItem      *IssueProjectBinding `json:"project_item,omitempty"`
}

type MilestoneReadiness struct {
	MilestoneNumber    int                 `json:"milestone_number"`
	Title              string              `json:"title"`
	Description        string              `json:"description"`
	State              string              `json:"state"`
	DueOn              string              `json:"due_on,omitempty"`
	PlanningMode       string              `json:"planning_mode"` // time_boxed | scope_boxed
	HTMLURL            string              `json:"html_url"`
	OpenIssues         int                 `json:"open_issues"`
	ClosedIssues       int                 `json:"closed_issues"`
	TotalIssues        int                 `json:"total_issues"`
	IssueCompletionPct int                 `json:"issue_completion_pct"`
	LinkedSpecsTotal   int                 `json:"linked_specs_total"`
	LinkedSpecsPassed  int                 `json:"linked_specs_passed"`
	SpecPassPct        int                 `json:"spec_pass_pct"`
	LinkedStories      []LinkedSpecSummary `json:"linked_stories"`
	LinkedSpecs        []LinkedSpecSummary `json:"linked_specs"`
}

type GitHubWorkspaceOverview struct {
	Configured        bool                   `json:"configured"`
	MockMode          bool                   `json:"mock_mode"`
	Reason            string                 `json:"reason,omitempty"`
	Repos             []db.GitHubRepo        `json:"repos"`
	ActiveRepo        *db.GitHubRepo         `json:"active_repo,omitempty"`
	Issues            []EnrichedIssue        `json:"issues"`
	Milestones        []github.MilestoneInfo `json:"milestones"`
	Releases          []github.ReleaseInfo   `json:"releases"`
	Projects          []github.ProjectV2Info `json:"projects"`
	ProjectsAvailable bool                   `json:"projects_available"`
	ProjectsReason    string                 `json:"projects_reason,omitempty"`
	Readiness         []MilestoneReadiness   `json:"readiness"`
}

func (s *Server) ghWorkspaceClient() github.WorkspaceAPI {
	if s.isGitHubMockMode() {
		return s.ensureMockWorkspaceClient()
	}
	if s.GHWorkspace != nil {
		return s.GHWorkspace
	}
	if strings.TrimSpace(s.GHToken) == "" {
		return nil
	}
	return github.NewRESTClient(s.GHToken)
}

func (s *Server) resolveTargetRepo(ctx context.Context, ownerParam, repoParam string) (owner, repo string, repos []db.GitHubRepo, active *db.GitHubRepo, configured bool, reason string) {
	if s.Store != nil {
		if rlist, err := s.Store.ListGitHubRepos(ctx); err == nil {
			repos = rlist
		}
	}
	if repos == nil {
		repos = []db.GitHubRepo{}
	}
	if s.isGitHubMockMode() && len(repos) == 0 {
		repos = []db.GitHubRepo{{
			ID:            0,
			Owner:         github.MockDefaultOwner,
			Repo:          github.MockDefaultRepo,
			DefaultBranch: "main",
		}}
	}
	tokenSet := strings.TrimSpace(s.GHToken) != "" || s.GHWorkspace != nil || s.isGitHubMockMode()
	configured, reason = evaluateGitHubHealth(tokenSet, len(repos))
	if !configured {
		return "", "", repos, nil, false, reason
	}
	o := strings.TrimSpace(ownerParam)
	rp := strings.TrimSpace(repoParam)
	if o != "" && rp != "" {
		for i := range repos {
			if strings.EqualFold(repos[i].Owner, o) && strings.EqualFold(repos[i].Repo, rp) {
				active = &repos[i]
				return repos[i].Owner, repos[i].Repo, repos, active, true, ""
			}
		}
		a := db.GitHubRepo{Owner: o, Repo: rp}
		return o, rp, repos, &a, true, ""
	}
	active = &repos[0]
	return active.Owner, active.Repo, repos, active, true, ""
}

func knownFeatureSlug(label string) string {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "verify", "assurance":
		return "verify"
	case "ui", "web-ui":
		return "ui"
	case "ai":
		return "ai"
	case "db":
		return "db"
	case "ops":
		return "ops"
	default:
		return ""
	}
}

type cachedGitHubOverview struct {
	overview  GitHubWorkspaceOverview
	fetchedAt time.Time
}

const githubOverviewCacheTTL = 15 * time.Second

func (s *Server) invalidateGitHubOverviewCache() {
	s.ghOverviewCacheMu.Lock()
	s.ghOverviewCache = nil
	s.ghOverviewCacheMu.Unlock()
}

func (s *Server) canCacheExternalGitHubOverview() bool {
	return !s.isGitHubMockMode() && s.GHWorkspace == nil
}

func (s *Server) buildSpecIndex(ctx context.Context) (map[string]db.Item, map[string]string) {
	itemMap := make(map[string]db.Item)
	verdictMap := make(map[string]string)
	if s.Store == nil {
		return itemMap, verdictMap
	}
	if items, err := s.Store.ListItems(ctx, "", "", ""); err == nil {
		for _, it := range items {
			itemMap[it.Key] = it
		}
	}
	if latestChecks, err := s.Store.ListLatestConsistencyChecksByItem(ctx); err == nil {
		for _, chk := range latestChecks {
			if chk.ItemKey != "" && chk.Verdict != "" {
				verdictMap[chk.ItemKey] = chk.Verdict
			}
		}
	}
	if s.Assurance != nil {
		if rep, err := s.Assurance.BuildReport(ctx); err == nil {
			recordSpec := func(sa *verify.SpecAssurance) {
				if _, hasPRVerdict := verdictMap[sa.Spec.Key]; hasPRVerdict {
					return
				}
				switch sa.AssuranceStatus {
				case "verified", "static_ok":
					verdictMap[sa.Spec.Key] = "consistent"
				case "failed":
					verdictMap[sa.Spec.Key] = "inconsistent"
				default:
					verdictMap[sa.Spec.Key] = "warning"
				}
			}
			for i := range rep.Requirements {
				for j := range rep.Requirements[i].Specs {
					recordSpec(&rep.Requirements[i].Specs[j])
				}
			}
			for i := range rep.UnlinkedSpecs {
				recordSpec(&rep.UnlinkedSpecs[i])
			}
		}
	}
	return itemMap, verdictMap
}

func enrichIssues(
	issues []github.IssueInfo,
	projects []github.ProjectV2Info,
	itemMap map[string]db.Item,
	verdictMap map[string]string,
) []EnrichedIssue {
	projByIssue := make(map[int]*IssueProjectBinding)
	for _, p := range projects {
		for _, it := range p.Items {
			if it.IssueNumber > 0 {
				if _, exists := projByIssue[it.IssueNumber]; !exists {
					projByIssue[it.IssueNumber] = &IssueProjectBinding{
						ProjectID:     p.ID,
						ProjectTitle:  p.Title,
						ItemID:        it.ItemID,
						StatusFieldID: p.StatusFieldID,
						StatusID:      it.StatusID,
						StatusName:    it.StatusName,
					}
				}
			}
		}
	}

	out := make([]EnrichedIssue, 0, len(issues))
	for _, iss := range issues {
		ei := EnrichedIssue{
			IssueInfo:   iss,
			LinkedSpecs: []LinkedSpecSummary{},
			ProjectItem: projByIssue[iss.Number],
		}
		for _, k := range iss.LinkedKeys {
			if it, ok := itemMap[k]; ok {
				ei.LinkedSpecs = append(ei.LinkedSpecs, LinkedSpecSummary{
					Key:       it.Key,
					ItemType:  it.ItemType,
					Title:     it.Title,
					Component: it.Component,
					Verdict:   verdictMap[it.Key],
				})
				if ei.FeatureComponent == "" && it.Component != "" {
					ei.FeatureComponent = it.Component
				}
			}
		}
		if ei.FeatureComponent == "" {
			for _, lbl := range iss.Labels {
				if slug := knownFeatureSlug(lbl); slug != "" {
					ei.FeatureComponent = slug
					break
				}
			}
		}
		out = append(out, ei)
	}
	return out
}

func computeMilestoneReadiness(milestones []github.MilestoneInfo, issues []EnrichedIssue) []MilestoneReadiness {
	out := make([]MilestoneReadiness, 0, len(milestones))
	for _, m := range milestones {
		total := m.OpenIssues + m.ClosedIssues
		issuePct := 0
		if total > 0 {
			issuePct = (m.ClosedIssues * 100) / total
		}
		specSeen := make(map[string]LinkedSpecSummary)
		storySeen := make(map[string]LinkedSpecSummary)
		for _, iss := range issues {
			if iss.Milestone == nil || iss.Milestone.Number != m.Number {
				continue
			}
			for _, ls := range iss.LinkedSpecs {
				switch ls.ItemType {
				case "story":
					storySeen[ls.Key] = ls
				case "spec":
					specSeen[ls.Key] = ls
				}
			}
		}
		specs := make([]LinkedSpecSummary, 0, len(specSeen))
		passed := 0
		for _, sp := range specSeen {
			specs = append(specs, sp)
			if sp.Verdict == "consistent" {
				passed++
			}
		}
		sort.Slice(specs, func(i, j int) bool { return specs[i].Key < specs[j].Key })

		stories := make([]LinkedSpecSummary, 0, len(storySeen))
		for _, st := range storySeen {
			stories = append(stories, st)
		}
		sort.Slice(stories, func(i, j int) bool { return stories[i].Key < stories[j].Key })

		specPct := 0
		if len(specs) > 0 {
			specPct = (passed * 100) / len(specs)
		}
		dueStr := ""
		if m.DueOn != nil {
			dueStr = m.DueOn.UTC().Format("2006-01-02")
		}
		out = append(out, MilestoneReadiness{
			MilestoneNumber:    m.Number,
			Title:              m.Title,
			Description:        m.Description,
			State:              m.State,
			DueOn:              dueStr,
			PlanningMode:       m.PlanningMode,
			HTMLURL:            m.HTMLURL,
			OpenIssues:         m.OpenIssues,
			ClosedIssues:       m.ClosedIssues,
			TotalIssues:        total,
			IssueCompletionPct: issuePct,
			LinkedSpecsTotal:   len(specs),
			LinkedSpecsPassed:  passed,
			SpecPassPct:        specPct,
			LinkedStories:      stories,
			LinkedSpecs:        specs,
		})
	}
	return out
}

// @relation(SPEC-021)
// @relation(SPEC-022)
func (s *Server) handleGitHubWorkspaceOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	owner, repo, repos, active, configured, reason := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
	ov := GitHubWorkspaceOverview{
		Configured: configured,
		MockMode:   s.isGitHubMockMode(),
		Reason:     reason,
		Repos:      repos,
		ActiveRepo: active,
		Issues:     []EnrichedIssue{},
		Milestones: []github.MilestoneInfo{},
		Releases:   []github.ReleaseInfo{},
		Projects:   []github.ProjectV2Info{},
		Readiness:  []MilestoneReadiness{},
	}
	if !configured {
		writeJSON(w, http.StatusOK, ov)
		return
	}
	cl := s.ghWorkspaceClient()
	if cl == nil {
		ov.Configured = false
		ov.Reason = "GitHub クライアントを初期化できません"
		writeJSON(w, http.StatusOK, ov)
		return
	}

	forceRefresh := r.URL.Query().Get("refresh") == "1"
	cacheKey := strings.ToLower(owner + "/" + repo)
	if !forceRefresh && s.canCacheExternalGitHubOverview() {
		s.ghOverviewCacheMu.Lock()
		hit, ok := s.ghOverviewCache[cacheKey]
		s.ghOverviewCacheMu.Unlock()
		if ok && time.Since(hit.fetchedAt) < githubOverviewCacheTTL {
			cached := hit.overview
			cached.Repos = repos
			cached.ActiveRepo = active
			writeJSON(w, http.StatusOK, cached)
			return
		}
	}

	var (
		issues     []github.IssueInfo
		issuesErr  error
		milestones []github.MilestoneInfo
		msErr      error
		releases   []github.ReleaseInfo
		relErr     error
		projects   []github.ProjectV2Info
		projErr    error
		itemMap    map[string]db.Item
		verdictMap map[string]string
		wg         sync.WaitGroup
	)

	wg.Add(5)
	go func() {
		defer wg.Done()
		issues, issuesErr = cl.ListIssues(ctx, owner, repo, "all", "")
	}()
	go func() {
		defer wg.Done()
		milestones, msErr = cl.ListMilestones(ctx, owner, repo, "all")
	}()
	go func() {
		defer wg.Done()
		releases, relErr = cl.ListReleases(ctx, owner, repo)
	}()
	go func() {
		defer wg.Done()
		projects, projErr = cl.ListProjectsV2(ctx, owner, repo)
	}()
	go func() {
		defer wg.Done()
		itemMap, verdictMap = s.buildSpecIndex(ctx)
	}()
	wg.Wait()

	if issuesErr != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("GitHub Issues の取得に失敗しました: %w", issuesErr))
		return
	}
	if msErr != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("GitHub Milestones の取得に失敗しました: %w", msErr))
		return
	}
	if relErr != nil || releases == nil {
		releases = []github.ReleaseInfo{}
	}

	if projErr != nil {
		ov.ProjectsAvailable = false
		if errors.Is(projErr, github.ErrProjectScopeMissing) {
			ov.ProjectsReason = projErr.Error() + "（Issues・Milestones・Releases はこのまま利用できます）"
		} else {
			ov.ProjectsReason = "Projects v2 を取得できませんでした: " + projErr.Error()
		}
	} else {
		ov.ProjectsAvailable = true
		ov.Projects = projects
	}

	enriched := enrichIssues(issues, ov.Projects, itemMap, verdictMap)
	ov.Issues = enriched
	ov.Milestones = milestones
	ov.Releases = releases
	ov.Readiness = computeMilestoneReadiness(milestones, enriched)

	if s.canCacheExternalGitHubOverview() {
		s.ghOverviewCacheMu.Lock()
		if s.ghOverviewCache == nil {
			s.ghOverviewCache = make(map[string]cachedGitHubOverview)
		}
		s.ghOverviewCache[cacheKey] = cachedGitHubOverview{
			overview:  ov,
			fetchedAt: time.Now(),
		}
		s.ghOverviewCacheMu.Unlock()
	}

	writeJSON(w, http.StatusOK, ov)
}

// @relation(SPEC-021)
func (s *Server) handleListGitHubIssues(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	state := r.URL.Query().Get("state")
	ms := r.URL.Query().Get("milestone")
	issues, err := s.ghWorkspaceClient().ListIssues(ctx, owner, repo, state, ms)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	itemMap, verdictMap := s.buildSpecIndex(ctx)
	writeJSON(w, http.StatusOK, enrichIssues(issues, nil, itemMap, verdictMap))
}

// @relation(SPEC-019)
// @relation(SPEC-021)
func (s *Server) handleCreateGitHubIssue(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.issue.create", "github_issues")
	if !ok {
		return
	}
	ctx := r.Context()
	var req struct {
		Owner     string   `json:"owner"`
		Repo      string   `json:"repo"`
		Title     string   `json:"title"`
		Body      string   `json:"body"`
		Labels    []string `json:"labels"`
		Assignees []string `json:"assignees"`
		Milestone *int     `json:"milestone"`
		ProjectID string   `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("タイトルは必須です"))
		return
	}
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, req.Owner, req.Repo)
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	cl := s.ghWorkspaceClient()
	created, err := cl.CreateIssueFull(ctx, owner, repo, github.IssueCreateInput{
		Title:     strings.TrimSpace(req.Title),
		Body:      req.Body,
		Labels:    req.Labels,
		Assignees: req.Assignees,
		Milestone: req.Milestone,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	var projectWarning string
	if strings.TrimSpace(req.ProjectID) != "" && created.NodeID != "" {
		if _, pErr := cl.AddIssueToProjectV2(ctx, strings.TrimSpace(req.ProjectID), created.NodeID); pErr != nil {
			projectWarning = pErr.Error()
		}
	}
	logging.Audit(ctx, actor, "github.issue.create", fmt.Sprintf("%s/%s#%d", owner, repo, created.Number), "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]any{
		"issue":           created,
		"project_warning": projectWarning,
	})
}

// @relation(SPEC-019)
// @relation(SPEC-021)
func (s *Server) handleUpdateGitHubIssue(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.issue.update", "issue:"+strings.TrimSpace(r.PathValue("number")))
	if !ok {
		return
	}
	ctx := r.Context()
	num, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || num <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("無効な Issue 番号です"))
		return
	}
	var raw map[string]json.RawMessage
	if err = json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var ownerParam, repoParam string
	if b, ok := raw["owner"]; ok {
		_ = json.Unmarshal(b, &ownerParam)
	}
	if b, ok := raw["repo"]; ok {
		_ = json.Unmarshal(b, &repoParam)
	}
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, ownerParam, repoParam)
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	var in github.IssueUpdateInput
	if b, ok := raw["title"]; ok {
		var v string
		if json.Unmarshal(b, &v) == nil {
			in.Title = &v
		}
	}
	if b, ok := raw["body"]; ok {
		var v string
		if json.Unmarshal(b, &v) == nil {
			in.Body = &v
		}
	}
	if b, ok := raw["state"]; ok {
		var v string
		if json.Unmarshal(b, &v) == nil {
			in.State = &v
		}
	}
	if b, ok := raw["state_reason"]; ok {
		var v string
		if json.Unmarshal(b, &v) == nil {
			in.StateReason = &v
		}
	}
	if b, ok := raw["labels"]; ok {
		var v []string
		if json.Unmarshal(b, &v) == nil {
			in.Labels = v
			in.HasLabels = true
		}
	}
	if b, ok := raw["assignees"]; ok {
		var v []string
		if json.Unmarshal(b, &v) == nil {
			in.Assignees = v
			in.HasAssignees = true
		}
	}
	if b, ok := raw["clear_milestone"]; ok {
		var v bool
		if json.Unmarshal(b, &v) == nil && v {
			in.ClearMilestone = true
		}
	}
	if b, ok := raw["milestone"]; ok && !in.ClearMilestone {
		if string(b) == "null" {
			in.ClearMilestone = true
		} else {
			var v int
			if json.Unmarshal(b, &v) == nil {
				if v <= 0 {
					in.ClearMilestone = true
				} else {
					in.Milestone = &v
				}
			}
		}
	}

	updated, err := s.ghWorkspaceClient().UpdateIssue(ctx, owner, repo, num, in)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.issue.update", fmt.Sprintf("%s/%s#%d", owner, repo, num), "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, updated)
}

// @relation(SPEC-019)
// @relation(SPEC-021)
func (s *Server) handleCloseGitHubIssue(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.issue.close", "issue:"+strings.TrimSpace(r.PathValue("number")))
	if !ok {
		return
	}
	ctx := r.Context()
	num, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || num <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("無効な Issue 番号です"))
		return
	}
	var req struct {
		Owner       string `json:"owner"`
		Repo        string `json:"repo"`
		StateReason string `json:"state_reason"` // completed | not_planned
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	reasonStr := strings.TrimSpace(req.StateReason)
	if reasonStr != "not_planned" {
		reasonStr = "completed"
	}
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, req.Owner, req.Repo)
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	closed := "closed"
	updated, err := s.ghWorkspaceClient().UpdateIssue(ctx, owner, repo, num, github.IssueUpdateInput{
		State:       &closed,
		StateReason: &reasonStr,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.issue.close", fmt.Sprintf("%s/%s#%d", owner, repo, num), "success", "state_reason", reasonStr, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, updated)
}

// @relation(SPEC-021)
func (s *Server) handleListGitHubProjects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	projects, err := s.ghWorkspaceClient().ListProjectsV2(ctx, owner, repo)
	if err != nil {
		if errors.Is(err, github.ErrProjectScopeMissing) {
			writeJSON(w, http.StatusOK, map[string]any{
				"projects_available": false,
				"projects_reason":    err.Error(),
				"projects":           []github.ProjectV2Info{},
			})
			return
		}
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"projects_available": true,
		"projects":           projects,
	})
}

// @relation(SPEC-019)
// @relation(SPEC-021)
func (s *Server) handleAddProjectItem(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.project.item.add", "github_projects")
	if !ok {
		return
	}
	ctx := r.Context()
	var req struct {
		ProjectID     string `json:"project_id"`
		ContentNodeID string `json:"content_node_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.ContentNodeID) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("project_id と content_node_id は必須です"))
		return
	}
	cl := s.ghWorkspaceClient()
	if cl == nil {
		writeErr(w, http.StatusPreconditionFailed, errors.New("GitHub トークンが未設定です"))
		return
	}
	itemID, err := cl.AddIssueToProjectV2(ctx, req.ProjectID, req.ContentNodeID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.project.item.add", req.ProjectID+"/"+itemID, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"item_id": itemID})
}

// @relation(SPEC-019)
// @relation(SPEC-021)
func (s *Server) handleUpdateProjectItemStatus(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.project.item.status", "github_projects")
	if !ok {
		return
	}
	ctx := r.Context()
	var req struct {
		ProjectID string `json:"project_id"`
		ItemID    string `json:"item_id"`
		FieldID   string `json:"field_id"`
		OptionID  string `json:"option_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.ProjectID == "" || req.ItemID == "" || req.FieldID == "" || req.OptionID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("project_id / item_id / field_id / option_id は必須です"))
		return
	}
	cl := s.ghWorkspaceClient()
	if cl == nil {
		writeErr(w, http.StatusPreconditionFailed, errors.New("GitHub トークンが未設定です"))
		return
	}
	if err := cl.UpdateProjectV2ItemStatus(ctx, req.ProjectID, req.ItemID, req.FieldID, req.OptionID); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.project.item.status", req.ProjectID+"/"+req.ItemID, "success", "option_id", req.OptionID, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// @relation(SPEC-019)
// @relation(SPEC-021)
func (s *Server) handleDeleteProjectItem(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.project.item.delete", "github_projects")
	if !ok {
		return
	}
	ctx := r.Context()
	var req struct {
		ProjectID string `json:"project_id"`
		ItemID    string `json:"item_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.ProjectID == "" || req.ItemID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("project_id と item_id は必須です"))
		return
	}
	cl := s.ghWorkspaceClient()
	if cl == nil {
		writeErr(w, http.StatusPreconditionFailed, errors.New("GitHub トークンが未設定です"))
		return
	}
	if err := cl.DeleteProjectV2Item(ctx, req.ProjectID, req.ItemID); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.project.item.delete", req.ProjectID+"/"+req.ItemID, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// @relation(SPEC-022)
func (s *Server) handleListGitHubMilestones(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	ms, err := s.ghWorkspaceClient().ListMilestones(ctx, owner, repo, r.URL.Query().Get("state"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, ms)
}

// @relation(SPEC-019)
// @relation(SPEC-022)
func (s *Server) handleCreateGitHubMilestone(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.milestone.create", "github_milestones")
	if !ok {
		return
	}
	ctx := r.Context()
	var req struct {
		Owner       string  `json:"owner"`
		Repo        string  `json:"repo"`
		Title       string  `json:"title"`
		Description string  `json:"description"`
		DueOn       *string `json:"due_on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("マイルストーン名は必須です"))
		return
	}
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, req.Owner, req.Repo)
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	created, err := s.ghWorkspaceClient().CreateMilestone(ctx, owner, repo, github.MilestoneInput{
		Title:       strings.TrimSpace(req.Title),
		Description: req.Description,
		DueOn:       req.DueOn,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.milestone.create", fmt.Sprintf("%s/%s#%d", owner, repo, created.Number), "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, created)
}

// @relation(SPEC-019)
// @relation(SPEC-022)
func (s *Server) handleUpdateGitHubMilestone(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.milestone.update", "milestone:"+strings.TrimSpace(r.PathValue("number")))
	if !ok {
		return
	}
	ctx := r.Context()
	num, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || num <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("無効なマイルストーン番号です"))
		return
	}
	var req struct {
		Owner       string  `json:"owner"`
		Repo        string  `json:"repo"`
		Title       string  `json:"title"`
		Description string  `json:"description"`
		State       string  `json:"state"`
		DueOn       *string `json:"due_on"`
		ClearDueOn  bool    `json:"clear_due_on"`
	}
	if err = json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, req.Owner, req.Repo)
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	updated, err := s.ghWorkspaceClient().UpdateMilestone(ctx, owner, repo, num, github.MilestoneInput{
		Title:       strings.TrimSpace(req.Title),
		Description: req.Description,
		State:       req.State,
		DueOn:       req.DueOn,
		ClearDueOn:  req.ClearDueOn,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.milestone.update", fmt.Sprintf("%s/%s#%d", owner, repo, num), "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, updated)
}

// @relation(SPEC-019)
// @relation(SPEC-022)
func (s *Server) handleDeleteGitHubMilestone(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.milestone.delete", "milestone:"+strings.TrimSpace(r.PathValue("number")))
	if !ok {
		return
	}
	ctx := r.Context()
	num, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || num <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("無効なマイルストーン番号です"))
		return
	}
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	if err := s.ghWorkspaceClient().DeleteMilestone(ctx, owner, repo, num); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.milestone.delete", fmt.Sprintf("%s/%s#%d", owner, repo, num), "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// @relation(SPEC-022)
func (s *Server) handleListGitHubReleases(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	rels, err := s.ghWorkspaceClient().ListReleases(ctx, owner, repo)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, rels)
}

// @relation(SPEC-022)
func (s *Server) handleReleaseNotesPreview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		Owner           string `json:"owner"`
		Repo            string `json:"repo"`
		MilestoneNumber int    `json:"milestone_number"`
		TagName         string `json:"tag_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, req.Owner, req.Repo)
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	cl := s.ghWorkspaceClient()
	msParam := ""
	if req.MilestoneNumber > 0 {
		msParam = strconv.Itoa(req.MilestoneNumber)
	}
	issues, err := cl.ListIssues(ctx, owner, repo, "all", msParam)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	itemMap, verdictMap := s.buildSpecIndex(ctx)
	enriched := enrichIssues(issues, nil, itemMap, verdictMap)

	var title string
	if req.TagName != "" {
		title = req.TagName
	} else if req.MilestoneNumber > 0 {
		for _, iss := range enriched {
			if iss.Milestone != nil && iss.Milestone.Number == req.MilestoneNumber {
				title = iss.Milestone.Title
				break
			}
		}
	}
	if title == "" {
		title = "Release Notes"
	}

	storyMap := make(map[string]LinkedSpecSummary)
	specMap := make(map[string]LinkedSpecSummary)
	var closedIssues []EnrichedIssue
	var openIssues []EnrichedIssue
	for _, iss := range enriched {
		if req.MilestoneNumber > 0 && (iss.Milestone == nil || iss.Milestone.Number != req.MilestoneNumber) {
			continue
		}
		if iss.State == "closed" {
			closedIssues = append(closedIssues, iss)
		} else {
			openIssues = append(openIssues, iss)
		}
		for _, ls := range iss.LinkedSpecs {
			switch ls.ItemType {
			case "story":
				storyMap[ls.Key] = ls
			case "spec":
				specMap[ls.Key] = ls
			}
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	if len(storyMap) > 0 {
		b.WriteString("## ユーザー価値（STORY）\n")
		keys := make([]string, 0, len(storyMap))
		for k := range storyMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			st := storyMap[k]
			fmt.Fprintf(&b, "- **%s**: %s\n", st.Key, st.Title)
		}
		b.WriteString("\n")
	}

	if len(specMap) > 0 {
		b.WriteString("## 対象仕様（SPEC）と品質保証状況\n")
		keys := make([]string, 0, len(specMap))
		for k := range specMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			sp := specMap[k]
			mark := "未検証"
			switch sp.Verdict {
			case "consistent":
				mark = "整合済"
			case "warning":
				mark = "要確認"
			case "inconsistent":
				mark = "不整合"
			}
			fmt.Fprintf(&b, "- **%s** [%s]: %s\n", sp.Key, mark, sp.Title)
		}
		b.WriteString("\n")
	}

	b.WriteString("## 完了タスク（Closed Issues）\n")
	if len(closedIssues) == 0 {
		b.WriteString("- 該当する完了 Issue はまだありません。\n")
	} else {
		for _, iss := range closedIssues {
			fmt.Fprintf(&b, "- #%d %s\n", iss.Number, iss.Title)
		}
	}
	if len(openIssues) > 0 {
		fmt.Fprintf(&b, "\n> 注意: 未完了の Open Issue が %d 件残っています。\n", len(openIssues))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"suggested_name": title,
		"markdown":       b.String(),
		"closed_count":   len(closedIssues),
		"open_count":     len(openIssues),
		"spec_count":     len(specMap),
	})
}

// @relation(SPEC-019)
// @relation(SPEC-022)
func (s *Server) handleCreateGitHubRelease(w http.ResponseWriter, r *http.Request) {
	s.invalidateGitHubOverviewCache()
	actor, ok := s.requireAdmin(w, r, "github.release.create", "github_releases")
	if !ok {
		return
	}
	ctx := r.Context()
	var req struct {
		Owner           string `json:"owner"`
		Repo            string `json:"repo"`
		TagName         string `json:"tag_name"`
		Name            string `json:"name"`
		Body            string `json:"body"`
		TargetCommitish string `json:"target_commitish"`
		Draft           *bool  `json:"draft"`
		Prerelease      bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.TagName) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("タグ名（例: v1.0.0）は必須です"))
		return
	}
	owner, repo, _, _, configured, reason := s.resolveTargetRepo(ctx, req.Owner, req.Repo)
	if !configured {
		writeErr(w, http.StatusPreconditionFailed, errors.New(reason))
		return
	}
	draft := true
	if req.Draft != nil {
		draft = *req.Draft
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSpace(req.TagName)
	}
	created, err := s.ghWorkspaceClient().CreateRelease(ctx, owner, repo, github.ReleaseCreateInput{
		TagName:         strings.TrimSpace(req.TagName),
		Name:            name,
		Body:            req.Body,
		TargetCommitish: req.TargetCommitish,
		Draft:           draft,
		Prerelease:      req.Prerelease,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	logging.Audit(ctx, actor, "github.release.create", fmt.Sprintf("%s/%s@%s", owner, repo, created.TagName), "success", "draft", draft, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, created)
}

// @relation(SPEC-008)
// @relation(SPEC-010)
// @relation(SPEC-014)
// @relation(SPEC-022)
func (s *Server) handleExportEvidencePack(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	fmtName := strings.ToLower(strings.TrimSpace(q.Get("format")))
	if fmtName == "" {
		fmtName = "html"
	}
	var contentType, ext string
	switch fmtName {
	case "html":
		contentType = "text/html; charset=utf-8"
		ext = "html"
	case "markdown", "md":
		fmtName = "markdown"
		contentType = "text/markdown; charset=utf-8"
		ext = "md"
	case "json":
		contentType = "application/json; charset=utf-8"
		ext = "json"
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unsupported format %q (expected html, markdown, or json)", fmtName))
		return
	}

	opts := verify.EvidencePackOptions{
		Title:        strings.TrimSpace(q.Get("title")),
		RunLiveTests: strings.EqualFold(strings.TrimSpace(q.Get("live_tests")), "true") || strings.TrimSpace(q.Get("live_tests")) == "1",
	}

	if msRaw := strings.TrimSpace(q.Get("milestone")); msRaw != "" {
		msNum, err := strconv.Atoi(msRaw)
		if err != nil || msNum <= 0 {
			writeErr(w, http.StatusBadRequest, errors.New("milestone must be a positive integer"))
			return
		}
		opts.MilestoneNumber = msNum
		owner, repo, _, _, configured, _ := s.resolveTargetRepo(ctx, q.Get("owner"), q.Get("repo"))
		if configured {
			cl := s.ghWorkspaceClient()
			if issues, listErr := cl.ListIssues(ctx, owner, repo, "all", strconv.Itoa(msNum)); listErr == nil {
				itemMap, verdictMap := s.buildSpecIndex(ctx)
				enriched := enrichIssues(issues, nil, itemMap, verdictMap)
				keySet := make(map[string]struct{})
				for _, iss := range enriched {
					if iss.Milestone == nil || iss.Milestone.Number != msNum {
						continue
					}
					if opts.MilestoneTitle == "" && iss.Milestone.Title != "" {
						opts.MilestoneTitle = iss.Milestone.Title
					}
					for _, ls := range iss.LinkedSpecs {
						keySet[ls.Key] = struct{}{}
					}
				}
				if len(keySet) > 0 {
					keys := make([]string, 0, len(keySet))
					for k := range keySet {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					opts.FilterKeys = keys
				}
			}
			if opts.MilestoneTitle == "" {
				if msList, msErr := cl.ListMilestones(ctx, owner, repo, "all"); msErr == nil {
					for _, m := range msList {
						if m.Number == msNum {
							opts.MilestoneTitle = m.Title
							break
						}
					}
				}
			}
		}
	}

	engine := s.Assurance
	if engine == nil {
		engine = verify.NewAssuranceEngine(s.Store, s.SpecsDir, s.RepoRoot)
	}
	pack, err := verify.BuildEvidencePack(ctx, engine, opts)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	var payload []byte
	switch fmtName {
	case "html":
		var htmlStr string
		htmlStr, err = verify.FormatEvidencePackHTML(pack)
		payload = []byte(htmlStr)
	case "markdown":
		payload = []byte(verify.FormatEvidencePackMarkdown(pack))
	case "json":
		payload, err = verify.FormatEvidencePackJSON(pack)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	if strings.EqualFold(strings.TrimSpace(q.Get("download")), "true") || strings.TrimSpace(q.Get("download")) == "1" {
		slug := "workspace"
		if opts.MilestoneNumber > 0 {
			slug = fmt.Sprintf("milestone-%d", opts.MilestoneNumber)
		}
		if pack.CommitSHA != "" && pack.CommitSHA != "unknown" {
			shortSHA := pack.CommitSHA
			if len(shortSHA) > 7 {
				shortSHA = shortSHA[:7]
			}
			slug = slug + "-" + shortSHA
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="evidence-pack-%s.%s"`, slug, ext))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}
