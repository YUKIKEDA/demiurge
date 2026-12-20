package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/discovery"
	"demiurge/internal/github"
	"demiurge/internal/logging"
	"demiurge/internal/mcp"
	"demiurge/internal/runner"
	"demiurge/internal/verify"
)

type Server struct {
	Store             *db.Store
	AI                ai.Client
	Grill             *ai.GrillEngine
	Poller            *github.Poller
	Discovery         *discovery.Scheduler
	discoveryMu       sync.Mutex
	Verifier          *verify.Pipeline
	Assurance         *verify.AssuranceEngine
	Runner            *runner.HybridRunner
	GHToken           string
	GHAPI             github.API
	GHWorkspace       github.WorkspaceAPI
	ghMockMu          sync.RWMutex
	ghMockMode        bool
	ghMockClient      *github.MockWorkspaceClient
	ghOverviewCacheMu sync.Mutex
	ghOverviewCache   map[string]cachedGitHubOverview
	Admin             *AdminAuth
	SpecsDir          string
	SpecsLoaded       bool
	RepoRoot          string
	aiMu              sync.RWMutex
	aiConfigMu        sync.Mutex
	aiMgr             *ai.ClientManager
	aiMgrSeed         ai.Client
	aiMgrSwapped      bool
	aiSessions        *ai.SessionStore
	aiToken           string
	aiTokens          map[string]string
	BaseCtx           context.Context
	VerifyAI          func(ctx context.Context, cl ai.Client) ([]ai.AvailableModel, error)
}

func (s *Server) baseContext() context.Context {
	if s.BaseCtx != nil {
		return s.BaseCtx
	}
	return context.Background()
}

const teamAIConfigSettingKey = "team_ai_config"

// @relation(SPEC-018)
func (s *Server) ensureAIManager() *ai.ClientManager {
	s.aiMu.RLock()
	if s.aiMgr != nil && (s.aiMgrSwapped || s.AI == s.aiMgrSeed) {
		mgr := s.aiMgr
		s.aiMu.RUnlock()
		return mgr
	}
	s.aiMu.RUnlock()

	s.aiMu.Lock()
	defer s.aiMu.Unlock()
	if s.aiMgr == nil {
		s.aiMgr = ai.NewClientManager(s.AI)
		s.aiMgrSeed = s.AI
	} else if !s.aiMgrSwapped && s.AI != s.aiMgrSeed {
		s.aiMgr.Swap(s.AI)
		s.aiMgrSeed = s.AI
	}
	return s.aiMgr
}

// @relation(SPEC-018)
func (s *Server) wireAIConsumers() {
	s.ensureAIManager()
	if s.Grill != nil && s.Grill.ClientProvider == nil {
		s.Grill.ClientProvider = func() (ai.Client, func()) {
			return s.ensureAIManager().Acquire()
		}
	}
	s.wireUpstreamHooks()
	if s.Verifier != nil && s.Verifier.AIProvider == nil {
		s.Verifier.AIProvider = func() (ai.Client, func()) {
			return s.ensureAIManager().Acquire()
		}
	}
	if s.Runner != nil && s.Runner.AgentProvider == nil {
		s.Runner.AgentProvider = func() (ai.AgentExecutor, func()) {
			return s.ensureAIManager().AcquireAgent()
		}
	}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	s.wireAIConsumers()
	mux.HandleFunc("GET /api/health", s.handleHealth)

	// Product Charter, Strict EARS & Live Assurance Evidence Chain
	mux.HandleFunc("GET /api/assurance", s.handleGetAssurance)
	mux.HandleFunc("POST /api/assurance/verify", s.handleRunAssuranceVerify)
	mux.HandleFunc("POST /api/assurance/verify/stream", s.handleRunAssuranceVerifyStream)
	mux.HandleFunc("GET /api/assurance/trends", s.handleGetAssuranceTrends)
	mux.HandleFunc("POST /api/ears/lint", s.handleLintEARS)
	mux.HandleFunc("POST /api/onboard/analyze", s.handleOnboardAnalyze)
	mux.HandleFunc("POST /api/onboard/save-drafts", s.handleOnboardSaveDrafts)

	// Product Charter & Strategy Themes + KPI Rollup + GitOps Sync (Issue #46)
	mux.HandleFunc("GET /api/strategy/product", s.handleGetProductCharter)
	mux.HandleFunc("POST /api/strategy/product/diff", s.handleDiffProductCharter)
	mux.HandleFunc("PUT /api/strategy/product", s.handleUpdateProductCharter)
	mux.HandleFunc("GET /api/strategy/themes", s.handleListStrategyThemes)
	mux.HandleFunc("POST /api/strategy/themes", s.handleCreateStrategyTheme)
	mux.HandleFunc("PATCH /api/strategy/themes/{key}", s.handleUpdateStrategyTheme)
	mux.HandleFunc("DELETE /api/strategy/themes/{key}", s.handleDeleteStrategyTheme)
	mux.HandleFunc("POST /api/strategy/themes/{key}/link-story", s.handleLinkStrategyStory)
	mux.HandleFunc("DELETE /api/strategy/themes/{key}/link-story/{storyKey}", s.handleUnlinkStrategyStory)
	mux.HandleFunc("GET /api/strategy/sync/diff", s.handleStrategySyncDiff)
	mux.HandleFunc("POST /api/strategy/sync/import", s.handleStrategySyncImport)
	mux.HandleFunc("POST /api/strategy/sync/export", s.handleStrategySyncExport)

	// Items & Links CRUD + FTS5 Search + Recursive Trace
	mux.HandleFunc("GET /api/items", s.handleListItems)
	mux.HandleFunc("POST /api/items", s.handleCreateItem)
	mux.HandleFunc("GET /api/items/search", s.handleSearchItems)
	mux.HandleFunc("GET /api/items/{key}", s.handleGetItem)
	mux.HandleFunc("PUT /api/items/{key}", s.handleUpdateItem)
	mux.HandleFunc("DELETE /api/items/{key}", s.handleDeleteItem)
	mux.HandleFunc("GET /api/items/{key}/trace", s.handleTraceItem)
	mux.HandleFunc("GET /api/items/{key}/impact", s.handleItemImpact)
	mux.HandleFunc("GET /api/items/{key}/revisions", s.handleListItemRevisions)
	mux.HandleFunc("POST /api/items/{key}/revisions/{version}/rollback", s.handleRollbackItemRevision)
	mux.HandleFunc("POST /api/links", s.handleCreateLink)
	mux.HandleFunc("DELETE /api/links/{id}", s.handleDeleteLink)

	// Bidirectional Specs GitOps Export & PR Flow (SPEC-008)
	mux.HandleFunc("GET /api/specs/export/preview", s.handlePreviewSpecsExport)
	mux.HandleFunc("POST /api/specs/export", s.handleExportSpecs)
	mux.HandleFunc("POST /api/specs/export/pr", s.handleCreateSpecsPR)

	// AI Grill 3-Phase API
	mux.HandleFunc("GET /api/grill/sessions", s.handleListGrillSessions)
	mux.HandleFunc("POST /api/grill/triage", s.handleGrillTriage)
	mux.HandleFunc("GET /api/grill/sessions/{id}", s.handleGetGrillSession)
	mux.HandleFunc("POST /api/grill/sessions/{id}/answer", s.handleGrillAnswer)
	mux.HandleFunc("POST /api/grill/sessions/{id}/draft", s.handleGrillDraft)
	mux.HandleFunc("POST /api/grill/sessions/{id}/approve", s.handleGrillApprove)

	// Upstream Value Diagnosis & Voice Cascade Approval Queue (Issue #48)
	mux.HandleFunc("GET /api/upstream/proposals", s.handleListUpstreamProposals)
	mux.HandleFunc("POST /api/upstream/proposals/generate", s.handleGenerateUpstreamProposal)
	mux.HandleFunc("POST /api/upstream/proposals/lint", s.handleLintUpstreamProposal)
	mux.HandleFunc("POST /api/upstream/proposals/{id}/approve", s.handleApproveUpstreamProposal)
	mux.HandleFunc("POST /api/upstream/proposals/{id}/defer", s.handleDeferUpstreamProposal)

	// Traceability Matrix, Verification & GitHub Polling
	mux.HandleFunc("GET /api/matrix", s.handleMatrix)
	mux.HandleFunc("GET /api/stats/components", s.handleComponentStats)
	mux.HandleFunc("GET /api/analytics/flow", s.handleFlowAnalytics)

	// Market & Customer Discovery Insights (Issue #45)
	mux.HandleFunc("GET /api/discovery/insights", s.handleListDiscoveryInsights)
	mux.HandleFunc("POST /api/discovery/insights", s.handleCreateDiscoveryInsight)
	mux.HandleFunc("PATCH /api/discovery/insights/{key}", s.handleUpdateDiscoveryInsight)
	mux.HandleFunc("POST /api/discovery/insights/{key}/link-story", s.handleLinkDiscoveryStory)
	mux.HandleFunc("DELETE /api/discovery/insights/{key}/link-story/{storyKey}", s.handleUnlinkDiscoveryStory)
	mux.HandleFunc("POST /api/discovery/insights/{key}/create-story", s.handleCreateStoryFromInsight)
	mux.HandleFunc("GET /api/discovery/sync/diff", s.handleDiscoverySyncDiff)
	mux.HandleFunc("POST /api/discovery/sync/import", s.handleDiscoverySyncImport)
	mux.HandleFunc("POST /api/discovery/sync/export", s.handleDiscoverySyncExport)

	// Periodic AI Market Monitoring & Product Value Diagnosis (Issue #50)
	mux.HandleFunc("GET /api/discovery/watchlists", s.handleListMarketWatchlists)
	mux.HandleFunc("POST /api/discovery/watchlists", s.handleCreateMarketWatchlist)
	mux.HandleFunc("PUT /api/discovery/watchlists/{id}", s.handleUpdateMarketWatchlist)
	mux.HandleFunc("DELETE /api/discovery/watchlists/{id}", s.handleDeleteMarketWatchlist)
	mux.HandleFunc("POST /api/discovery/watchlists/{id}/run", s.handleRunMarketWatchlist)
	mux.HandleFunc("GET /api/discovery/signals", s.handleListMarketSignals)
	mux.HandleFunc("POST /api/discovery/voices", s.handleCreateCustomerVoice)
	mux.HandleFunc("GET /api/discovery/diagnosis/reports", s.handleListValueDiagnosisReports)
	mux.HandleFunc("POST /api/discovery/diagnosis/run", s.handleRunValueDiagnosis)
	mux.HandleFunc("GET /api/github/repos", s.handleListRepos)
	mux.HandleFunc("POST /api/github/repos", s.handleUpsertRepo)
	mux.HandleFunc("DELETE /api/github/repos/{id}", s.handleDeleteRepo)
	mux.HandleFunc("POST /api/github/sync", s.handleSyncGitHub)
	mux.HandleFunc("POST /api/github/mock", s.handleToggleGitHubMock)

	// GitHub Workspace: Issues, Projects v2, Milestones, Releases (SPEC-021, SPEC-022)
	mux.HandleFunc("GET /api/github/workspace/overview", s.handleGitHubWorkspaceOverview)
	mux.HandleFunc("GET /api/github/issues", s.handleListGitHubIssues)
	mux.HandleFunc("POST /api/github/issues", s.handleCreateGitHubIssue)
	mux.HandleFunc("PATCH /api/github/issues/{number}", s.handleUpdateGitHubIssue)
	mux.HandleFunc("POST /api/github/issues/{number}/close", s.handleCloseGitHubIssue)
	mux.HandleFunc("GET /api/github/projects", s.handleListGitHubProjects)
	mux.HandleFunc("POST /api/github/projects/items", s.handleAddProjectItem)
	mux.HandleFunc("PATCH /api/github/projects/items/status", s.handleUpdateProjectItemStatus)
	mux.HandleFunc("DELETE /api/github/projects/items", s.handleDeleteProjectItem)
	mux.HandleFunc("GET /api/github/milestones", s.handleListGitHubMilestones)
	mux.HandleFunc("POST /api/github/milestones", s.handleCreateGitHubMilestone)
	mux.HandleFunc("PATCH /api/github/milestones/{number}", s.handleUpdateGitHubMilestone)
	mux.HandleFunc("DELETE /api/github/milestones/{number}", s.handleDeleteGitHubMilestone)
	mux.HandleFunc("GET /api/github/releases", s.handleListGitHubReleases)
	mux.HandleFunc("POST /api/github/releases/notes-preview", s.handleReleaseNotesPreview)
	mux.HandleFunc("POST /api/github/releases", s.handleCreateGitHubRelease)
	mux.HandleFunc("GET /api/evidence-pack", s.handleExportEvidencePack)

	// Release Strategy Metadata & Coverage Diagnostics (Issue #47)
	mux.HandleFunc("GET /api/release-strategies", s.handleListReleaseStrategies)
	mux.HandleFunc("PUT /api/release-strategies/{number}", s.handleUpsertReleaseStrategy)
	mux.HandleFunc("DELETE /api/release-strategies/{number}", s.handleDeleteReleaseStrategy)
	mux.HandleFunc("GET /api/strategy/coverage-diagnostics", s.handleStrategyCoverageDiagnostics)

	// Hybrid Implementation Runner
	mux.HandleFunc("GET /api/runner/jobs", s.handleListImplJobs)
	mux.HandleFunc("GET /api/runner/jobs/{id}", s.handleGetImplJob)
	mux.HandleFunc("POST /api/runner/jobs/{id}/cancel", s.handleCancelImplJob)
	mux.HandleFunc("GET /api/runner/prompt/{key}", s.handlePreviewPrompt)
	mux.HandleFunc("POST /api/runner/start", s.handleStartRunner)
	mux.HandleFunc("POST /api/runner/start/stream", s.handleStartRunnerStream)
	mux.HandleFunc("GET /api/runner/jobs/{id}/stream", s.handleStreamRunnerJob)

	// AI / GitHub Copilot SDK Config, Connection Test & Contextual Chat (SPEC-018)
	mux.HandleFunc("GET /api/ai/config", s.handleGetAIConfig)
	mux.HandleFunc("POST /api/ai/config", s.handleUpdateAIConfig)
	mux.HandleFunc("POST /api/ai/test", s.handleTestAI)
	mux.HandleFunc("POST /api/ai/chat", s.handleAIChat)
	mux.HandleFunc("POST /api/ai/chat/stream", s.handleAIChatStream)
	mux.HandleFunc("POST /api/mcp", s.handleMCP)
	mux.HandleFunc("GET /api/ai/session", s.handleGetAISession)
	mux.HandleFunc("POST /api/ai/session/connect", s.handleConnectAISession)
	mux.HandleFunc("POST /api/ai/session/disconnect", s.handleDisconnectAISession)
	mux.HandleFunc("GET /api/auth/github/login", s.handleGitHubOAuthLogin)
	mux.HandleFunc("GET /api/auth/github/callback", s.handleGitHubOAuthCallback)
	mux.HandleFunc("GET /api/ai/models", s.handleListAIModels)
	mux.HandleFunc("POST /api/ai/session/model", s.handleUpdateAISessionModel)

	// Admin RBAC (SPEC-019)
	mux.HandleFunc("GET /api/admin/status", s.handleAdminStatus)
	mux.HandleFunc("POST /api/admin/login", s.handleAdminLogin)
	mux.HandleFunc("POST /api/admin/logout", s.handleAdminLogout)

	// Optional API-only demo seed endpoint (excluded from production UI navigation)
	mux.HandleFunc("POST /api/demo/seed", s.handleDemoSeed)
}

func currentUser(r *http.Request) string {
	if u := strings.TrimSpace(r.Header.Get("X-Demi-User")); u != "" {
		return u
	}
	return "demiurge-operator"
}

// @relation(SPEC-016)
// evaluateGitHubHealth returns whether GitHub polling is ready and a concrete Japanese reason when unconfigured.
func evaluateGitHubHealth(tokenSet bool, repoCount int) (configured bool, reason string) {
	switch {
	case !tokenSet && repoCount == 0:
		return false, "環境変数 GITHUB_TOKEN（または .env / demi.yaml の github_token）が未検出で、監視リポジトリも未登録です"
	case !tokenSet:
		return false, "環境変数 GITHUB_TOKEN（または .env / demi.yaml の github_token）が未検出です"
	case repoCount == 0:
		return false, "監視対象リポジトリが未登録です（設定モーダルからリポジトリを追加してください）"
	default:
		return true, ""
	}
}

// @relation(SPEC-016)
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	repoCount := 0
	if s.Store != nil {
		if repos, err := s.Store.ListGitHubRepos(r.Context()); err == nil {
			repoCount = len(repos)
		}
	}
	mockMode := s.isGitHubMockMode()
	tokenSet := strings.TrimSpace(s.GHToken) != "" || mockMode
	effectiveRepoCount := repoCount
	if mockMode && effectiveRepoCount == 0 {
		effectiveRepoCount = 1
	}
	ghConfigured, ghReason := evaluateGitHubHealth(tokenSet, effectiveRepoCount)
	if mockMode {
		ghReason = "モックモードで動作中（" + github.MockDefaultOwner + "/" + github.MockDefaultRepo + "）"
	}

	sess := s.buildAISessionStatus(r)
	aiConfigured := sess.EffectiveScope == "personal" || sess.EffectiveScope == "team"
	aiReason := sess.TeamReason
	switch sess.EffectiveScope {
	case "personal":
		aiReason = fmt.Sprintf("個人セッション（%s）で接続中", sess.Login)
	case "team":
		aiReason = "チーム共通 AI で利用中（個人ログイン不要）"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":            "ok",
		"ai_provider":       sess.EffectiveProvider,
		"ai_configured":     aiConfigured,
		"ai_scope":          sess.EffectiveScope,
		"ai_login":          sess.Login,
		"ai_reason":         aiReason,
		"github_configured": ghConfigured,
		"github_mock_mode":  mockMode,
		"github_token_set":  tokenSet,
		"github_repo_count": effectiveRepoCount,
		"github_reason":     ghReason,
		"specs_dir":         s.maskedPathForRequest(r, s.SpecsDir),
		"specs_loaded":      s.SpecsLoaded,
		"repo_root":         s.maskedPathForRequest(r, s.RepoRoot),
	})
}

func (s *Server) handleGetAssurance(w http.ResponseWriter, r *http.Request) {
	if s.Assurance == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("assurance engine not initialized"))
		return
	}
	rawJSON, etag, err := s.Assurance.BuildReportJSON(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if etag != "" {
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, no-cache")
		if etagMatchesIfNoneMatch(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(rawJSON)
	_, _ = w.Write([]byte{'\n'})
}

func etagMatchesIfNoneMatch(headerVal, etag string) bool {
	raw := strings.TrimSpace(headerVal)
	if raw == "" || etag == "" {
		return false
	}
	if raw == "*" {
		return true
	}
	for _, part := range strings.Split(raw, ",") {
		cand := strings.TrimSpace(part)
		if cand == etag {
			return true
		}
	}
	return false
}

func (s *Server) handleRunAssuranceVerify(w http.ResponseWriter, r *http.Request) {
	if s.Assurance == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("assurance engine not initialized"))
		return
	}
	if err := s.Assurance.RunLiveVerification(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	rep, err := s.Assurance.BuildReport(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// @relation(SPEC-010)
// @relation(SPEC-014)
func (s *Server) handleGetAssuranceTrends(w http.ResponseWriter, r *http.Request) {
	if s.Assurance == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("assurance engine not initialized"))
		return
	}
	limit := 30
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	trends, err := s.Assurance.BuildTrends(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, trends)
}

func (s *Server) handleLintEARS(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SpecKey string `json:"spec_key"`
		BodyMD  string `json:"body_md"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, verify.ParseAndLintEARS(req.SpecKey, req.BodyMD))
}

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := s.Store.ListItems(r.Context(), q.Get("type"), q.Get("status"), q.Get("component"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ItemType  string `json:"item_type"`
		Title     string `json:"title"`
		BodyMD    string `json:"body_md"`
		Status    string `json:"status"`
		Component string `json:"component"`
		Priority  int    `json:"priority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.ItemType == "" || req.Title == "" {
		writeErr(w, http.StatusBadRequest, errors.New("item_type and title are required"))
		return
	}
	created, err := s.Store.CreateItem(r.Context(), db.Item{
		ItemType:  req.ItemType,
		Title:     req.Title,
		BodyMD:    req.BodyMD,
		Status:    req.Status,
		Component: req.Component,
		Priority:  req.Priority,
		CreatedBy: currentUser(r),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetItem(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	it, err := s.Store.GetItemByKey(r.Context(), key)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	links, _ := s.Store.ListLinksForItem(r.Context(), it.ID)
	checks, _ := s.Store.ListConsistencyChecksForItem(r.Context(), it.ID)

	resp := map[string]any{
		"item":   it,
		"links":  links,
		"checks": checks,
	}
	if it.ItemType == "spec" {
		earsLint := verify.ParseAndLintEARS(it.Key, it.BodyMD)
		resp["ears"] = earsLint
		if s.Assurance != nil {
			impls, tests := s.Assurance.GetSpecEvidence(it.Key)
			resp["implementations"] = impls
			resp["tests"] = tests
			resp["ac_coverage"] = verify.ComputeACCoverage(earsLint, impls, tests)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var req struct {
		Title      string `json:"title"`
		BodyMD     string `json:"body_md"`
		Status     string `json:"status"`
		Component  string `json:"component"`
		Priority   int    `json:"priority"`
		ChangeNote string `json:"change_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.Store.UpdateItem(r.Context(), key, req.Title, req.BodyMD, req.Status, req.Component, req.Priority, currentUser(r), req.ChangeNote)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListItemRevisions(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	it, err := s.Store.GetItemByKey(r.Context(), key)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	revs, err := s.Store.ListItemRevisions(r.Context(), it.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, revs)
}

func (s *Server) handleRollbackItemRevision(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("version must be a positive integer"))
		return
	}

	var req struct {
		ChangeNote string `json:"change_note"`
	}
	if r.Body != nil {
		if decErr := json.NewDecoder(r.Body).Decode(&req); decErr != nil && !errors.Is(decErr, io.EOF) {
			writeErr(w, http.StatusBadRequest, decErr)
			return
		}
	}

	updated, newVer, err := s.Store.RollbackItemToRevision(r.Context(), key, version, currentUser(r), req.ChangeNote)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"item":                  updated,
		"restored_from_version": version,
		"new_version":           newVer,
	})
}

// @relation(SPEC-019)
func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	actor, ok := s.requireAdmin(w, r, "item.delete", key)
	if !ok {
		return
	}
	if err := s.Store.DeleteItem(r.Context(), key); errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "item.delete", key, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"deleted": key})
}

func (s *Server) handleSearchItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	items, err := s.Store.SearchSimilar(r.Context(), q, 15)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleTraceItem(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	items, err := s.Store.TraceDown(r.Context(), key)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourceKey string `json:"source_key"`
		TargetKey string `json:"target_key"`
		LinkType  string `json:"link_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	src, err := s.Store.GetItemByKey(r.Context(), req.SourceKey)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("source_key not found"))
		return
	}
	dst, err := s.Store.GetItemByKey(r.Context(), req.TargetKey)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("target_key not found"))
		return
	}
	if req.LinkType == "" {
		req.LinkType = "derives_from"
	}
	if err := s.Store.CreateLink(r.Context(), src.ID, dst.ID, req.LinkType, currentUser(r)); err != nil {
		if errors.Is(err, db.ErrCycleDetected) {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "linked"})
}

// @relation(SPEC-002)
func (s *Server) handleDeleteLink(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("invalid link id"))
		return
	}
	if err := s.Store.DeleteLink(r.Context(), id); errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleListGrillSessions(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListGrillSessions(r.Context(), 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGrillTriage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RawInput string `json:"raw_input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.Grill.StartTriage(r.Context(), req.RawInput, currentUser(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleGetGrillSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, err := s.Store.GetGrillSession(r.Context(), id)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	msgs, _ := s.Store.ListGrillMessages(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{
		"session":  sess,
		"messages": msgs,
	})
}

func (s *Server) handleGrillAnswer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Answer      string `json:"answer"`
		ForceFinish bool   `json:"force_finish"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.Grill.AnswerGrill(r.Context(), id, req.Answer, currentUser(r), req.ForceFinish)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGrillDraft(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := s.Grill.GenerateDraft(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGrillApprove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var override ai.DraftOutput
	_ = json.NewDecoder(r.Body).Decode(&override)
	var opt *ai.DraftOutput
	if len(override.Items) > 0 {
		opt = &override
	}
	res, err := s.Grill.ApproveDraft(r.Context(), id, currentUser(r), opt)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMatrix(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.GetTraceMatrix(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if s.Assurance != nil {
		rows = s.Assurance.EnrichTraceMatrix(r.Context(), rows)
	}
	if s.isGitHubMockMode() {
		rows = enrichMatrixWithMockPRs(rows)
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) handleComponentStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.Store.GetComponentStats(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if s.Assurance != nil {
		stats = s.Assurance.EnrichComponentStats(r.Context(), stats)
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) maskedPathForRequest(r *http.Request, raw string) string {
	if s.adminAuth().Status(r).CanManage {
		return raw
	}
	return ""
}

func (s *Server) handleListRepos(w http.ResponseWriter, r *http.Request) {
	repos, err := s.Store.ListGitHubRepos(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !s.adminAuth().Status(r).CanManage {
		for i := range repos {
			repos[i].LocalPath = ""
		}
	}
	writeJSON(w, http.StatusOK, repos)
}

func (s *Server) handleUpsertRepo(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "github.repo.add", "github_repos")
	if !ok {
		return
	}
	var req struct {
		Owner         string `json:"owner"`
		Repo          string `json:"repo"`
		DefaultBranch string `json:"default_branch"`
		LocalPath     string `json:"local_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Owner == "" || req.Repo == "" {
		writeErr(w, http.StatusBadRequest, errors.New("owner and repo are required"))
		return
	}
	gr, err := s.Store.UpsertGitHubRepo(r.Context(), req.Owner, req.Repo, req.DefaultBranch, req.LocalPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.invalidateGitHubOverviewCache()
	logging.Audit(r.Context(), actor, "github.repo.add", req.Owner+"/"+req.Repo, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, gr)
}

// @relation(SPEC-019)
func (s *Server) handleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimSpace(r.PathValue("id"))
	actor, ok := s.requireAdmin(w, r, "github.repo.delete", "repo:"+idStr)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("invalid repository id"))
		return
	}
	gr, err := s.Store.DeleteGitHubRepo(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.invalidateGitHubOverviewCache()
	logging.Audit(r.Context(), actor, "github.repo.delete", gr.Owner+"/"+gr.Repo, "success", "repo_id", id, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "repo": gr})
}

func (s *Server) handleSyncGitHub(w http.ResponseWriter, _ *http.Request) {
	s.invalidateGitHubOverviewCache()
	if s.isGitHubMockMode() {
		writeJSON(w, http.StatusOK, map[string]string{"status": "sync_started", "mode": "mock"})
		return
	}
	if s.Poller != nil {
		go s.Poller.PollAll(context.Background())
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sync_started"})
}

func (s *Server) handleListImplJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.Store.ListImplJobs(r.Context(), 30)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func (s *Server) handlePreviewPrompt(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	spec, prompt, err := s.Runner.BuildPrompt(r.Context(), key)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"spec": spec, "prompt": prompt})
}

// @relation(SPEC-019)
func (s *Server) handleGetImplJob(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	job, err := s.Store.GetImplJob(r.Context(), id)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// @relation(SPEC-019)
func (s *Server) handleCancelImplJob(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	actor, ok := s.requireAdmin(w, r, "runner.cancel", id)
	if !ok {
		return
	}
	if s.Runner == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("runner not initialized"))
		return
	}
	canceled := s.Runner.CancelJob(id)
	logging.Audit(r.Context(), actor, "runner.cancel", id, "success", "canceled", canceled, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":       id,
		"canceled": canceled,
	})
}

// @relation(SPEC-019, SPEC-023#AC-4)
func (s *Server) handleStartRunner(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "runner.start", "runner")
	if !ok {
		return
	}
	if s.Runner == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("runner not initialized"))
		return
	}
	var req runner.RunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	req.StartedBy = actor
	if cl, rel, scope, _, _ := s.resolveAIForRequest(r); scope == "personal" {
		if execAgent, isAgent := cl.(ai.AgentExecutor); isAgent {
			req.AgentOverride = execAgent
		}
		rel()
	} else {
		rel()
	}
	job, err := s.Runner.StartAsync(s.baseContext(), req)
	if err != nil {
		switch {
		case errors.Is(err, runner.ErrInvalidRunnerMode):
			writeErr(w, http.StatusBadRequest, err)
		case errors.Is(err, db.ErrNotFound):
			writeErr(w, http.StatusNotFound, err)
		default:
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	logging.Audit(r.Context(), actor, "runner.start", req.SpecKey, "success", "mode", req.Mode, "job_id", job.ID, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusAccepted, job)
}

// @relation(SPEC-019)
// handleDemoSeed はAPIテスト用シードエンドポイント（UIメインナビからは除外）
func (s *Server) handleDemoSeed(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "demo.seed", "demo_seed")
	if !ok {
		return
	}
	ctx := r.Context()
	user := actor

	req1, err := s.Store.CreateItem(ctx, db.Item{
		ItemType: "req", Title: "設定ファイル読み込みの耐障害性向上", Component: "config", Priority: 1, Status: "approved", CreatedBy: user,
		BodyMD: "起動時の設定ファイル読み込み失敗・タイムアウトに対して明確なリトライ制御とエラー終了を定義する。",
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	spec1, err := s.Store.CreateItem(ctx, db.Item{
		ItemType: "spec", Title: "設定ファイル読み込みとリトライ制御", Component: "config", Priority: 1, Status: "approved", CreatedBy: user,
		BodyMD: "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** 起動時にローカルの `config.json` が存在するとき\n- **対象:** 設定ローダー\n- **事後条件:** 設定値を適用する\n\n### AC-2 (Unwanted behavior)\n- **事前条件:** 読み込みが5秒でタイムアウトしたとき\n- **対象:** 設定ローダー\n- **事後条件:** 最大3回リトライし、すべて失敗した時点で終了コード1で終了する",
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	adr1, _ := s.Store.CreateItem(ctx, db.Item{
		ItemType: "adr", Title: "設定読み込み失敗時の終了コード方針", Component: "config", Priority: 3, Status: "approved", CreatedBy: user,
		BodyMD: "サイレントフォールバックを避け、終了コード1で即時停止する。",
	})
	_ = s.Store.CreateLink(ctx, spec1.ID, req1.ID, "derives_from", user)
	_ = s.Store.CreateLink(ctx, spec1.ID, adr1.ID, "decided_by", user)

	repo, _ := s.Store.UpsertGitHubRepo(ctx, "example-org", "demiurge-demo", "main", "")
	now := time.Now().UTC()
	res1, _ := s.Store.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO github_pull_requests (repo_id, pr_number, title, body, html_url, state, head_sha, ci_status, updated_at_gh)
		VALUES (?, 101, 'feat(config): retry loader', ?, 'https://github.com/example-org/demiurge-demo/pull/101', 'open', 'a1b2c3d4e5f6', 'success', ?)`,
		repo.ID, "Implements: "+spec1.Key, now)
	pr1ID, _ := res1.LastInsertId()
	if pr1ID > 0 {
		_ = s.Store.LinkItemPR(ctx, spec1.ID, pr1ID, "pr_body")
		det1, _ := json.Marshal(verify.VerificationDetails{
			Structural: verify.StructuralResult{Status: "ok", Summary: "実装証跡 1件 + テスト保証 1件（" + spec1.Key + " 確認済）", ImplFiles: []string{"internal/config/loader.go"}, TestFiles: []string{"internal/config/loader_test.go"}},
			Behavioral: verify.BehavioralResult{Status: "success", Summary: "全CIパス (2件)", Checks: []github.CheckDetail{{Name: "go test", Status: "completed", Conclusion: "success"}, {Name: "vet", Status: "completed", Conclusion: "success"}}},
			Semantic: &ai.SemanticVerifyOutput{
				Verdict: "inconsistent",
				Summary: "AC-2の終了コード仕様（1）と実装（os.Exit(2)）に不整合があります。",
				ACChecks: []ai.SemanticACCheck{
					{ACID: "AC-1", Status: "pass", File: "internal/config/loader.go", Line: 24, TestFunc: "TestLoadConfig_Success", Reason: "config.json読み込みと適用を確認"},
					{ACID: "AC-2", Status: "fail", File: "internal/config/loader.go", Line: 57, TestFunc: "TestLoadConfig_Timeout", Reason: "仕様では終了コード1だが実装が os.Exit(2) になっている"},
				},
				UndocumentedChanges: []string{"環境変数 DEBUG_SKIP_TIMEOUT が仕様未記載のまま追加されている"},
			},
		})
		_, _ = s.Store.SaveConsistencyCheck(ctx, db.ConsistencyCheck{
			ItemID: spec1.ID, PRID: pr1ID, CheckedSHA: "a1b2c3d4e5f6", Verdict: "inconsistent",
			Summary: "AC-2の終了コード仕様（1）と実装（os.Exit(2)）に不整合があります。", DetailsJSON: string(det1),
		})
	}

	logging.Audit(ctx, actor, "demo.seed", "demo_seed", "success", "spec_key", spec1.Key, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"status": "seeded", "specs": []string{spec1.Key}})
}

// @relation(SPEC-018)
func (s *Server) handleGetAIConfig(w http.ResponseWriter, _ *http.Request) {
	desc := ai.DescribeClient(s.ensureAIManager().Current())
	writeJSON(w, http.StatusOK, desc)
}

// @relation(SPEC-018)
func (s *Server) handleUpdateAIConfig(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "ai.team_config.update", "team_ai")
	if !ok {
		return
	}
	var in ai.ProviderConfig
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	s.aiConfigMu.Lock()
	defer s.aiConfigMu.Unlock()

	providerNorm := ai.NormalizeProvider(in.Provider)

	s.aiMu.RLock()
	var existingTok string
	if s.aiTokens != nil {
		existingTok = s.aiTokens[providerNorm]
	}
	if existingTok == "" && (providerNorm == "copilot-sdk" || providerNorm == "http") {
		existingTok = s.aiToken
		if existingTok == "" {
			existingTok = s.GHToken
		}
	}
	s.aiMu.RUnlock()

	cl, desc, err := ai.BuildClientFromConfig(in, existingTok)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	if s.Store != nil {
		sanitized := ai.SanitizeForPersistence(desc)
		raw, mErr := json.Marshal(sanitized)
		if mErr != nil {
			if closer, ok := cl.(io.Closer); ok && closer != nil {
				_ = closer.Close()
			}
			writeErr(w, http.StatusInternalServerError, mErr)
			return
		}
		if pErr := s.Store.SetAppSetting(r.Context(), teamAIConfigSettingKey, string(raw)); pErr != nil {
			if closer, ok := cl.(io.Closer); ok && closer != nil {
				_ = closer.Close()
			}
			writeErr(w, http.StatusInternalServerError, pErr)
			return
		}
	}

	mgr := s.ensureAIManager()
	s.aiMu.Lock()
	s.aiMgrSwapped = true
	if tok := strings.TrimSpace(in.Token); tok != "" {
		if s.aiTokens == nil {
			s.aiTokens = make(map[string]string)
		}
		s.aiTokens[desc.Provider] = tok
		if desc.Provider == "copilot-sdk" || desc.Provider == "http" {
			s.aiToken = tok
		}
	}
	s.aiMu.Unlock()

	mgr.Swap(cl)
	logging.Audit(r.Context(), actor, "ai.team_config.update", desc.ActiveName, "success", "provider", desc.Provider, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, desc)
}

// @relation(SPEC-018)
func (s *Server) handleTestAI(w http.ResponseWriter, r *http.Request) {
	cl, release, scope, _, _ := s.resolveAIForRequest(r)
	defer release()
	if cl == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("AI client not initialized"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	start := time.Now()
	reply, err := cl.Complete(ctx, "PHASE:CHAT\nYou are Demiurge AI assistant. Reply concisely in Japanese.", "接続テストです。正常に応答できるか1行で返答してください。")
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"provider":   cl.Name(),
			"latency_ms": elapsed,
			"error":      err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"provider":   cl.Name(),
		"scope":      scope,
		"latency_ms": elapsed,
		"reply":      strings.TrimSpace(reply),
	})
}

type aiChatRequest struct {
	Message     string `json:"message"`
	ActiveTab   string `json:"active_tab"`
	SelectedKey string `json:"selected_key"`
	History     []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"history"`
}

func (s *Server) buildAIChatPrompt(ctx context.Context, req aiChatRequest, msg string) (sysPrompt, userPrompt, contextLabel string) {
	var ctxParts []string
	contextLabel = "ワークスペース全体"
	if req.ActiveTab != "" {
		ctxParts = append(ctxParts, "現在の画面タブ: "+req.ActiveTab)
	}
	if s.Store != nil && strings.TrimSpace(req.SelectedKey) != "" {
		if item, err := s.Store.GetItemByKey(ctx, strings.TrimSpace(req.SelectedKey)); err == nil {
			contextLabel = fmt.Sprintf("%s (%s)", item.Key, item.Title)
			ctxParts = append(ctxParts, fmt.Sprintf("選択中アイテム: %s [%s / %s]\nタイトル: %s\n本文:\n%s",
				item.Key, item.ItemType, item.Status, item.Title, item.BodyMD))
		}
	}
	if s.Assurance != nil {
		if rep, err := s.Assurance.BuildReport(ctx); err == nil {
			ctxParts = append(ctxParts, fmt.Sprintf("品質保証サマリー: スコア %.1f%% / STORY %d / REQ %d / SPEC %d / EARS準拠 %d/%d / 実装カバレッジ %d/%d / 実測テストPASS %d/%d",
				rep.Summary.AssuranceScore, rep.Summary.TotalStories, rep.Summary.TotalReqs, rep.Summary.TotalSpecs,
				rep.Summary.EARSValidSpecs, rep.Summary.TotalSpecs, rep.Summary.ImplCovered, rep.Summary.TotalSpecs,
				rep.Summary.LiveTestsPassed, rep.Summary.LiveTestsTotal))
		}
	}

	var conv strings.Builder
	for _, h := range req.History {
		if strings.TrimSpace(h.Content) == "" {
			continue
		}
		conv.WriteString(h.Role)
		conv.WriteString(": ")
		conv.WriteString(h.Content)
		conv.WriteString("\n")
	}
	userPrompt = msg
	if len(ctxParts) > 0 || conv.Len() > 0 {
		userPrompt = fmt.Sprintf("%s\n\n---\n[Workspace Context]\n%s\n\n[Recent Conversation]\n%s",
			msg, strings.Join(ctxParts, "\n\n"), conv.String())
	}
	sysPrompt = "PHASE:CHAT\nあなたは Demiurge（品質保証プラットフォーム）の組み込み AI アシスタントです。提供された仕様・ストーリー・品質保証サマリーに基づき、具体的かつ簡潔に日本語 Markdown で回答してください。"
	return sysPrompt, userPrompt, contextLabel
}

// @relation(SPEC-018)
func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	var req aiChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		writeErr(w, http.StatusBadRequest, errors.New("message is required"))
		return
	}

	cl, release, scope, login, _ := s.resolveAIForRequest(r)
	defer release()
	sysPrompt, userPrompt, contextLabel := s.buildAIChatPrompt(r.Context(), req, msg)

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	reply, err := cl.Complete(ctx, sysPrompt, userPrompt)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"reply":         strings.TrimSpace(reply),
		"provider":      cl.Name(),
		"scope":         scope,
		"login":         login,
		"context_label": contextLabel,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// @relation(SPEC-008)
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	mcpSrv := mcp.NewServer(s.Store, s.Assurance, s.SpecsDir, s.RepoRoot)
	mcpSrv.ServeHTTP(w, r)
}

// @relation(SPEC-003)
// @relation(SPEC-008)
// @relation(SPEC-009)
// @relation(SPEC-010)
func (s *Server) handleOnboardAnalyze(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RepoRoot string `json:"repo_root"`
		UseAI    *bool  `json:"use_ai"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	baseRoot := strings.TrimSpace(s.RepoRoot)
	if baseRoot == "" {
		baseRoot = "."
	}
	absBase, err := filepath.Abs(baseRoot)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("resolve server repo root: %w", err))
		return
	}
	targetRoot := absBase
	if reqRoot := strings.TrimSpace(req.RepoRoot); reqRoot != "" {
		candidate := reqRoot
		if !filepath.IsAbs(candidate) {
			candidate = filepath.Join(absBase, candidate)
		}
		absCandidate, absErr := filepath.Abs(candidate)
		if absErr != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid repo_root: %w", absErr))
			return
		}
		rel, relErr := filepath.Rel(absBase, absCandidate)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			writeErr(w, http.StatusBadRequest, errors.New("repo_root must stay within the configured repository root"))
			return
		}
		targetRoot = absCandidate
	}

	var client ai.Client
	var release func()
	if req.UseAI == nil || *req.UseAI {
		client, release = s.ensureAIManager().Acquire()
		defer release()
	}

	rep, err := verify.RunReverseOnboarding(r.Context(), client, targetRoot)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// @relation(SPEC-004)
// @relation(SPEC-019)
func (s *Server) handleOnboardSaveDrafts(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "onboard.save_drafts", "items")
	if !ok {
		return
	}
	var rep verify.OnboardReport
	if err := json.NewDecoder(r.Body).Decode(&rep); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := verify.SaveOnboardDraftsToStore(r.Context(), s.Store, rep, actor)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "onboard.save_drafts", "items", "success", "count", len(saved), "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]any{
		"saved_count": len(saved),
		"items":       saved,
	})
}
