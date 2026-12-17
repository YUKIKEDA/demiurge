package main

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"demiurge/internal/db"
	"demiurge/internal/verify"
)

var reImpactKey = regexp.MustCompile(`\b(?:STORY|REQ|SPEC|ADR|NEED|TASK)-\d+\b`)

// ImpactPR summarizes a Pull Request affected by a specification change.
type ImpactPR struct {
	ID         int64    `json:"id"`
	Owner      string   `json:"owner,omitempty"`
	Repo       string   `json:"repo,omitempty"`
	PRNumber   int      `json:"pr_number"`
	Title      string   `json:"title"`
	HTMLURL    string   `json:"html_url"`
	State      string   `json:"state"`
	CIStatus   string   `json:"ci_status"`
	LinkedKeys []string `json:"linked_keys"`
}

// ImpactIssue summarizes a GitHub Issue referencing any affected item in the impact scope.
type ImpactIssue struct {
	Number     int      `json:"number"`
	Title      string   `json:"title"`
	State      string   `json:"state"`
	HTMLURL    string   `json:"html_url"`
	Labels     []string `json:"labels"`
	LinkedKeys []string `json:"linked_keys"`
}

// ImpactSummary provides quick KPI counts for the pre-change impact checklist.
type ImpactSummary struct {
	AffectedItems int `json:"affected_items"`
	AffectedSpecs int `json:"affected_specs"`
	ImplFiles     int `json:"impl_files"`
	TestFunctions int `json:"test_functions"`
	OpenPRs       int `json:"open_prs"`
	TotalPRs      int `json:"total_prs"`
	OpenIssues    int `json:"open_issues"`
	TotalIssues   int `json:"total_issues"`
}

// ItemImpactResponse is returned by GET /api/items/{key}/impact.
type ItemImpactResponse struct {
	Root             db.Item               `json:"root"`
	DownstreamItems  []db.TracedImpactItem `json:"downstream_items"`
	Implementations  []verify.CodeEvidence `json:"implementations"`
	Tests            []verify.CodeEvidence `json:"tests"`
	PullRequests     []ImpactPR            `json:"pull_requests"`
	Issues           []ImpactIssue         `json:"issues"`
	GitHubConfigured bool                  `json:"github_configured"`
	Summary          ImpactSummary         `json:"summary"`
}

// @relation(SPEC-002)
// @relation(SPEC-010)
func (s *Server) handleItemImpact(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := strings.TrimSpace(r.PathValue("key"))
	root, err := s.Store.GetItemByKey(ctx, key)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	traced, err := s.Store.TraceImpactItems(ctx, root.Key)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	downstream := make([]db.TracedImpactItem, 0)
	scopeIDs := make([]string, 0, len(traced))
	scopeKeys := make([]string, 0, len(traced))
	scopeKeySet := make(map[string]struct{}, len(traced))
	affectedSpecs := 0

	for _, node := range traced {
		scopeIDs = append(scopeIDs, node.Item.ID)
		scopeKeys = append(scopeKeys, node.Item.Key)
		scopeKeySet[strings.ToUpper(node.Item.Key)] = struct{}{}
		if node.Item.ItemType == "spec" {
			affectedSpecs++
		}
		if node.Depth > 0 {
			downstream = append(downstream, node)
		}
	}

	// Collect implementation and test code evidence across all affected keys.
	impls := make([]verify.CodeEvidence, 0)
	tests := make([]verify.CodeEvidence, 0)
	implFilesSet := make(map[string]struct{})
	seenImpl := make(map[string]struct{})
	seenTest := make(map[string]struct{})

	if s.Assurance != nil {
		for _, k := range scopeKeys {
			kImpls, kTests := s.Assurance.GetSpecEvidence(k)
			for _, ev := range kImpls {
				sig := fmt.Sprintf("%s|%s|%d|%s", ev.SpecKey, ev.File, ev.Line, ev.Symbol)
				if _, ok := seenImpl[sig]; ok {
					continue
				}
				seenImpl[sig] = struct{}{}
				impls = append(impls, ev)
				implFilesSet[ev.File] = struct{}{}
			}
			for _, ev := range kTests {
				sig := fmt.Sprintf("%s|%s|%d|%s", ev.SpecKey, ev.File, ev.Line, ev.Symbol)
				if _, ok := seenTest[sig]; ok {
					continue
				}
				seenTest[sig] = struct{}{}
				tests = append(tests, ev)
			}
		}
	}

	// Collect linked Pull Requests from SQLite.
	linkedPRs, err := s.Store.ListPullRequestsForItems(ctx, scopeIDs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	prs := make([]ImpactPR, 0, len(linkedPRs))
	openPRs := 0
	for _, lp := range linkedPRs {
		if strings.EqualFold(lp.PR.State, "open") {
			openPRs++
		}
		prs = append(prs, ImpactPR{
			ID:         lp.PR.ID,
			Owner:      lp.PR.Owner,
			Repo:       lp.PR.Repo,
			PRNumber:   lp.PR.PRNumber,
			Title:      lp.PR.Title,
			HTMLURL:    lp.PR.HTMLURL,
			State:      lp.PR.State,
			CIStatus:   lp.PR.CIStatus,
			LinkedKeys: lp.LinkedKeys,
		})
	}

	// Collect related GitHub Issues (gracefully empty when GitHub is unconfigured).
	issues := make([]ImpactIssue, 0)
	openIssues := 0
	owner, repo, _, _, ghConfigured, _ := s.resolveTargetRepo(ctx, "", "")
	if ghConfigured {
		if client := s.ghWorkspaceClient(); client != nil {
			if ghIssues, listErr := client.ListIssues(ctx, owner, repo, "all", ""); listErr == nil {
				for _, iss := range ghIssues {
					matched := matchIssueImpactKeys(iss.LinkedKeys, iss.Title, iss.Body, scopeKeySet)
					if len(matched) == 0 {
						continue
					}
					if strings.EqualFold(iss.State, "open") {
						openIssues++
					}
					labels := iss.Labels
					if labels == nil {
						labels = []string{}
					}
					issues = append(issues, ImpactIssue{
						Number:     iss.Number,
						Title:      iss.Title,
						State:      iss.State,
						HTMLURL:    iss.HTMLURL,
						Labels:     labels,
						LinkedKeys: matched,
					})
				}
				sort.Slice(issues, func(i, j int) bool {
					iOpen := strings.EqualFold(issues[i].State, "open")
					jOpen := strings.EqualFold(issues[j].State, "open")
					if iOpen != jOpen {
						return iOpen
					}
					return issues[i].Number > issues[j].Number
				})
			}
		}
	}

	resp := ItemImpactResponse{
		Root:             root,
		DownstreamItems:  downstream,
		Implementations:  impls,
		Tests:            tests,
		PullRequests:     prs,
		Issues:           issues,
		GitHubConfigured: ghConfigured,
		Summary: ImpactSummary{
			AffectedItems: len(downstream),
			AffectedSpecs: affectedSpecs,
			ImplFiles:     len(implFilesSet),
			TestFunctions: len(tests),
			OpenPRs:       openPRs,
			TotalPRs:      len(prs),
			OpenIssues:    openIssues,
			TotalIssues:   len(issues),
		},
	}
	writeJSON(w, http.StatusOK, resp)
}

func matchIssueImpactKeys(linkedKeys []string, title, body string, scope map[string]struct{}) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0)
	add := func(k string) {
		up := strings.ToUpper(strings.TrimSpace(k))
		if _, ok := scope[up]; !ok {
			return
		}
		if _, dup := seen[up]; dup {
			return
		}
		seen[up] = struct{}{}
		out = append(out, up)
	}
	for _, k := range linkedKeys {
		add(k)
	}
	for _, m := range reImpactKey.FindAllString(title+"\n"+body, -1) {
		add(m)
	}
	sort.Strings(out)
	return out
}
