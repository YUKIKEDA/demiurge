package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// @relation(SPEC-021)
// @relation(SPEC-022)

// ErrProjectScopeMissing is returned when the configured GitHub token lacks Projects v2 GraphQL access.
var ErrProjectScopeMissing = errors.New("GitHub トークンに Projects v2 のアクセス権限（project / read:project）がありません")

var specKeyPattern = regexp.MustCompile(`\b(?:STORY|REQ|SPEC|ADR)-\d{3,}\b`)

// ExtractSpecKeys extracts unique Demiurge artifact keys (STORY/REQ/SPEC/ADR) from arbitrary text fragments.
func ExtractSpecKeys(texts ...string) []string {
	seen := make(map[string]struct{})
	for _, t := range texts {
		for _, m := range specKeyPattern.FindAllString(t, -1) {
			seen[m] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// MilestoneRef is a compact milestone reference attached to an Issue.
type MilestoneRef struct {
	Number int        `json:"number"`
	Title  string     `json:"title"`
	State  string     `json:"state"`
	DueOn  *time.Time `json:"due_on,omitempty"`
}

// IssueInfo is a normalized GitHub Issue (excluding Pull Requests).
type IssueInfo struct {
	Number      int           `json:"number"`
	NodeID      string        `json:"node_id"`
	Title       string        `json:"title"`
	Body        string        `json:"body"`
	State       string        `json:"state"`                  // open, closed
	StateReason string        `json:"state_reason,omitempty"` // completed, not_planned, reopened
	HTMLURL     string        `json:"html_url"`
	Labels      []string      `json:"labels"`
	Assignees   []string      `json:"assignees"`
	Milestone   *MilestoneRef `json:"milestone,omitempty"`
	Comments    int           `json:"comments"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
	LinkedKeys  []string      `json:"linked_keys"`
}

// IssueCreateInput holds fields for creating a GitHub Issue.
type IssueCreateInput struct {
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Labels    []string `json:"labels,omitempty"`
	Assignees []string `json:"assignees,omitempty"`
	Milestone *int     `json:"milestone,omitempty"`
}

// IssueUpdateInput holds patchable fields for updating a GitHub Issue.
type IssueUpdateInput struct {
	Title          *string  `json:"title,omitempty"`
	Body           *string  `json:"body,omitempty"`
	State          *string  `json:"state,omitempty"`
	StateReason    *string  `json:"state_reason,omitempty"`
	Labels         []string `json:"labels,omitempty"`
	HasLabels      bool     `json:"-"`
	Assignees      []string `json:"assignees,omitempty"`
	HasAssignees   bool     `json:"-"`
	Milestone      *int     `json:"milestone,omitempty"`
	ClearMilestone bool     `json:"clear_milestone,omitempty"`
}

// MilestoneInfo is a normalized GitHub Milestone.
type MilestoneInfo struct {
	Number       int        `json:"number"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	State        string     `json:"state"` // open, closed
	DueOn        *time.Time `json:"due_on,omitempty"`
	PlanningMode string     `json:"planning_mode"` // time_boxed | scope_boxed
	OpenIssues   int        `json:"open_issues"`
	ClosedIssues int        `json:"closed_issues"`
	HTMLURL      string     `json:"html_url"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// MilestoneInput holds fields for creating or updating a GitHub Milestone.
type MilestoneInput struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	State       string  `json:"state,omitempty"` // open, closed
	DueOn       *string `json:"due_on,omitempty"`
	ClearDueOn  bool    `json:"clear_due_on,omitempty"`
}

// ReleaseInfo is a normalized GitHub Release.
type ReleaseInfo struct {
	ID          int64      `json:"id"`
	TagName     string     `json:"tag_name"`
	Name        string     `json:"name"`
	Body        string     `json:"body"`
	Draft       bool       `json:"draft"`
	Prerelease  bool       `json:"prerelease"`
	HTMLURL     string     `json:"html_url"`
	CreatedAt   time.Time  `json:"created_at"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
}

// ReleaseCreateInput holds fields for creating a GitHub Release.
type ReleaseCreateInput struct {
	TagName         string `json:"tag_name"`
	Name            string `json:"name"`
	Body            string `json:"body"`
	TargetCommitish string `json:"target_commitish,omitempty"`
	Draft           bool   `json:"draft"`
	Prerelease      bool   `json:"prerelease"`
}

// ProjectStatusOption represents one column option of a Projects v2 Status single-select field.
type ProjectStatusOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ProjectV2Item represents an item inside a GitHub Project v2.
type ProjectV2Item struct {
	ItemID      string `json:"item_id"`
	ContentType string `json:"content_type"` // Issue, PullRequest, DraftIssue
	IssueNumber int    `json:"issue_number,omitempty"`
	Title       string `json:"title"`
	State       string `json:"state,omitempty"`
	URL         string `json:"url,omitempty"`
	StatusID    string `json:"status_id,omitempty"`
	StatusName  string `json:"status_name,omitempty"`
	RepoOwner   string `json:"repo_owner,omitempty"`
	RepoName    string `json:"repo_name,omitempty"`
}

// ProjectV2Info represents a GitHub Project v2 linked to a repository.
type ProjectV2Info struct {
	ID            string                `json:"id"`
	Number        int                   `json:"number"`
	Title         string                `json:"title"`
	URL           string                `json:"url"`
	StatusFieldID string                `json:"status_field_id,omitempty"`
	StatusOptions []ProjectStatusOption `json:"status_options"`
	Items         []ProjectV2Item       `json:"items"`
}

// WorkspaceAPI defines extended GitHub Issues, Milestones, Releases, and Projects v2 operations.
type WorkspaceAPI interface {
	ListIssues(ctx context.Context, owner, repo, state, milestone string) ([]IssueInfo, error)
	CreateIssueFull(ctx context.Context, owner, repo string, in IssueCreateInput) (IssueInfo, error)
	UpdateIssue(ctx context.Context, owner, repo string, number int, in IssueUpdateInput) (IssueInfo, error)

	ListMilestones(ctx context.Context, owner, repo, state string) ([]MilestoneInfo, error)
	CreateMilestone(ctx context.Context, owner, repo string, in MilestoneInput) (MilestoneInfo, error)
	UpdateMilestone(ctx context.Context, owner, repo string, number int, in MilestoneInput) (MilestoneInfo, error)
	DeleteMilestone(ctx context.Context, owner, repo string, number int) error

	ListReleases(ctx context.Context, owner, repo string) ([]ReleaseInfo, error)
	CreateRelease(ctx context.Context, owner, repo string, in ReleaseCreateInput) (ReleaseInfo, error)

	ListProjectsV2(ctx context.Context, owner, repo string) ([]ProjectV2Info, error)
	AddIssueToProjectV2(ctx context.Context, projectID, contentNodeID string) (string, error)
	UpdateProjectV2ItemStatus(ctx context.Context, projectID, itemID, fieldID, optionID string) error
	DeleteProjectV2Item(ctx context.Context, projectID, itemID string) error
}

type ghIssueRaw struct {
	Number      int    `json:"number"`
	NodeID      string `json:"node_id"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	State       string `json:"state"`
	StateReason string `json:"state_reason"`
	HTMLURL     string `json:"html_url"`
	Comments    int    `json:"comments"`
	Labels      []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Assignees []struct {
		Login string `json:"login"`
	} `json:"assignees"`
	Milestone *struct {
		Number int        `json:"number"`
		Title  string     `json:"title"`
		State  string     `json:"state"`
		DueOn  *time.Time `json:"due_on"`
	} `json:"milestone"`
	PullRequest *json.RawMessage `json:"pull_request"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

func convertGHIssue(raw ghIssueRaw) IssueInfo {
	labels := make([]string, 0, len(raw.Labels))
	for _, l := range raw.Labels {
		if l.Name != "" {
			labels = append(labels, l.Name)
		}
	}
	assignees := make([]string, 0, len(raw.Assignees))
	for _, a := range raw.Assignees {
		if a.Login != "" {
			assignees = append(assignees, a.Login)
		}
	}
	var ms *MilestoneRef
	if raw.Milestone != nil {
		ms = &MilestoneRef{
			Number: raw.Milestone.Number,
			Title:  raw.Milestone.Title,
			State:  raw.Milestone.State,
			DueOn:  raw.Milestone.DueOn,
		}
	}
	texts := append([]string{raw.Title, raw.Body}, labels...)
	return IssueInfo{
		Number:      raw.Number,
		NodeID:      raw.NodeID,
		Title:       raw.Title,
		Body:        raw.Body,
		State:       raw.State,
		StateReason: raw.StateReason,
		HTMLURL:     raw.HTMLURL,
		Labels:      labels,
		Assignees:   assignees,
		Milestone:   ms,
		Comments:    raw.Comments,
		CreatedAt:   raw.CreatedAt,
		UpdatedAt:   raw.UpdatedAt,
		LinkedKeys:  ExtractSpecKeys(texts...),
	}
}

// @relation(SPEC-021)
func (c *RESTClient) ListIssues(ctx context.Context, owner, repo, state, milestone string) ([]IssueInfo, error) {
	if state == "" {
		state = "all"
	}
	q := url.Values{}
	q.Set("state", state)
	q.Set("per_page", "100")
	q.Set("sort", "updated")
	q.Set("direction", "desc")
	if milestone != "" {
		q.Set("milestone", milestone)
	}
	path := fmt.Sprintf("/repos/%s/%s/issues?%s", owner, repo, q.Encode())
	req, err := c.newReq(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("github list issues HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var raw []ghIssueRaw
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	out := make([]IssueInfo, 0, len(raw))
	for _, r := range raw {
		if r.PullRequest != nil {
			continue
		}
		out = append(out, convertGHIssue(r))
	}
	return out, nil
}

// @relation(SPEC-021)
func (c *RESTClient) CreateIssueFull(ctx context.Context, owner, repo string, in IssueCreateInput) (IssueInfo, error) {
	payload := map[string]any{
		"title": in.Title,
		"body":  in.Body,
	}
	if len(in.Labels) > 0 {
		payload["labels"] = in.Labels
	}
	if len(in.Assignees) > 0 {
		payload["assignees"] = in.Assignees
	}
	if in.Milestone != nil && *in.Milestone > 0 {
		payload["milestone"] = *in.Milestone
	}
	b, _ := json.Marshal(payload)
	path := fmt.Sprintf("/repos/%s/%s/issues", owner, repo)
	req, err := c.newReq(ctx, http.MethodPost, path, bytes.NewReader(b))
	if err != nil {
		return IssueInfo{}, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return IssueInfo{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return IssueInfo{}, fmt.Errorf("github create issue HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var raw ghIssueRaw
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return IssueInfo{}, err
	}
	return convertGHIssue(raw), nil
}

// @relation(SPEC-021)
func (c *RESTClient) UpdateIssue(ctx context.Context, owner, repo string, number int, in IssueUpdateInput) (IssueInfo, error) {
	payload := map[string]any{}
	if in.Title != nil {
		payload["title"] = *in.Title
	}
	if in.Body != nil {
		payload["body"] = *in.Body
	}
	if in.State != nil {
		payload["state"] = *in.State
	}
	if in.StateReason != nil && *in.StateReason != "" {
		payload["state_reason"] = *in.StateReason
	}
	if in.HasLabels {
		if in.Labels == nil {
			payload["labels"] = []string{}
		} else {
			payload["labels"] = in.Labels
		}
	}
	if in.HasAssignees {
		if in.Assignees == nil {
			payload["assignees"] = []string{}
		} else {
			payload["assignees"] = in.Assignees
		}
	}
	if in.ClearMilestone {
		payload["milestone"] = nil
	} else if in.Milestone != nil && *in.Milestone > 0 {
		payload["milestone"] = *in.Milestone
	}

	b, _ := json.Marshal(payload)
	path := fmt.Sprintf("/repos/%s/%s/issues/%d", owner, repo, number)
	req, err := c.newReq(ctx, http.MethodPatch, path, bytes.NewReader(b))
	if err != nil {
		return IssueInfo{}, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return IssueInfo{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return IssueInfo{}, fmt.Errorf("github update issue HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var raw ghIssueRaw
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return IssueInfo{}, err
	}
	return convertGHIssue(raw), nil
}

type ghMilestoneRaw struct {
	Number       int        `json:"number"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	State        string     `json:"state"`
	DueOn        *time.Time `json:"due_on"`
	OpenIssues   int        `json:"open_issues"`
	ClosedIssues int        `json:"closed_issues"`
	HTMLURL      string     `json:"html_url"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func convertGHMilestone(r ghMilestoneRaw) MilestoneInfo {
	mode := "scope_boxed"
	if r.DueOn != nil {
		mode = "time_boxed"
	}
	return MilestoneInfo{
		Number:       r.Number,
		Title:        r.Title,
		Description:  r.Description,
		State:        r.State,
		DueOn:        r.DueOn,
		PlanningMode: mode,
		OpenIssues:   r.OpenIssues,
		ClosedIssues: r.ClosedIssues,
		HTMLURL:      r.HTMLURL,
		UpdatedAt:    r.UpdatedAt,
	}
}

func normalizeDueOn(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) == 10 {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			return "", fmt.Errorf("invalid due_on date %q: %w", s, err)
		}
		return t.UTC().Format(time.RFC3339), nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return "", fmt.Errorf("invalid due_on timestamp %q: %w", s, err)
	}
	return t.UTC().Format(time.RFC3339), nil
}

// @relation(SPEC-022)
func (c *RESTClient) ListMilestones(ctx context.Context, owner, repo, state string) ([]MilestoneInfo, error) {
	if state == "" {
		state = "all"
	}
	path := fmt.Sprintf("/repos/%s/%s/milestones?state=%s&sort=due_on&direction=asc&per_page=100", owner, repo, url.QueryEscape(state))
	req, err := c.newReq(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("github list milestones HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var raw []ghMilestoneRaw
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	out := make([]MilestoneInfo, 0, len(raw))
	for _, r := range raw {
		out = append(out, convertGHMilestone(r))
	}
	return out, nil
}

// @relation(SPEC-022)
func (c *RESTClient) CreateMilestone(ctx context.Context, owner, repo string, in MilestoneInput) (MilestoneInfo, error) {
	payload := map[string]any{
		"title":       in.Title,
		"description": in.Description,
	}
	if in.State != "" {
		payload["state"] = in.State
	}
	if in.DueOn != nil && strings.TrimSpace(*in.DueOn) != "" {
		iso, err := normalizeDueOn(*in.DueOn)
		if err != nil {
			return MilestoneInfo{}, err
		}
		payload["due_on"] = iso
	}
	b, _ := json.Marshal(payload)
	path := fmt.Sprintf("/repos/%s/%s/milestones", owner, repo)
	req, err := c.newReq(ctx, http.MethodPost, path, bytes.NewReader(b))
	if err != nil {
		return MilestoneInfo{}, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return MilestoneInfo{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return MilestoneInfo{}, fmt.Errorf("github create milestone HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var raw ghMilestoneRaw
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return MilestoneInfo{}, err
	}
	return convertGHMilestone(raw), nil
}

// @relation(SPEC-022)
func (c *RESTClient) UpdateMilestone(ctx context.Context, owner, repo string, number int, in MilestoneInput) (MilestoneInfo, error) {
	payload := map[string]any{}
	if strings.TrimSpace(in.Title) != "" {
		payload["title"] = in.Title
	}
	payload["description"] = in.Description
	if in.State != "" {
		payload["state"] = in.State
	}
	if in.ClearDueOn {
		payload["due_on"] = nil
	} else if in.DueOn != nil {
		if strings.TrimSpace(*in.DueOn) == "" {
			payload["due_on"] = nil
		} else {
			iso, err := normalizeDueOn(*in.DueOn)
			if err != nil {
				return MilestoneInfo{}, err
			}
			payload["due_on"] = iso
		}
	}
	b, _ := json.Marshal(payload)
	path := fmt.Sprintf("/repos/%s/%s/milestones/%d", owner, repo, number)
	req, err := c.newReq(ctx, http.MethodPatch, path, bytes.NewReader(b))
	if err != nil {
		return MilestoneInfo{}, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return MilestoneInfo{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return MilestoneInfo{}, fmt.Errorf("github update milestone HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var raw ghMilestoneRaw
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return MilestoneInfo{}, err
	}
	return convertGHMilestone(raw), nil
}

// @relation(SPEC-022)
func (c *RESTClient) DeleteMilestone(ctx context.Context, owner, repo string, number int) error {
	path := fmt.Sprintf("/repos/%s/%s/milestones/%d", owner, repo, number)
	req, err := c.newReq(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("github delete milestone HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	return nil
}

// @relation(SPEC-022)
func (c *RESTClient) ListReleases(ctx context.Context, owner, repo string) ([]ReleaseInfo, error) {
	path := fmt.Sprintf("/repos/%s/%s/releases?per_page=30", owner, repo)
	req, err := c.newReq(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("github list releases HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var out []ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []ReleaseInfo{}
	}
	return out, nil
}

// @relation(SPEC-022)
func (c *RESTClient) CreateRelease(ctx context.Context, owner, repo string, in ReleaseCreateInput) (ReleaseInfo, error) {
	payload := map[string]any{
		"tag_name":   in.TagName,
		"name":       in.Name,
		"body":       in.Body,
		"draft":      in.Draft,
		"prerelease": in.Prerelease,
	}
	if strings.TrimSpace(in.TargetCommitish) != "" {
		payload["target_commitish"] = strings.TrimSpace(in.TargetCommitish)
	}
	b, _ := json.Marshal(payload)
	path := fmt.Sprintf("/repos/%s/%s/releases", owner, repo)
	req, err := c.newReq(ctx, http.MethodPost, path, bytes.NewReader(b))
	if err != nil {
		return ReleaseInfo{}, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return ReleaseInfo{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return ReleaseInfo{}, fmt.Errorf("github create release HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var out ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return ReleaseInfo{}, err
	}
	return out, nil
}

// --- GitHub Projects v2 (GraphQL) ---

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type gqlError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

func (c *RESTClient) doGraphQL(ctx context.Context, query string, vars map[string]any, out any) error {
	b, _ := json.Marshal(gqlRequest{Query: query, Variables: vars})
	req, err := c.newReq(ctx, http.MethodPost, "/graphql", bytes.NewReader(b))
	if err != nil {
		return err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ErrProjectScopeMissing
	}
	if resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("github graphql HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
	}
	var gResp gqlResponse
	if err := json.NewDecoder(resp.Body).Decode(&gResp); err != nil {
		return err
	}
	if len(gResp.Errors) > 0 {
		for _, e := range gResp.Errors {
			low := strings.ToLower(e.Type + " " + e.Message)
			if strings.Contains(low, "forbidden") || strings.Contains(low, "insufficient_scopes") || strings.Contains(low, "resource not accessible") || strings.Contains(low, "read:project") || (strings.Contains(low, "project") && strings.Contains(low, "scope")) {
				return ErrProjectScopeMissing
			}
		}
		return fmt.Errorf("github graphql error: %s", gResp.Errors[0].Message)
	}
	if out != nil && len(gResp.Data) > 0 {
		return json.Unmarshal(gResp.Data, out)
	}
	return nil
}

const listProjectsV2Query = `
query($owner: String!, $repo: String!) {
  repository(owner: $owner, name: $repo) {
    projectsV2(first: 10) {
      nodes {
        id
        number
        title
        url
        field(name: "Status") {
          ... on ProjectV2SingleSelectField {
            id
            options {
              id
              name
            }
          }
        }
        items(first: 100) {
          nodes {
            id
            fieldValueByName(name: "Status") {
              ... on ProjectV2ItemFieldSingleSelectValue {
                optionId
                name
              }
            }
            content {
              __typename
              ... on Issue {
                number
                title
                state
                url
                repository {
                  name
                  owner { login }
                }
              }
              ... on PullRequest {
                number
                title
                state
                url
                repository {
                  name
                  owner { login }
                }
              }
              ... on DraftIssue {
                title
              }
            }
          }
        }
      }
    }
  }
}`

// @relation(SPEC-021)
func (c *RESTClient) ListProjectsV2(ctx context.Context, owner, repo string) ([]ProjectV2Info, error) {
	var data struct {
		Repository struct {
			ProjectsV2 struct {
				Nodes []struct {
					ID     string `json:"id"`
					Number int    `json:"number"`
					Title  string `json:"title"`
					URL    string `json:"url"`
					Field  *struct {
						ID      string                `json:"id"`
						Options []ProjectStatusOption `json:"options"`
					} `json:"field"`
					Items struct {
						Nodes []struct {
							ID               string `json:"id"`
							FieldValueByName *struct {
								OptionID string `json:"optionId"`
								Name     string `json:"name"`
							} `json:"fieldValueByName"`
							Content *struct {
								TypeName   string `json:"__typename"`
								Number     int    `json:"number"`
								Title      string `json:"title"`
								State      string `json:"state"`
								URL        string `json:"url"`
								Repository *struct {
									Name  string `json:"name"`
									Owner struct {
										Login string `json:"login"`
									} `json:"owner"`
								} `json:"repository"`
							} `json:"content"`
						} `json:"nodes"`
					} `json:"items"`
				} `json:"nodes"`
			} `json:"projectsV2"`
		} `json:"repository"`
	}

	err := c.doGraphQL(ctx, listProjectsV2Query, map[string]any{"owner": owner, "repo": repo}, &data)
	if err != nil {
		return nil, err
	}
	projects := make([]ProjectV2Info, 0, len(data.Repository.ProjectsV2.Nodes))
	for _, n := range data.Repository.ProjectsV2.Nodes {
		p := ProjectV2Info{
			ID:            n.ID,
			Number:        n.Number,
			Title:         n.Title,
			URL:           n.URL,
			StatusOptions: []ProjectStatusOption{},
			Items:         []ProjectV2Item{},
		}
		if n.Field != nil {
			p.StatusFieldID = n.Field.ID
			if n.Field.Options != nil {
				p.StatusOptions = n.Field.Options
			}
		}
		for _, it := range n.Items.Nodes {
			item := ProjectV2Item{
				ItemID: it.ID,
			}
			if it.FieldValueByName != nil {
				item.StatusID = it.FieldValueByName.OptionID
				item.StatusName = it.FieldValueByName.Name
			}
			if it.Content != nil {
				item.ContentType = it.Content.TypeName
				item.IssueNumber = it.Content.Number
				item.Title = it.Content.Title
				item.State = strings.ToLower(it.Content.State)
				item.URL = it.Content.URL
				if it.Content.Repository != nil {
					item.RepoOwner = it.Content.Repository.Owner.Login
					item.RepoName = it.Content.Repository.Name
				}
			}
			p.Items = append(p.Items, item)
		}
		projects = append(projects, p)
	}
	return projects, nil
}

// @relation(SPEC-021)
func (c *RESTClient) AddIssueToProjectV2(ctx context.Context, projectID, contentNodeID string) (string, error) {
	const mutation = `
mutation($projectId: ID!, $contentId: ID!) {
  addProjectV2ItemById(input: {projectId: $projectId, contentId: $contentId}) {
    item { id }
  }
}`
	var data struct {
		AddProjectV2ItemById struct {
			Item struct {
				ID string `json:"id"`
			} `json:"item"`
		} `json:"addProjectV2ItemById"`
	}
	err := c.doGraphQL(ctx, mutation, map[string]any{
		"projectId": projectID,
		"contentId": contentNodeID,
	}, &data)
	if err != nil {
		return "", err
	}
	return data.AddProjectV2ItemById.Item.ID, nil
}

// @relation(SPEC-021)
func (c *RESTClient) UpdateProjectV2ItemStatus(ctx context.Context, projectID, itemID, fieldID, optionID string) error {
	const mutation = `
mutation($projectId: ID!, $itemId: ID!, $fieldId: ID!, $optionId: String!) {
  updateProjectV2ItemFieldValue(input: {
    projectId: $projectId,
    itemId: $itemId,
    fieldId: $fieldId,
    value: { singleSelectOptionId: $optionId }
  }) {
    projectV2Item { id }
  }
}`
	return c.doGraphQL(ctx, mutation, map[string]any{
		"projectId": projectID,
		"itemId":    itemID,
		"fieldId":   fieldID,
		"optionId":  optionID,
	}, nil)
}

// @relation(SPEC-021)
func (c *RESTClient) DeleteProjectV2Item(ctx context.Context, projectID, itemID string) error {
	const mutation = `
mutation($projectId: ID!, $itemId: ID!) {
  deleteProjectV2Item(input: {projectId: $projectId, itemId: $itemId}) {
    deletedItemId
  }
}`
	return c.doGraphQL(ctx, mutation, map[string]any{
		"projectId": projectID,
		"itemId":    itemID,
	}, nil)
}
