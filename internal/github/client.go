package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// PRInfo はGitHub Pull Requestの正規化済み情報
type PRInfo struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	HTMLURL   string     `json:"html_url"`
	State     string     `json:"state"` // open, closed, merged
	HeadSHA   string     `json:"head_sha"`
	UpdatedAt time.Time  `json:"updated_at"`
	MergedAt  *time.Time `json:"merged_at,omitempty"`
}

// PRFile はPRの差分ファイル情報
type PRFile struct {
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch"`
}

// CheckDetail は個別CIチェックの結果
type CheckDetail struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	DetailsURL string `json:"details_url,omitempty"`
}

// CIStatusResult はCheck RunsとCommit Statusを統合した結果
type CIStatusResult struct {
	Status  string        `json:"status"` // success, failure, pending, unknown
	Summary string        `json:"summary"`
	Checks  []CheckDetail `json:"checks"`
}

// IssueResult は作成したGitHub Issueの情報
type IssueResult struct {
	Number  int    `json:"number"`
	HTMLURL string `json:"html_url"`
}

// API はGitHub操作の抽象インターフェース（テストやモック差し替え対応）
type API interface {
	ListPullRequests(ctx context.Context, owner, repo, etag string) (prs []PRInfo, newETag string, notModified bool, err error)
	GetPRFiles(ctx context.Context, owner, repo string, prNumber int) ([]PRFile, error)
	GetCommitCIStatus(ctx context.Context, owner, repo, sha string) (CIStatusResult, error)
	CreateIssue(ctx context.Context, owner, repo, title, body string, labels, assignees []string) (IssueResult, error)
	CreatePullRequest(ctx context.Context, owner, repo, title, body, head, base string) (PRInfo, error)
}

// RESTClient はGitHub REST API v3クライアント
type RESTClient struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewRESTClient(token string) *RESTClient {
	return &RESTClient{
		BaseURL: "https://api.github.com",
		Token:   token,
		HTTP:    &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *RESTClient) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return "https://api.github.com"
}

func (c *RESTClient) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (c *RESTClient) newReq(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL()+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

type ghPRResponse struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	HTMLURL   string     `json:"html_url"`
	State     string     `json:"state"`
	UpdatedAt time.Time  `json:"updated_at"`
	MergedAt  *time.Time `json:"merged_at"`
	Head      struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

func (c *RESTClient) ListPullRequests(ctx context.Context, owner, repo, etag string) ([]PRInfo, string, bool, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls?state=all&sort=updated&direction=desc&per_page=30", owner, repo)
	req, err := c.newReq(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, "", false, err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotModified {
		return nil, etag, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, "", false, fmt.Errorf("github list PRs %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	var raw []ghPRResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, "", false, err
	}
	out := make([]PRInfo, 0, len(raw))
	for _, r := range raw {
		state := r.State
		if r.MergedAt != nil {
			state = "merged"
		}
		out = append(out, PRInfo{
			Number:    r.Number,
			Title:     r.Title,
			Body:      r.Body,
			HTMLURL:   r.HTMLURL,
			State:     state,
			HeadSHA:   r.Head.SHA,
			UpdatedAt: r.UpdatedAt,
			MergedAt:  r.MergedAt,
		})
	}
	return out, resp.Header.Get("ETag"), false, nil
}

func (c *RESTClient) GetPRFiles(ctx context.Context, owner, repo string, prNumber int) ([]PRFile, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=100", owner, repo, prNumber)
	req, err := c.newReq(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github get PR files: %s", resp.Status)
	}
	var files []PRFile
	if err := json.NewDecoder(resp.Body).Decode(&files); err != nil {
		return nil, err
	}
	if files == nil {
		files = []PRFile{}
	}
	return files, nil
}

func (c *RESTClient) GetCommitCIStatus(ctx context.Context, owner, repo, sha string) (CIStatusResult, error) {
	result := CIStatusResult{Status: "unknown", Checks: []CheckDetail{}}

	// 1. Check Runs
	crPath := fmt.Sprintf("/repos/%s/%s/commits/%s/check-runs", owner, repo, sha)
	req, err := c.newReq(ctx, http.MethodGet, crPath, nil)
	if err != nil {
		return result, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return result, err
	}
	defer func() { _ = resp.Body.Close() }()

	var hasFailure, hasPending, hasSuccess bool
	if resp.StatusCode == http.StatusOK {
		var crPayload struct {
			CheckRuns []struct {
				Name       string `json:"name"`
				Status     string `json:"status"`
				Conclusion string `json:"conclusion"`
				DetailsURL string `json:"details_url"`
			} `json:"check_runs"`
		}
		if decErr := json.NewDecoder(resp.Body).Decode(&crPayload); decErr == nil {
			for _, cr := range crPayload.CheckRuns {
				result.Checks = append(result.Checks, CheckDetail{
					Name:       cr.Name,
					Status:     cr.Status,
					Conclusion: cr.Conclusion,
					DetailsURL: cr.DetailsURL,
				})
				if cr.Status != "completed" {
					hasPending = true
					continue
				}
				switch cr.Conclusion {
				case "success", "neutral", "skipped":
					hasSuccess = true
				case "failure", "timed_out", "cancelled", "action_required":
					hasFailure = true
				default:
					hasPending = true
				}
			}
		}
	}

	// 2. Combined Commit Status (legacy CI / external statuses)
	stPath := fmt.Sprintf("/repos/%s/%s/commits/%s/status", owner, repo, sha)
	sReq, err := c.newReq(ctx, http.MethodGet, stPath, nil)
	if err == nil {
		if sResp, err := c.httpClient().Do(sReq); err == nil {
			defer func() { _ = sResp.Body.Close() }()
			if sResp.StatusCode == http.StatusOK {
				var stPayload struct {
					State    string `json:"state"`
					Statuses []struct {
						Context     string `json:"context"`
						State       string `json:"state"`
						TargetURL   string `json:"target_url"`
						Description string `json:"description"`
					} `json:"statuses"`
				}
				if err := json.NewDecoder(sResp.Body).Decode(&stPayload); err == nil {
					for _, st := range stPayload.Statuses {
						result.Checks = append(result.Checks, CheckDetail{
							Name:       st.Context,
							Status:     "completed",
							Conclusion: st.State,
							DetailsURL: st.TargetURL,
						})
						switch st.State {
						case "failure", "error":
							hasFailure = true
						case "pending":
							hasPending = true
						case "success":
							hasSuccess = true
						}
					}
				}
			}
		}
	}

	switch {
	case hasFailure:
		result.Status = "failure"
		result.Summary = fmt.Sprintf("CI失敗 (%d件のチェック中)", len(result.Checks))
	case hasPending:
		result.Status = "pending"
		result.Summary = fmt.Sprintf("CI実行中 (%d件のチェック)", len(result.Checks))
	case hasSuccess:
		result.Status = "success"
		result.Summary = fmt.Sprintf("全CIパス (%d件)", len(result.Checks))
	default:
		result.Status = "unknown"
		result.Summary = "CIチェック未検出"
	}
	return result, nil
}

func (c *RESTClient) CreateIssue(ctx context.Context, owner, repo, title, body string, labels, assignees []string) (IssueResult, error) {
	payload := map[string]any{
		"title": title,
		"body":  body,
	}
	if len(labels) > 0 {
		payload["labels"] = labels
	}
	if len(assignees) > 0 {
		payload["assignees"] = assignees
	}
	buf, _ := json.Marshal(payload)
	path := fmt.Sprintf("/repos/%s/%s/issues", owner, repo)
	req, err := c.newReq(ctx, http.MethodPost, path, bytes.NewReader(buf))
	if err != nil {
		return IssueResult{}, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return IssueResult{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return IssueResult{}, fmt.Errorf("github create issue %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var out IssueResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return IssueResult{}, err
	}
	return out, nil
}

func (c *RESTClient) CreatePullRequest(ctx context.Context, owner, repo, title, body, head, base string) (PRInfo, error) {
	payload := map[string]any{
		"title": title,
		"body":  body,
		"head":  head,
		"base":  base,
	}
	buf, _ := json.Marshal(payload)
	path := fmt.Sprintf("/repos/%s/%s/pulls", owner, repo)
	req, err := c.newReq(ctx, http.MethodPost, path, bytes.NewReader(buf))
	if err != nil {
		return PRInfo{}, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return PRInfo{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return PRInfo{}, fmt.Errorf("github create PR %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var raw ghPRResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return PRInfo{}, err
	}
	return PRInfo{
		Number:    raw.Number,
		Title:     raw.Title,
		Body:      raw.Body,
		HTMLURL:   raw.HTMLURL,
		State:     raw.State,
		HeadSHA:   raw.Head.SHA,
		UpdatedAt: raw.UpdatedAt,
	}, nil
}
