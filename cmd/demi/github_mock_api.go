package main

import (
	"encoding/json"
	"net/http"
	"time"

	"demiurge/internal/db"
	"demiurge/internal/github"
	"demiurge/internal/logging"
)

// @relation(SPEC-021)
// @relation(SPEC-022)

func (s *Server) isGitHubMockMode() bool {
	s.ghMockMu.RLock()
	defer s.ghMockMu.RUnlock()
	return s.ghMockMode
}

func (s *Server) ensureMockWorkspaceClient() *github.MockWorkspaceClient {
	s.ghMockMu.Lock()
	defer s.ghMockMu.Unlock()
	if s.ghMockClient == nil {
		s.ghMockClient = github.NewMockWorkspaceClient()
	}
	return s.ghMockClient
}

func (s *Server) setGitHubMockMode(enabled, reset bool) {
	s.ghMockMu.Lock()
	defer s.ghMockMu.Unlock()
	s.ghMockMode = enabled
	if enabled {
		if s.ghMockClient == nil {
			s.ghMockClient = github.NewMockWorkspaceClient()
		} else if reset {
			s.ghMockClient.Reset()
		}
	}
}

// @relation(SPEC-019)
func (s *Server) handleToggleGitHubMock(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "github.mock.toggle", "github_mock")
	if !ok {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
		Reset   bool  `json:"reset"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	nextEnabled := s.isGitHubMockMode()
	if req.Enabled != nil {
		nextEnabled = *req.Enabled
	}
	s.setGitHubMockMode(nextEnabled, req.Reset)

	repoCount := 0
	if s.Store != nil {
		if repos, err := s.Store.ListGitHubRepos(r.Context()); err == nil {
			repoCount = len(repos)
		}
	}
	if nextEnabled && repoCount == 0 {
		repoCount = 1
	}

	logging.Audit(r.Context(), actor, "github.mock.toggle", "github_mock", "success", "enabled", nextEnabled, "reset", req.Reset, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{
		"github_mock_mode":  nextEnabled,
		"github_configured": nextEnabled || (s.GHToken != "" && repoCount > 0),
		"github_repo_count": repoCount,
		"mock_repo":         github.MockDefaultOwner + "/" + github.MockDefaultRepo,
	})
}

// enrichMatrixWithMockPRs overlays realistic mock PR / CI / AI Semantic Verification results
// onto selected TraceMatrix rows when GitHub Mock Mode is active, without mutating SQLite.
func enrichMatrixWithMockPRs(rows []db.TraceMatrixRow) []db.TraceMatrixRow {
	now := time.Now().UTC()
	out := make([]db.TraceMatrixRow, len(rows))
	copy(out, rows)

	for i := range out {
		switch out[i].SpecKey {
		case "SPEC-021":
			out[i].PRNumber = 42
			out[i].PRURL = "https://github.com/" + github.MockDefaultOwner + "/" + github.MockDefaultRepo + "/pull/42"
			details, _ := json.Marshal(map[string]any{
				"structural": map[string]any{
					"status":     "ok",
					"summary":    "EARS PASS (3件の条件を検証済) / 実装証跡 3件 / テスト保証 2件",
					"impl_files": []string{"internal/github/workspace.go", "cmd/demi/github_workspace_api.go", "frontend/src/components/TasksReleasesTab.svelte"},
					"test_files": []string{"internal/github/workspace_test.go", "cmd/demi/github_workspace_api_test.go"},
				},
				"behavioral": map[string]any{
					"status":  "success",
					"summary": "GitHub Actions CI PASS (3/3 checks)",
					"checks": []map[string]string{
						{"name": "go test -count=1 ./...", "status": "completed", "conclusion": "success"},
						{"name": "frontend / oxlint + svelte-check + vitest", "status": "completed", "conclusion": "success"},
						{"name": "playwright e2e (chromium)", "status": "completed", "conclusion": "success"},
					},
				},
				"semantic": map[string]any{
					"verdict": "consistent",
					"ac_checks": []map[string]any{
						{"ac_id": "AC-1", "status": "pass", "file": "internal/github/workspace.go", "line": 248, "test_func": "TestRESTClientIssuesCRUD", "reason": "Issues 一覧から PR を除外し、本文・タイトルから仕様キーを自動抽出しています。"},
						{"ac_id": "AC-2", "status": "pass", "file": "cmd/demi/github_workspace_api.go", "line": 310, "test_func": "TestGitHubWorkspaceOverviewAndCRUD", "reason": "作成・更新・クローズ（completed/not_planned）が REST API 経由で実装されています。"},
						{"ac_id": "AC-3", "status": "pass", "file": "internal/github/workspace.go", "line": 680, "test_func": "TestRESTClientProjectsV2ScopeGraceful", "reason": "Projects v2 のスコープ不足時に ErrProjectScopeMissing で安全に縮退します。"},
					},
					"undocumented_changes": []string{},
				},
			})
			out[i].CIStatus = "success"
			out[i].LatestCheck = &db.ConsistencyCheck{
				ID:          9001,
				ItemID:      out[i].SpecID,
				ItemKey:     out[i].SpecKey,
				PRNumber:    42,
				PRURL:       out[i].PRURL,
				CheckedSHA:  "a1b2c3d4e5f6",
				Verdict:     "consistent",
				Summary:     "GitHub Actions CI PASS / AI 照合 整合済",
				DetailsJSON: string(details),
				CheckedAt:   now,
			}

		case "SPEC-022":
			out[i].PRNumber = 42
			out[i].PRURL = "https://github.com/" + github.MockDefaultOwner + "/" + github.MockDefaultRepo + "/pull/42"
			details, _ := json.Marshal(map[string]any{
				"structural": map[string]any{
					"status":     "ok",
					"summary":    "EARS PASS (3件の条件を検証済) / 実装証跡 3件 / テスト保証 2件",
					"impl_files": []string{"internal/github/workspace.go", "cmd/demi/github_workspace_api.go", "frontend/src/components/TasksReleasesTab.svelte"},
					"test_files": []string{"internal/github/workspace_test.go", "cmd/demi/github_workspace_api_test.go"},
				},
				"behavioral": map[string]any{
					"status":  "success",
					"summary": "GitHub Actions CI PASS (3/3 checks)",
					"checks": []map[string]string{
						{"name": "go test -count=1 ./...", "status": "completed", "conclusion": "success"},
						{"name": "frontend / oxlint + svelte-check + vitest", "status": "completed", "conclusion": "success"},
					},
				},
				"semantic": map[string]any{
					"verdict": "consistent",
					"ac_checks": []map[string]any{
						{"ac_id": "AC-1", "status": "pass", "file": "internal/github/workspace.go", "line": 420, "test_func": "TestRESTClientMilestonesAndReleases", "reason": "期日有無に応じて time_boxed / scope_boxed を自動判定しています。"},
						{"ac_id": "AC-2", "status": "pass", "file": "cmd/demi/github_workspace_api.go", "line": 220, "test_func": "TestGitHubWorkspaceOverviewAndCRUD", "reason": "マイルストーンごとに Issue 消化率と仕様検証 PASS 率の2指標を算出しています。"},
						{"ac_id": "AC-3", "status": "pass", "file": "cmd/demi/github_workspace_api.go", "line": 840, "test_func": "TestGitHubWorkspaceOverviewAndCRUD", "reason": "検証済仕様と完了 Issue から Markdown リリースノートを生成し Draft Release 作成に対応しています。"},
					},
					"undocumented_changes": []string{},
				},
			})
			out[i].CIStatus = "success"
			out[i].LatestCheck = &db.ConsistencyCheck{
				ID:          9002,
				ItemID:      out[i].SpecID,
				ItemKey:     out[i].SpecKey,
				PRNumber:    42,
				PRURL:       out[i].PRURL,
				CheckedSHA:  "a1b2c3d4e5f6",
				Verdict:     "consistent",
				Summary:     "GitHub Actions CI PASS / AI 照合 整合済",
				DetailsJSON: string(details),
				CheckedAt:   now,
			}

		case "SPEC-015":
			out[i].PRNumber = 43
			out[i].PRURL = "https://github.com/" + github.MockDefaultOwner + "/" + github.MockDefaultRepo + "/pull/43"
			details, _ := json.Marshal(map[string]any{
				"structural": map[string]any{
					"status":     "ok",
					"summary":    "EARS PASS (3件の条件を検証済) / 実装証跡 2件 / テスト保証 1件",
					"impl_files": []string{"frontend/src/components/TraceMatrixTab.svelte", "frontend/src/lib/matrixFilter.ts"},
					"test_files": []string{"internal/verify/ui_contract_test.go"},
				},
				"behavioral": map[string]any{
					"status":  "success",
					"summary": "GitHub Actions CI PASS (2/2 checks)",
					"checks": []map[string]string{
						{"name": "go test -count=1 ./...", "status": "completed", "conclusion": "success"},
						{"name": "playwright e2e (chromium)", "status": "completed", "conclusion": "success"},
					},
				},
				"semantic": map[string]any{
					"verdict": "warning",
					"ac_checks": []map[string]any{
						{"ac_id": "AC-1", "status": "pass", "file": "frontend/src/lib/matrixFilter.ts", "line": 42, "test_func": "TestTraceMatrixFilterAndResponsiveContract", "reason": "複数条件の AND フィルタリングと表示件数バッジが実装されています。"},
					},
					"undocumented_changes": []string{
						"TraceMatrixTab.svelte の列幅リサイズ状態の永続化キー変更（仕様への反映確認を推奨）",
					},
				},
			})
			out[i].CIStatus = "success"
			out[i].LatestCheck = &db.ConsistencyCheck{
				ID:          9003,
				ItemID:      out[i].SpecID,
				ItemKey:     out[i].SpecKey,
				PRNumber:    43,
				PRURL:       out[i].PRURL,
				CheckedSHA:  "9f8e7d6c5b4a",
				Verdict:     "warning",
				Summary:     "仕様未記載の変更を検知（要確認）",
				DetailsJSON: string(details),
				CheckedAt:   now,
			}
		}
	}
	return out
}
