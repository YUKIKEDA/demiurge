package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"demiurge/internal/db"
	"demiurge/internal/github"
)

// StrategySourceNode represents a strategic theme or fallback STORY used for coverage diagnostics.
type StrategySourceNode struct {
	Key               string   `json:"key"`
	Title             string   `json:"title"`
	SourceKind        string   `json:"source_kind"` // strategy_theme | story
	LinkedStories     []string `json:"linked_stories"`
	LinkedSpecsCount  int      `json:"linked_specs_count"`
	LinkedMilestones  []int    `json:"linked_milestones"`
	MissingStories    bool     `json:"missing_stories"`
	MissingSpecs      bool     `json:"missing_specs"`
	MissingMilestones bool     `json:"missing_milestones"`
}

// UnlinkedMilestoneGap describes a GitHub Milestone without an assigned strategy_key.
type UnlinkedMilestoneGap struct {
	Number       int    `json:"number"`
	Title        string `json:"title"`
	State        string `json:"state"`
	PlanningMode string `json:"planning_mode"`
	OpenIssues   int    `json:"open_issues"`
	ClosedIssues int    `json:"closed_issues"`
}

// StrategyCoverageSummary aggregates diagnostic counts across strategy, specs, and milestones.
type StrategyCoverageSummary struct {
	TotalStrategies         int `json:"total_strategies"`
	UnstartedStrategies     int `json:"unstarted_strategies"`
	TotalMilestones         int `json:"total_milestones"`
	UnlinkedMilestonesCount int `json:"unlinked_milestones_count"`
	DeferredItemsCount      int `json:"deferred_items_count"`
}

// StrategyCoverageDiagnostics is returned by GET /api/strategy/coverage-diagnostics.
type StrategyCoverageDiagnostics struct {
	GitHubConfigured   bool                    `json:"github_configured"`
	MockMode           bool                    `json:"mock_mode"`
	RepoOwner          string                  `json:"repo_owner,omitempty"`
	RepoName           string                  `json:"repo_name,omitempty"`
	StrategySources    []StrategySourceNode    `json:"strategy_sources"`
	Unstarted          []StrategySourceNode    `json:"unstarted_strategies"`
	UnlinkedMilestones []UnlinkedMilestoneGap  `json:"unlinked_milestones"`
	Summary            StrategyCoverageSummary `json:"summary"`
}

func (s *Server) ensureMockReleaseStrategies(ctx context.Context, owner, repo string) {
	if !s.isGitHubMockMode() || s.Store == nil {
		return
	}
	existing, err := s.Store.ListReleaseStrategies(ctx, owner, repo)
	if err != nil || len(existing) > 0 {
		return
	}
	_, _ = s.Store.UpsertReleaseStrategy(ctx, db.ReleaseStrategy{
		RepoOwner:         owner,
		RepoName:          repo,
		MilestoneNumber:   1,
		MilestoneTitle:    "v0.5.0-rc.1 (6層品質保証 & GitHub統合)",
		StrategyKey:       "STORY-001",
		PlanningMode:      "time_boxed",
		PlanningRationale: "展示デモ期日に合わせて期日固定・スコープ調整（計画線先行）を採用",
		DeferredItems: []db.ReleaseDeferredItem{
			{
				Title:    "一括PDF証跡パックの自動メール配信",
				Category: "deferred",
				Reason:   "v0.6.0 マイルストーンへ延期し、6層グラフ品質保証を優先",
				SpecKey:  "SPEC-022",
			},
			{
				Title:    "外部Jiraチケットとの双方向同期",
				Category: "wont",
				Reason:   "specs/product.md の Non-Goal に準拠しスコープ外",
			},
		},
		UpdatedBy: "mock-seed",
	})
}

func (s *Server) handleListReleaseStrategies(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	owner, repo, _, _, configured, _ := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
	if configured {
		s.ensureMockReleaseStrategies(ctx, owner, repo)
	}
	list, err := s.Store.ListReleaseStrategies(ctx, owner, repo)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleUpsertReleaseStrategy(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "release_strategy.upsert", "release_strategies")
	if !ok {
		return
	}
	numStr := r.PathValue("number")
	num, err := strconv.Atoi(strings.TrimSpace(numStr))
	if err != nil || num <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("invalid milestone number"))
		return
	}
	var req db.ReleaseStrategy
	if err = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid json: %w", err))
		return
	}
	ctx := r.Context()
	if strings.TrimSpace(req.RepoOwner) == "" || strings.TrimSpace(req.RepoName) == "" {
		owner, repo, _, _, _, _ := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
		req.RepoOwner = owner
		req.RepoName = repo
	}
	req.MilestoneNumber = num
	if actor != "" {
		req.UpdatedBy = actor
	}

	saved, err := s.Store.UpsertReleaseStrategy(ctx, req)
	if err != nil {
		if errors.Is(err, db.ErrInvalidReleaseStrategy) {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteReleaseStrategy(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r, "release_strategy.delete", "release_strategies"); !ok {
		return
	}
	numStr := r.PathValue("number")
	num, err := strconv.Atoi(strings.TrimSpace(numStr))
	if err != nil || num <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("invalid milestone number"))
		return
	}
	ctx := r.Context()
	owner, repo, _, _, _, _ := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))
	if err = s.Store.DeleteReleaseStrategy(ctx, owner, repo, num); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted_milestone": num})
}

func (s *Server) loadStrategySourcesForDiagnostics(ctx context.Context) ([]StrategySourceNode, error) {
	// 1. Prefer strategy_themes SQLite table if present (Issue #46 integration).
	var tableName string
	err := s.Store.DB.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='strategy_themes'`).Scan(&tableName)
	if err == nil && tableName == "strategy_themes" {
		rows, qErr := s.Store.DB.QueryContext(ctx, `SELECT id, key, title FROM strategy_themes WHERE status != 'archived' ORDER BY priority_score DESC, key ASC`)
		if qErr == nil {
			type rawStrat struct {
				id, key, title string
			}
			var rawList []rawStrat
			for rows.Next() {
				var r rawStrat
				if sErr := rows.Scan(&r.id, &r.key, &r.title); sErr == nil {
					rawList = append(rawList, r)
				}
			}
			_ = rows.Close()
			if len(rawList) > 0 {
				out := make([]StrategySourceNode, 0, len(rawList))
				for _, r := range rawList {
					var stories []string
					sRows, lErr := s.Store.DB.QueryContext(ctx, `
						SELECT i.key FROM strategy_story_links ssl
						JOIN items i ON i.id = ssl.story_id
						WHERE ssl.strategy_id = ? ORDER BY i.key ASC`, r.id)
					if lErr == nil {
						for sRows.Next() {
							var sk string
							if sRows.Scan(&sk) == nil {
								stories = append(stories, sk)
							}
						}
						_ = sRows.Close()
					}
					if stories == nil {
						stories = []string{}
					}
					out = append(out, StrategySourceNode{
						Key:           r.key,
						Title:         r.title,
						SourceKind:    "strategy_theme",
						LinkedStories: stories,
					})
				}
				return out, nil
			}
		}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	// 2. Fallback: parse specs/strategy/*.md if present on disk.
	specsDir := s.SpecsDir
	if strings.TrimSpace(specsDir) == "" && s.Assurance != nil {
		specsDir = s.Assurance.SpecsDir
	}
	if strings.TrimSpace(specsDir) != "" {
		stratDir := filepath.Join(specsDir, "strategy")
		if entries, rErr := os.ReadDir(stratDir); rErr == nil {
			var out []StrategySourceNode
			for _, ent := range entries {
				if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".md") {
					continue
				}
				raw, fErr := os.ReadFile(filepath.Join(stratDir, ent.Name()))
				if fErr != nil {
					continue
				}
				text := strings.ReplaceAll(string(raw), "\r\n", "\n")
				if !strings.HasPrefix(text, "---\n") {
					continue
				}
				endIdx := strings.Index(text[4:], "\n---\n")
				if endIdx == -1 {
					continue
				}
				var fm struct {
					Key           string   `yaml:"key"`
					Title         string   `yaml:"title"`
					Status        string   `yaml:"status"`
					LinkedStories []string `yaml:"linked_stories"`
				}
				if yaml.Unmarshal([]byte(text[4:4+endIdx]), &fm) == nil && strings.TrimSpace(fm.Key) != "" && fm.Status != "archived" {
					stories := fm.LinkedStories
					if stories == nil {
						stories = []string{}
					}
					out = append(out, StrategySourceNode{
						Key:           strings.ToUpper(strings.TrimSpace(fm.Key)),
						Title:         strings.TrimSpace(fm.Title),
						SourceKind:    "strategy_theme",
						LinkedStories: stories,
					})
				}
			}
			if len(out) > 0 {
				sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
				return out, nil
			}
		}
	}

	// 3. Fallback: use active STORY items from SQLite so diagnostics always work standalone.
	stories, err := s.Store.ListItems(ctx, "story", "", "")
	if err != nil {
		return nil, err
	}
	out := make([]StrategySourceNode, 0, len(stories))
	for _, st := range stories {
		if st.Status == "deprecated" {
			continue
		}
		out = append(out, StrategySourceNode{
			Key:           st.Key,
			Title:         st.Title,
			SourceKind:    "story",
			LinkedStories: []string{st.Key},
		})
	}
	return out, nil
}

func (s *Server) countSpecsPerStory(ctx context.Context) (map[string]int, error) {
	items, err := s.Store.ListItems(ctx, "", "", "")
	if err != nil {
		return nil, err
	}
	byID := make(map[string]db.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	reqsByStory := make(map[string][]string)
	specsByParent := make(map[string][]string)
	for _, it := range items {
		if it.ItemType != "req" && it.ItemType != "spec" {
			continue
		}
		links, lErr := s.Store.ListLinksForItem(ctx, it.ID)
		if lErr != nil {
			return nil, lErr
		}
		for _, lk := range links {
			if lk.LinkType != "derives_from" || lk.SourceID != it.ID {
				continue
			}
			parent, ok := byID[lk.TargetID]
			if !ok {
				continue
			}
			if it.ItemType == "req" && parent.ItemType == "story" {
				reqsByStory[parent.Key] = append(reqsByStory[parent.Key], it.Key)
			} else if it.ItemType == "spec" && (parent.ItemType == "req" || parent.ItemType == "story") {
				specsByParent[parent.Key] = append(specsByParent[parent.Key], it.Key)
			}
		}
	}

	counts := make(map[string]int)
	for _, it := range items {
		if it.ItemType != "story" {
			continue
		}
		specSet := make(map[string]struct{})
		for _, rk := range reqsByStory[it.Key] {
			for _, sk := range specsByParent[rk] {
				specSet[sk] = struct{}{}
			}
		}
		for _, sk := range specsByParent[it.Key] {
			specSet[sk] = struct{}{}
		}
		counts[it.Key] = len(specSet)
	}
	return counts, nil
}

func (s *Server) handleStrategyCoverageDiagnostics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	owner, repo, _, _, configured, _ := s.resolveTargetRepo(ctx, r.URL.Query().Get("owner"), r.URL.Query().Get("repo"))

	sources, err := s.loadStrategySourcesForDiagnostics(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	specsPerStory, err := s.countSpecsPerStory(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	var milestones []github.MilestoneInfo
	if configured {
		s.ensureMockReleaseStrategies(ctx, owner, repo)
		if cl := s.ghWorkspaceClient(); cl != nil {
			if ms, mErr := cl.ListMilestones(ctx, owner, repo, "all"); mErr == nil {
				milestones = ms
			}
		}
	}

	relStrategies, err := s.Store.ListReleaseStrategies(ctx, owner, repo)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	relByMilestone := make(map[int]db.ReleaseStrategy, len(relStrategies))
	milestonesByStrategy := make(map[string][]int)
	deferredCount := 0
	for _, rs := range relStrategies {
		relByMilestone[rs.MilestoneNumber] = rs
		deferredCount += len(rs.DeferredItems)
		if rs.StrategyKey != "" {
			milestonesByStrategy[rs.StrategyKey] = append(milestonesByStrategy[rs.StrategyKey], rs.MilestoneNumber)
		}
	}

	unlinkedMilestones := []UnlinkedMilestoneGap{}
	for _, m := range milestones {
		rs, ok := relByMilestone[m.Number]
		if !ok || strings.TrimSpace(rs.StrategyKey) == "" {
			unlinkedMilestones = append(unlinkedMilestones, UnlinkedMilestoneGap{
				Number:       m.Number,
				Title:        m.Title,
				State:        m.State,
				PlanningMode: m.PlanningMode,
				OpenIssues:   m.OpenIssues,
				ClosedIssues: m.ClosedIssues,
			})
		}
	}

	unstarted := []StrategySourceNode{}
	for i := range sources {
		src := &sources[i]
		specCount := 0
		for _, sk := range src.LinkedStories {
			specCount += specsPerStory[sk]
		}
		src.LinkedSpecsCount = specCount
		src.LinkedMilestones = milestonesByStrategy[src.Key]
		if src.LinkedMilestones == nil {
			src.LinkedMilestones = []int{}
		}
		src.MissingStories = len(src.LinkedStories) == 0
		src.MissingSpecs = specCount == 0
		src.MissingMilestones = configured && len(src.LinkedMilestones) == 0
		if src.MissingStories || src.MissingSpecs || src.MissingMilestones {
			unstarted = append(unstarted, *src)
		}
	}

	writeJSON(w, http.StatusOK, StrategyCoverageDiagnostics{
		GitHubConfigured:   configured,
		MockMode:           s.isGitHubMockMode(),
		RepoOwner:          owner,
		RepoName:           repo,
		StrategySources:    sources,
		Unstarted:          unstarted,
		UnlinkedMilestones: unlinkedMilestones,
		Summary: StrategyCoverageSummary{
			TotalStrategies:         len(sources),
			UnstartedStrategies:     len(unstarted),
			TotalMilestones:         len(milestones),
			UnlinkedMilestonesCount: len(unlinkedMilestones),
			DeferredItemsCount:      deferredCount,
		},
	})
}
