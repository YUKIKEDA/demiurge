package ai

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	copilot "github.com/github/copilot-sdk/go"
)

// AgentExecutor は指定ディレクトリ（Git worktree等）内で自律エージェント実装を実行するインターフェース
type AgentExecutor interface {
	RunAgentInWorkdir(ctx context.Context, workDir, prompt string) (string, error)
}

// CopilotSDKClient は公式 GitHub Copilot Go SDK (github.com/github/copilot-sdk/go) アダプタ
type CopilotSDKClient struct {
	Model            string
	CLIPath          string
	CLIUrl           string
	Token            string
	DisableAutoLogin bool // true時はサーバー側のCLI認証や環境変数へフォールバックしない

	mu      sync.Mutex
	modelMu sync.RWMutex
	client  *copilot.Client
}

func NewCopilotSDKClientFromEnv() *CopilotSDKClient {
	model := os.Getenv("COPILOT_MODEL")
	if model == "" {
		model = "gpt-5"
	}
	token := os.Getenv("COPILOT_GITHUB_TOKEN")
	if token == "" {
		token = os.Getenv("GITHUB_TOKEN")
	}
	return &CopilotSDKClient{
		Model:   model,
		CLIPath: os.Getenv("COPILOT_CLI_PATH"),
		CLIUrl:  os.Getenv("COPILOT_CLI_URL"),
		Token:   token,
	}
}

func (c *CopilotSDKClient) getModel() string {
	c.modelMu.RLock()
	m := c.Model
	c.modelMu.RUnlock()
	return m
}

// @relation(SPEC-023#AC-3)
// SetModel updates the active Copilot SDK model in a thread-safe manner.
func (c *CopilotSDKClient) SetModel(model string) {
	m := strings.TrimSpace(model)
	if m == "" {
		return
	}
	c.modelMu.Lock()
	c.Model = m
	c.modelMu.Unlock()
}

func (c *CopilotSDKClient) Name() string {
	m := strings.TrimSpace(c.getModel())
	if m == "" {
		return "github-copilot-sdk"
	}
	return "github-copilot-sdk:" + m
}

func (c *CopilotSDKClient) ensureClient(ctx context.Context) (*copilot.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil {
		return c.client, nil
	}

	opts := &copilot.ClientOptions{
		GitHubToken: c.Token,
	}
	if c.DisableAutoLogin {
		useLoggedIn := false
		opts.UseLoggedInUser = &useLoggedIn
	}
	if c.CLIUrl != "" {
		opts.Connection = &copilot.URIConnection{
			URL:             c.CLIUrl,
			ConnectionToken: os.Getenv("COPILOT_CONNECTION_TOKEN"),
		}
	} else if c.CLIPath != "" {
		opts.Connection = &copilot.StdioConnection{
			Path: c.CLIPath,
		}
	}

	cl := copilot.NewClient(opts)
	if err := cl.Start(ctx); err != nil {
		return nil, fmt.Errorf("start copilot sdk client: %w", err)
	}
	c.client = cl
	return cl, nil
}

// Close はCopilot SDKのCLIサーバー接続を安全に終了する
func (c *CopilotSDKClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client == nil {
		return nil
	}
	err := c.client.Stop()
	c.client = nil
	return err
}

// Complete はツール無効の純粋な構造化出力セッションで1ターンのJSON応答を取得する
func (c *CopilotSDKClient) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	cl, err := c.ensureClient(ctx)
	if err != nil {
		return "", err
	}

	session, err := cl.CreateSession(ctx, &copilot.SessionConfig{
		ClientName:          "demiurge",
		Model:               c.getModel(),
		AvailableTools:      []string{}, // Triage/Grill/Verifyでは純粋なJSON推論のみ許可
		OnPermissionRequest: copilot.PermissionHandler.ApproveAll,
		SystemMessage: &copilot.SystemMessageConfig{
			Mode:    "replace",
			Content: systemPrompt,
		},
	})
	if err != nil {
		return "", fmt.Errorf("create copilot session: %w", err)
	}
	defer func() { _ = session.Disconnect() }()

	ev, err := session.SendAndWait(ctx, copilot.MessageOptions{
		Prompt: userPrompt,
	})
	if err != nil {
		return "", fmt.Errorf("copilot SendAndWait: %w", err)
	}
	if ev == nil {
		return "", fmt.Errorf("copilot returned empty event")
	}
	if d, ok := ev.Data.(*copilot.AssistantMessageData); ok {
		return d.Content, nil
	}
	return "", fmt.Errorf("unexpected copilot event payload type: %T", ev.Data)
}

// RunAgentInWorkdir はGit worktreeディレクトリ内でCopilot SDKのエージェントループを実行する（Task 3用）
func (c *CopilotSDKClient) RunAgentInWorkdir(ctx context.Context, workDir, prompt string) (string, error) {
	cl, err := c.ensureClient(ctx)
	if err != nil {
		return "", err
	}

	session, err := cl.CreateSession(ctx, &copilot.SessionConfig{
		ClientName:          "demiurge-runner",
		Model:               c.getModel(),
		WorkingDirectory:    workDir,
		OnPermissionRequest: copilot.PermissionHandler.ApproveAll,
	})
	if err != nil {
		return "", fmt.Errorf("create copilot agent session: %w", err)
	}
	defer func() { _ = session.Disconnect() }()

	ev, err := session.SendAndWait(ctx, copilot.MessageOptions{
		Prompt: prompt,
	})
	if err != nil {
		return "", fmt.Errorf("copilot agent SendAndWait: %w", err)
	}
	if ev != nil {
		if d, ok := ev.Data.(*copilot.AssistantMessageData); ok {
			return d.Content, nil
		}
	}
	return "Copilot SDK agent execution completed.", nil
}
