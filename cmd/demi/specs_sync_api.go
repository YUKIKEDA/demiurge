package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"demiurge/internal/github"
	"demiurge/internal/logging"
	"demiurge/internal/verify"
)

func (s *Server) effectiveSpecsDir() string {
	if strings.TrimSpace(s.SpecsDir) != "" {
		return s.SpecsDir
	}
	return "specs"
}

func (s *Server) effectiveRepoRoot() string {
	if strings.TrimSpace(s.RepoRoot) != "" {
		return s.RepoRoot
	}
	return "."
}

func (s *Server) resolveGitHubAPI() github.API {
	if s.GHAPI != nil {
		return s.GHAPI
	}
	if s.Runner != nil && s.Runner.GH != nil {
		return s.Runner.GH
	}
	if strings.TrimSpace(s.GHToken) != "" {
		return github.NewRESTClient(s.GHToken)
	}
	return nil
}

// @relation(SPEC-008)
func (s *Server) handlePreviewSpecsExport(w http.ResponseWriter, r *http.Request) {
	plan, err := verify.PlanSpecsExport(r.Context(), s.Store, s.effectiveSpecsDir())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// @relation(SPEC-008)
func (s *Server) handleExportSpecs(w http.ResponseWriter, r *http.Request) {
	specsDir := s.effectiveSpecsDir()
	actor, ok := s.requireAdmin(w, r, "specs.export", specsDir)
	if !ok {
		return
	}

	var req struct {
		Keys []string `json:"keys"`
	}
	if r.Body != nil {
		if decErr := json.NewDecoder(r.Body).Decode(&req); decErr != nil && !errors.Is(decErr, io.EOF) {
			writeErr(w, http.StatusBadRequest, decErr)
			return
		}
	}

	res, err := verify.ExportSpecs(r.Context(), s.Store, specsDir, req.Keys)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if s.Assurance != nil {
		_ = s.Assurance.ScanStatic()
	}

	logging.Audit(r.Context(), actor, "specs.export", specsDir, "ok",
		"written_count", res.WrittenCount,
		"skipped_count", res.SkippedCount,
	)
	writeJSON(w, http.StatusOK, res)
}

// @relation(SPEC-008)
func (s *Server) handleCreateSpecsPR(w http.ResponseWriter, r *http.Request) {
	specsDir := s.effectiveSpecsDir()
	actor, ok := s.requireAdmin(w, r, "specs.export_pr", specsDir)
	if !ok {
		return
	}

	var req struct {
		Keys          []string `json:"keys"`
		BranchName    string   `json:"branch_name"`
		BaseBranch    string   `json:"base_branch"`
		CommitMessage string   `json:"commit_message"`
		PRTitle       string   `json:"pr_title"`
		PRBody        string   `json:"pr_body"`
	}
	if r.Body != nil {
		if decErr := json.NewDecoder(r.Body).Decode(&req); decErr != nil && !errors.Is(decErr, io.EOF) {
			writeErr(w, http.StatusBadRequest, decErr)
			return
		}
	}

	branchName := strings.TrimSpace(req.BranchName)
	if branchName == "" {
		branchName = fmt.Sprintf("docs/specs-sync-%s", time.Now().UTC().Format("20060102-150405"))
	}
	if strings.HasPrefix(branchName, "-") || strings.ContainsAny(branchName, " \t\r\n") || strings.Contains(branchName, "..") {
		writeErr(w, http.StatusBadRequest, errors.New("branch_name に無効な文字が含まれています"))
		return
	}
	commitMsg := strings.TrimSpace(req.CommitMessage)
	if commitMsg == "" {
		commitMsg = "docs(specs): Web UI からの仕様変更を同期"
	}
	prTitle := strings.TrimSpace(req.PRTitle)
	if prTitle == "" {
		prTitle = commitMsg
	}

	// Pre-flight check for real GitHub mode before mutating specs/git.
	mockMode := s.isGitHubMockMode()
	var targetOwner, targetRepo, baseBranch string
	var ghAPI github.API
	if !mockMode {
		repos, listErr := s.Store.ListGitHubRepos(r.Context())
		if listErr != nil {
			writeErr(w, http.StatusInternalServerError, listErr)
			return
		}
		if len(repos) == 0 {
			writeErr(w, http.StatusBadRequest, errors.New("監視対象 GitHub リポジトリが未登録です（設定モーダルから登録してください）"))
			return
		}
		ghAPI = s.resolveGitHubAPI()
		if ghAPI == nil {
			writeErr(w, http.StatusBadRequest, errors.New("GITHUB_TOKEN が未設定のため PR を作成できません"))
			return
		}
		targetOwner = repos[0].Owner
		targetRepo = repos[0].Repo
		baseBranch = strings.TrimSpace(req.BaseBranch)
		if baseBranch == "" {
			baseBranch = repos[0].DefaultBranch
		}
		if baseBranch == "" {
			baseBranch = "main"
		}
	} else {
		targetOwner = github.MockDefaultOwner
		targetRepo = github.MockDefaultRepo
		baseBranch = strings.TrimSpace(req.BaseBranch)
		if baseBranch == "" {
			baseBranch = "main"
		}
	}

	if strings.HasPrefix(baseBranch, "-") || strings.ContainsAny(baseBranch, " \t\r\n") || strings.Contains(baseBranch, "..") {
		writeErr(w, http.StatusBadRequest, errors.New("base_branch に無効な文字が含まれています"))
		return
	}

	expRes, err := verify.ExportSpecs(r.Context(), s.Store, specsDir, req.Keys)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if expRes.WrittenCount == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("書き出し対象の仕様変更がありません"))
		return
	}
	if s.Assurance != nil {
		_ = s.Assurance.ScanStatic()
	}

	prBody := strings.TrimSpace(req.PRBody)
	if prBody == "" {
		var b strings.Builder
		b.WriteString("## 概要\nDemiurge Web UI で更新された仕様を `specs/*.md` へ同期しました。\n\n## 変更ファイル\n")
		for _, f := range expRes.WrittenFiles {
			fmt.Fprintf(&b, "- `specs/%s`\n", f)
		}
		prBody = b.String()
	}

	if mockMode {
		res := verify.SpecsPRResult{
			Mode:         "mock",
			WrittenFiles: expRes.WrittenFiles,
			Branch:       branchName,
			BaseBranch:   baseBranch,
			CommitSHA:    "mock-specs-sync-sha",
			PRNumber:     901,
			PRURL:        fmt.Sprintf("https://github.com/%s/%s/pull/901", targetOwner, targetRepo),
			PRTitle:      prTitle,
		}
		logging.Audit(r.Context(), actor, "specs.export_pr", specsDir, "ok",
			"mode", "mock",
			"branch", branchName,
			"written_count", expRes.WrittenCount,
		)
		writeJSON(w, http.StatusCreated, res)
		return
	}

	prRes, err := verify.CreateSpecsPRFromWorktree(
		r.Context(),
		s.effectiveRepoRoot(),
		specsDir,
		expRes.WrittenFiles,
		branchName,
		baseBranch,
		commitMsg,
		prTitle,
		prBody,
		ghAPI,
		targetOwner,
		targetRepo,
	)
	if err != nil {
		logging.Audit(r.Context(), actor, "specs.export_pr", specsDir, "error", "error", err.Error())
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	logging.Audit(r.Context(), actor, "specs.export_pr", specsDir, "ok",
		"mode", "git",
		"branch", prRes.Branch,
		"pr_number", prRes.PRNumber,
		"written_count", expRes.WrittenCount,
	)
	writeJSON(w, http.StatusCreated, prRes)
}
