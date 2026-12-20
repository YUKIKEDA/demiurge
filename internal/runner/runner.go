package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/github"
)

// ErrInvalidRunnerMode is returned when RunRequest.Mode is neither "local" nor "github".
var ErrInvalidRunnerMode = errors.New("invalid runner mode (must be 'local' or 'github')")

const defaultJobTimeout = 30 * time.Minute

// HybridRunner はローカルGit worktree実行型とGitHub Issue委譲型を統合提供する
type HybridRunner struct {
	Store               *db.Store
	GH                  github.API
	Agent               ai.AgentExecutor
	AgentProvider       func() (ai.AgentExecutor, func())
	LocalAgentCmd       string        // 例: COPILOT_AGENT_CMD
	LocalTestCmd        string        // 例: "go test ./..."
	CopilotAgentAccount string        // GitHub委譲時のアサイン先 (デフォルト: copilot-swe-agent)
	JobTimeout          time.Duration // 非同期ジョブの最大実行時間（未設定時は30分）

	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	wg      sync.WaitGroup
}

func (r *HybridRunner) acquireAgent() (ai.AgentExecutor, func()) {
	if r.AgentProvider != nil {
		return r.AgentProvider()
	}
	return r.Agent, func() {}
}

func NewHybridRunner(store *db.Store, gh github.API) *HybridRunner {
	assignee := os.Getenv("COPILOT_CODING_AGENT_USER")
	if assignee == "" {
		assignee = "copilot-swe-agent"
	}
	return &HybridRunner{
		Store:               store,
		GH:                  gh,
		LocalAgentCmd:       os.Getenv("COPILOT_AGENT_CMD"),
		LocalTestCmd:        os.Getenv("DEMI_TEST_CMD"),
		CopilotAgentAccount: assignee,
		JobTimeout:          defaultJobTimeout,
		cancels:             make(map[string]context.CancelFunc),
	}
}

func (r *HybridRunner) jobTimeout() time.Duration {
	if r.JobTimeout > 0 {
		return r.JobTimeout
	}
	return defaultJobTimeout
}

func (r *HybridRunner) persistJob(ctx context.Context, job db.ImplJob) {
	if r.Store == nil {
		return
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = r.Store.UpdateImplJob(saveCtx, job)
}

func (r *HybridRunner) markSpecInProgress(ctx context.Context, specKey, actor, note string) {
	if r.Store == nil {
		return
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, _ = r.Store.UpdateItem(saveCtx, specKey, "", "", "in_progress", "", 0, actor, note)
}

// BuildPrompt は承認済み spec + 親 req + 関連 adr から実装用プロンプトを組み立てる
func (r *HybridRunner) BuildPrompt(ctx context.Context, specKey string) (db.Item, string, error) {
	spec, err := r.Store.GetItemByKey(ctx, specKey)
	if err != nil {
		return db.Item{}, "", err
	}

	links, _ := r.Store.ListLinksForItem(ctx, spec.ID)
	var parentReqs []db.Item
	var relatedADRs []db.Item
	for _, l := range links {
		if l.SourceID == spec.ID {
			target, err := r.Store.GetItemByID(ctx, l.TargetID)
			if err != nil {
				continue
			}
			switch {
			case l.LinkType == "derives_from" && target.ItemType == "req":
				parentReqs = append(parentReqs, target)
			case l.LinkType == "decided_by" || target.ItemType == "adr":
				relatedADRs = append(relatedADRs, target)
			}
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# 実装タスク: [%s] %s\n\n", spec.Key, spec.Title)
	b.WriteString("## 対象仕様 (EARS 受け入れ条件)\n")
	b.WriteString(spec.BodyMD + "\n\n")

	if len(parentReqs) > 0 {
		b.WriteString("## 上位要件 (REQ)\n")
		for _, req := range parentReqs {
			fmt.Fprintf(&b, "### [%s] %s\n%s\n\n", req.Key, req.Title, req.BodyMD)
		}
	}
	if len(relatedADRs) > 0 {
		b.WriteString("## 関連する設計判断 (ADR)\n")
		for _, adr := range relatedADRs {
			fmt.Fprintf(&b, "### [%s] %s\n%s\n\n", adr.Key, adr.Title, adr.BodyMD)
		}
	}

	b.WriteString("## Demiurge 実装・トレーサビリティ規約\n")
	fmt.Fprintf(&b, "- 実装ファイルおよびテストファイルに `@relation(%s)` コメントを必ず付与してください。\n", spec.Key)
	fmt.Fprintf(&b, "- PR本文に `Implements: %s` を記載してください。\n", spec.Key)
	b.WriteString("- 各受け入れ条件 (AC-1, AC-2...) に対応する単体テストを作成し、ビルドとテストが通ることを確認してください。\n")

	return spec, b.String(), nil
}

// @relation(SPEC-023#AC-4)
// RunRequest は実装ランナー起動パラメータ
type RunRequest struct {
	SpecKey       string           `json:"spec_key"`
	Mode          string           `json:"mode"` // "local" or "github"
	RepoID        int64            `json:"repo_id,omitempty"`
	StartedBy     string           `json:"started_by,omitempty"`
	AgentOverride ai.AgentExecutor `json:"-"`
}

// ProgressEvent describes a real-time status or log update emitted during a HybridRunner job.
type ProgressEvent struct {
	Type    string `json:"type"` // status | log
	JobID   string `json:"job_id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

func (r *HybridRunner) prepareJob(ctx context.Context, req RunRequest, initialStatus string) (db.ImplJob, db.Item, string, *db.GitHubRepo, error) {
	if req.Mode != "local" && req.Mode != "github" {
		return db.ImplJob{}, db.Item{}, "", nil, fmt.Errorf("%w: %s", ErrInvalidRunnerMode, req.Mode)
	}
	if req.StartedBy == "" {
		req.StartedBy = "system"
	}

	spec, prompt, err := r.BuildPrompt(ctx, req.SpecKey)
	if err != nil {
		return db.ImplJob{}, db.Item{}, "", nil, err
	}

	var targetRepo *db.GitHubRepo
	repos, _ := r.Store.ListGitHubRepos(ctx)
	for i := range repos {
		if req.RepoID != 0 && repos[i].ID == req.RepoID {
			targetRepo = &repos[i]
			break
		}
	}
	if targetRepo == nil && len(repos) > 0 {
		targetRepo = &repos[0]
	}

	job, err := r.Store.CreateImplJob(ctx, db.ImplJob{
		ItemID:    spec.ID,
		ItemKey:   spec.Key,
		Mode:      req.Mode,
		Status:    initialStatus,
		StartedBy: req.StartedBy,
	})
	if err != nil {
		return db.ImplJob{}, db.Item{}, "", nil, err
	}
	return job, spec, prompt, targetRepo, nil
}

// Start は選択された方式（local / github）で実装ジョブを同期実行する
func (r *HybridRunner) Start(ctx context.Context, req RunRequest) (db.ImplJob, error) {
	return r.StartWithProgress(ctx, req, nil)
}

// StartWithProgress runs a HybridRunner job while streaming status and log lines via onEvent.
func (r *HybridRunner) StartWithProgress(ctx context.Context, req RunRequest, onEvent func(ProgressEvent)) (db.ImplJob, error) {
	job, spec, prompt, targetRepo, err := r.prepareJob(ctx, req, "running")
	if err != nil {
		return db.ImplJob{}, err
	}

	emit := func(evType, status, msg string) {
		if onEvent != nil {
			onEvent(ProgressEvent{
				Type:    evType,
				JobID:   job.ID,
				Status:  status,
				Message: msg,
			})
		}
	}
	emit("status", "running", fmt.Sprintf("[%s] 実装ジョブ %s (%s) を開始しました", spec.Key, job.ID, req.Mode))

	if req.Mode == "github" {
		return r.runGitHubDelegation(ctx, job, spec, prompt, targetRepo, emit)
	}
	return r.runLocalWorktree(ctx, job, spec, prompt, targetRepo, req.AgentOverride, emit)
}

// @relation(SPEC-019)
// StartAsync registers the job as "queued" in SQLite and launches execution in a background goroutine
// bound to the server lifecycle context (baseCtx) rather than an HTTP request context.
func (r *HybridRunner) StartAsync(baseCtx context.Context, req RunRequest) (db.ImplJob, error) {
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	job, spec, prompt, targetRepo, err := r.prepareJob(baseCtx, req, "queued")
	if err != nil {
		return db.ImplJob{}, err
	}

	jobCtx, cancel := context.WithTimeout(baseCtx, r.jobTimeout())
	r.mu.Lock()
	if r.cancels == nil {
		r.cancels = make(map[string]context.CancelFunc)
	}
	r.cancels[job.ID] = cancel
	r.mu.Unlock()

	noopEmit := func(string, string, string) {}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer func() {
			cancel()
			r.mu.Lock()
			delete(r.cancels, job.ID)
			r.mu.Unlock()
		}()

		runningJob := job
		runningJob.Status = "running"
		r.persistJob(jobCtx, runningJob)

		if req.Mode == "github" {
			_, _ = r.runGitHubDelegation(jobCtx, runningJob, spec, prompt, targetRepo, noopEmit)
			return
		}
		_, _ = r.runLocalWorktree(jobCtx, runningJob, spec, prompt, targetRepo, req.AgentOverride, noopEmit)
	}()

	return job, nil
}

// @relation(SPEC-019)
// CancelJob requests cancellation of a running or queued asynchronous job by ID.
func (r *HybridRunner) CancelJob(jobID string) bool {
	r.mu.Lock()
	cancel, ok := r.cancels[jobID]
	r.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		return true
	}
	return false
}

// Wait blocks until all active asynchronous runner goroutines have finished.
func (r *HybridRunner) Wait() {
	r.wg.Wait()
}

func (r *HybridRunner) runGitHubDelegation(ctx context.Context, job db.ImplJob, spec db.Item, prompt string, repo *db.GitHubRepo, emit func(string, string, string)) (db.ImplJob, error) {
	title := fmt.Sprintf("[%s] %s", spec.Key, spec.Title)
	var logBuf strings.Builder
	fmt.Fprintf(&logBuf, "[github-delegate] 対象仕様: %s\n", spec.Key)
	emit("log", "running", fmt.Sprintf("[github-delegate] 対象仕様: %s", spec.Key))

	if repo == nil || r.GH == nil {
		logBuf.WriteString("[dry-run] GitHubリポジトリまたはGITHUB_TOKENが未設定のため、起票用プロンプトを生成しました。\n\n")
		emit("log", "succeeded", "[dry-run] 起票用プロンプトを生成しました")
		logBuf.WriteString(prompt)
		job.Status = "succeeded"
		job.LogText = logBuf.String()
		r.persistJob(ctx, job)
		return job, nil
	}

	assignees := []string{}
	if r.CopilotAgentAccount != "" {
		assignees = append(assignees, r.CopilotAgentAccount)
	}
	issue, err := r.GH.CreateIssue(ctx, repo.Owner, repo.Repo, title, prompt, []string{"demiurge", "ai-spec"}, assignees)
	if err != nil {
		fmt.Fprintf(&logBuf, "[error] Issue起票失敗: %v\n", err)
		job.Status = "failed"
		job.LogText = logBuf.String()
		r.persistJob(ctx, job)
		return job, err
	}

	fmt.Fprintf(&logBuf, "[ok] Issue #%d を起票し %v へアサインしました: %s\n", issue.Number, assignees, issue.HTMLURL)
	emit("log", "succeeded", fmt.Sprintf("[ok] Issue #%d を起票しました: %s", issue.Number, issue.HTMLURL))
	job.Status = "succeeded"
	job.IssueURL = issue.HTMLURL
	job.LogText = logBuf.String()
	r.persistJob(ctx, job)
	r.markSpecInProgress(ctx, spec.Key, job.StartedBy, fmt.Sprintf("GitHub Issue #%d へ委譲", issue.Number))
	return job, nil
}

func shortJobSuffix(jobID string) string {
	if len(jobID) >= 8 {
		return jobID[:8]
	}
	if jobID != "" {
		return jobID
	}
	return fmt.Sprintf("%d", time.Now().UnixNano()%100000)
}

func (r *HybridRunner) runLocalWorktree(ctx context.Context, job db.ImplJob, spec db.Item, prompt string, repo *db.GitHubRepo, agentOverride ai.AgentExecutor, emit func(string, string, string)) (db.ImplJob, error) {
	branch := fmt.Sprintf("demi/%s-%s-%s", strings.ToLower(spec.Key), time.Now().Format("20060102-150405"), shortJobSuffix(job.ID))
	job.BranchName = branch

	var logBuf strings.Builder
	fmt.Fprintf(&logBuf, "[local-worktree] ブランチ: %s\n", branch)
	emit("log", "running", fmt.Sprintf("[local-worktree] ブランチ: %s", branch))

	if repo == nil || repo.LocalPath == "" {
		logBuf.WriteString("[dry-run] リポジトリの local_path が未設定のため、worktree実行計画と実装プロンプトを出力しました。\n\n")
		emit("log", "succeeded", "[dry-run] worktree実行計画と実装プロンプトを生成しました")
		logBuf.WriteString(prompt)
		job.Status = "succeeded"
		job.LogText = logBuf.String()
		r.persistJob(ctx, job)
		return job, nil
	}

	wtDir := filepath.Join(os.TempDir(), "demi-wt-"+strings.ReplaceAll(branch, "/", "-"))
	addCmd := exec.CommandContext(ctx, "git", "-C", repo.LocalPath, "worktree", "add", "-b", branch, wtDir)
	if out, err := addCmd.CombinedOutput(); err != nil {
		fmt.Fprintf(&logBuf, "[error] git worktree add 失敗: %v\n%s\n", err, string(out))
		job.Status = "failed"
		job.LogText = logBuf.String()
		r.persistJob(ctx, job)
		return job, err
	}
	defer func() {
		_ = exec.Command("git", "-C", repo.LocalPath, "worktree", "remove", "--force", wtDir).Run()
	}()
	fmt.Fprintf(&logBuf, "[ok] Git worktree 作成: %s\n", wtDir)
	emit("log", "running", fmt.Sprintf("[ok] Git worktree 作成: %s", wtDir))

	promptFile := filepath.Join(wtDir, ".demiurge-prompt.md")
	_ = os.WriteFile(promptFile, []byte(prompt), 0o600)

	var agent ai.AgentExecutor
	var releaseAgent func()
	if agentOverride != nil {
		agent = agentOverride
		releaseAgent = func() {}
	} else {
		agent, releaseAgent = r.acquireAgent()
	}
	defer releaseAgent()

	switch {
	case agent != nil:
		agentTag := "agent"
		if named, ok := agent.(interface{ Name() string }); ok && strings.TrimSpace(named.Name()) != "" {
			agentTag = "agent:" + named.Name()
		}
		out, err := agent.RunAgentInWorkdir(ctx, wtDir, prompt)
		fmt.Fprintf(&logBuf, "[%s] %s\n", agentTag, out)
		if err != nil {
			job.Status = "failed"
			job.LogText = logBuf.String()
			r.persistJob(ctx, job)
			return job, err
		}
	case r.LocalAgentCmd != "":
		parts, parseErr := ParseCommandArgs(r.LocalAgentCmd)
		if parseErr != nil {
			fmt.Fprintf(&logBuf, "[error] LocalAgentCmd が不正です: %v\n", parseErr)
			job.Status = "failed"
			job.LogText = logBuf.String()
			r.persistJob(ctx, job)
			return job, fmt.Errorf("invalid LocalAgentCmd: %w", parseErr)
		}
		agentCmd := exec.CommandContext(ctx, parts[0], append(parts[1:], promptFile)...)
		agentCmd.Dir = wtDir
		out, err := agentCmd.CombinedOutput()
		fmt.Fprintf(&logBuf, "[agent] %s\n", string(out))
		if err != nil {
			job.Status = "failed"
			job.LogText = logBuf.String()
			r.persistJob(ctx, job)
			return job, err
		}
	default:
		logBuf.WriteString("[info] Copilot SDK / COPILOT_AGENT_CMD 未設定のため、エージェント自動編集はスキップされました。\n")
		emit("log", "running", "[info] エージェント自動編集はスキップされました")
	}

	if r.LocalTestCmd != "" {
		parts, parseErr := ParseCommandArgs(r.LocalTestCmd)
		if parseErr != nil {
			fmt.Fprintf(&logBuf, "[error] LocalTestCmd が不正です: %v\n", parseErr)
			job.Status = "failed"
			job.LogText = logBuf.String()
			r.persistJob(ctx, job)
			return job, fmt.Errorf("invalid LocalTestCmd: %w", parseErr)
		}
		testCmd := exec.CommandContext(ctx, parts[0], parts[1:]...)
		testCmd.Dir = wtDir
		out, err := testCmd.CombinedOutput()
		fmt.Fprintf(&logBuf, "[test] %s\n", string(out))
		if err != nil {
			job.Status = "failed"
			job.LogText = logBuf.String()
			r.persistJob(ctx, job)
			return job, err
		}
	}

	_ = os.Remove(promptFile)

	// 変更があればコミット・Push・PR作成
	statusOut, _ := exec.CommandContext(ctx, "git", "-C", wtDir, "status", "--porcelain").Output()
	if len(strings.TrimSpace(string(statusOut))) > 0 {
		_ = exec.CommandContext(ctx, "git", "-C", wtDir, "add", "-A").Run()
		commitMsg := fmt.Sprintf("feat(%s): %s\n\nImplements: %s", spec.Component, spec.Title, spec.Key)
		if out, err := exec.CommandContext(ctx, "git", "-C", wtDir, "commit", "-m", commitMsg).CombinedOutput(); err != nil {
			fmt.Fprintf(&logBuf, "[error] git commit 失敗: %v\n%s\n", err, string(out))
			job.Status = "failed"
			job.LogText = logBuf.String()
			r.persistJob(ctx, job)
			return job, err
		}
		if out, err := exec.CommandContext(ctx, "git", "-C", wtDir, "push", "-u", "origin", branch).CombinedOutput(); err != nil {
			fmt.Fprintf(&logBuf, "[warn] git push 失敗: %v\n%s\n", err, string(out))
		} else if r.GH != nil {
			prBody := fmt.Sprintf("Implements: %s\n\n%s", spec.Key, spec.BodyMD)
			pr, err := r.GH.CreatePullRequest(ctx, repo.Owner, repo.Repo, fmt.Sprintf("[%s] %s", spec.Key, spec.Title), prBody, branch, repo.DefaultBranch)
			if err == nil {
				job.PRURL = pr.HTMLURL
				fmt.Fprintf(&logBuf, "[ok] PR #%d 作成完了: %s\n", pr.Number, pr.HTMLURL)
			} else {
				fmt.Fprintf(&logBuf, "[warn] PR作成失敗: %v\n", err)
			}
		}
	} else {
		logBuf.WriteString("[info] 差分なしのためコミット/PR作成はスキップしました。\n")
	}

	job.Status = "succeeded"
	job.LogText = logBuf.String()
	r.persistJob(ctx, job)
	r.markSpecInProgress(ctx, spec.Key, job.StartedBy, "ローカルWorktree実装ジョブ実行")
	return job, nil
}
