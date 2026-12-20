package ai

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const defaultOpenAIChatEndpoint = "https://api.openai.com/v1/chat/completions"

// @relation(SPEC-018, SPEC-023#AC-1, SPEC-023#AC-2)
// ProviderConfig represents the runtime configuration for Demiurge AI providers.
type ProviderConfig struct {
	Provider   string `json:"provider"` // "copilot-sdk" | "anthropic" | "claude-cli" | "openai" | "codex-cli" | "gemini" | "antigravity-cli" | "gemini-cli" | "cli" | "http" | "mock"
	Model      string `json:"model"`    // e.g. "gpt-5", "claude-sonnet-4-5", "gemini-2.5-pro"
	CLIPath    string `json:"cli_path"` // optional path to local AI CLI binary
	CLIUrl     string `json:"cli_url"`  // optional Copilot CLI server URL
	CLICmd     string `json:"cli_cmd"`  // optional custom CLI wrapper command
	APIUrl     string `json:"api_url"`  // optional API endpoint override
	Token      string `json:"token,omitempty"`
	TokenSet   bool   `json:"token_set"`
	ActiveName string `json:"active_name"`
	Configured bool   `json:"configured"`
	Reason     string `json:"reason"`
}

// @relation(SPEC-018, SPEC-023#AC-2)
// SanitizeForPersistence strips secrets and transient display fields before persisting ProviderConfig to SQLite.
func SanitizeForPersistence(in ProviderConfig) ProviderConfig {
	return ProviderConfig{
		Provider: NormalizeProvider(in.Provider),
		Model:    strings.TrimSpace(in.Model),
		CLIPath:  strings.TrimSpace(in.CLIPath),
		CLIUrl:   strings.TrimSpace(in.CLIUrl),
		CLICmd:   strings.TrimSpace(in.CLICmd),
		APIUrl:   strings.TrimSpace(in.APIUrl),
	}
}

// @relation(SPEC-018, SPEC-023#AC-1)
// DescribeClient inspects a live Client and returns a sanitized ProviderConfig for UI display.
func DescribeClient(c Client) ProviderConfig {
	switch cl := c.(type) {
	case *CopilotSDKClient:
		return ProviderConfig{
			Provider:   "copilot-sdk",
			Model:      cl.getModel(),
			CLIPath:    cl.CLIPath,
			CLIUrl:     cl.CLIUrl,
			TokenSet:   strings.TrimSpace(cl.Token) != "",
			ActiveName: cl.Name(),
			Configured: true,
			Reason:     "",
		}
	case *AnthropicClient:
		return ProviderConfig{
			Provider:   "anthropic",
			Model:      cl.getModel(),
			APIUrl:     cl.Endpoint,
			TokenSet:   strings.TrimSpace(cl.Token) != "",
			ActiveName: cl.Name(),
			Configured: true,
			Reason:     "",
		}
	case *GeminiClient:
		return ProviderConfig{
			Provider:   "gemini",
			Model:      cl.getModel(),
			APIUrl:     cl.BaseURL,
			TokenSet:   strings.TrimSpace(cl.Token) != "",
			ActiveName: cl.Name(),
			Configured: true,
			Reason:     "",
		}
	case *AntigravityCLIClient:
		return ProviderConfig{
			Provider:   "antigravity-cli",
			Model:      cl.getModel(),
			CLIPath:    cl.CLIPath,
			ActiveName: cl.Name(),
			Configured: true,
			Reason:     "",
		}
	case *AgentCLIClient:
		return ProviderConfig{
			Provider:   cl.canonicalKind(),
			Model:      cl.getModel(),
			CLIPath:    cl.CLIPath,
			ActiveName: cl.Name(),
			Configured: true,
			Reason:     "",
		}
	case *CLIClient:
		return ProviderConfig{
			Provider:   "cli",
			CLICmd:     cl.Command,
			ActiveName: cl.Name(),
			Configured: true,
			Reason:     "",
		}
	case *CopilotHTTPClient:
		provider := "http"
		if NormalizeProvider(cl.ProviderID) == "openai" {
			provider = "openai"
		}
		return ProviderConfig{
			Provider:   provider,
			Model:      cl.getModel(),
			APIUrl:     cl.Endpoint,
			TokenSet:   strings.TrimSpace(cl.Token) != "",
			ActiveName: cl.Name(),
			Configured: true,
			Reason:     "",
		}
	default:
		name := "mock-copilot-sdk"
		if c != nil {
			name = c.Name()
		}
		return ProviderConfig{
			Provider:   "mock",
			Model:      "gpt-5",
			TokenSet:   strings.TrimSpace(os.Getenv("COPILOT_GITHUB_TOKEN")) != "" || strings.TrimSpace(os.Getenv("GITHUB_TOKEN")) != "",
			ActiveName: name,
			Configured: false,
			Reason:     "現在はオフライン検証用の mock-copilot-sdk で動作しています。AI プロバイダ設定タブから有効化してください。",
		}
	}
}

func resolveOpenAIEndpoint(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" {
		return defaultOpenAIChatEndpoint
	}
	if strings.HasSuffix(u, "/completions") {
		return u
	}
	if strings.HasSuffix(u, "/v1") {
		return u + "/chat/completions"
	}
	return u + "/v1/chat/completions"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

// @relation(SPEC-018, SPEC-023#AC-1)
// BuildClientFromConfig constructs a Client from user-supplied ProviderConfig without exposing secrets.
func BuildClientFromConfig(in ProviderConfig, existingToken string) (Client, ProviderConfig, error) {
	provider := NormalizeProvider(in.Provider)
	model := strings.TrimSpace(in.Model)

	switch provider {
	case "copilot-sdk":
		if model == "" {
			model = "gpt-5"
		}
		token := firstNonEmpty(in.Token, existingToken, os.Getenv("COPILOT_GITHUB_TOKEN"), os.Getenv("GITHUB_TOKEN"))
		cl := &CopilotSDKClient{
			Model:   model,
			CLIPath: strings.TrimSpace(in.CLIPath),
			CLIUrl:  strings.TrimSpace(in.CLIUrl),
			Token:   token,
		}
		return cl, DescribeClient(cl), nil

	case "anthropic":
		if model == "" {
			model = defaultAnthropicModel
		}
		token := firstNonEmpty(in.Token, os.Getenv("ANTHROPIC_API_KEY"), existingToken)
		if token == "" {
			return nil, ProviderConfig{}, fmt.Errorf("anthropic プロバイダには API キー（ANTHROPIC_API_KEY）の指定が必要です")
		}
		cl := &AnthropicClient{
			Endpoint: strings.TrimSpace(in.APIUrl),
			Token:    token,
			Model:    model,
			HTTP:     &http.Client{Timeout: 90 * time.Second},
		}
		return cl, DescribeClient(cl), nil

	case "openai":
		if model == "" {
			model = "gpt-5"
		}
		token := firstNonEmpty(in.Token, os.Getenv("OPENAI_API_KEY"), existingToken)
		if token == "" {
			return nil, ProviderConfig{}, fmt.Errorf("openai プロバイダには API キー（OPENAI_API_KEY）の指定が必要です")
		}
		cl := &CopilotHTTPClient{
			ProviderID: "openai",
			Endpoint:   resolveOpenAIEndpoint(in.APIUrl),
			Token:      token,
			Model:      model,
			HTTP:       &http.Client{Timeout: 90 * time.Second},
		}
		return cl, DescribeClient(cl), nil

	case "gemini":
		if model == "" {
			model = defaultGeminiModel
		}
		token := firstNonEmpty(in.Token, os.Getenv("GEMINI_API_KEY"), os.Getenv("GOOGLE_API_KEY"), existingToken)
		if token == "" {
			return nil, ProviderConfig{}, fmt.Errorf("gemini プロバイダには API キー（GEMINI_API_KEY）の指定が必要です")
		}
		cl := &GeminiClient{
			BaseURL: strings.TrimSpace(in.APIUrl),
			Token:   token,
			Model:   model,
			HTTP:    &http.Client{Timeout: 90 * time.Second},
		}
		return cl, DescribeClient(cl), nil

	case "antigravity-cli":
		cliPath := strings.TrimSpace(in.CLIPath)
		if cliPath == "" {
			if ok, p := DetectAICLI("antigravity-cli"); ok {
				cliPath = p
			} else {
				cliPath = defaultCLIBinary("antigravity-cli")
			}
		}
		cl := &AntigravityCLIClient{
			AgentCLIClient: &AgentCLIClient{
				Kind:    "antigravity-cli",
				CLIPath: cliPath,
				Model:   model,
			},
		}
		return cl, DescribeClient(cl), nil

	case "claude-cli", "codex-cli", "gemini-cli":
		cliPath := strings.TrimSpace(in.CLIPath)
		if cliPath == "" {
			if ok, p := DetectAICLI(provider); ok {
				cliPath = p
			} else {
				cliPath = defaultCLIBinary(provider)
			}
		}
		cl := &AgentCLIClient{
			Kind:    provider,
			CLIPath: cliPath,
			Model:   model,
		}
		return cl, DescribeClient(cl), nil

	case "cli":
		cmd := strings.TrimSpace(in.CLICmd)
		if cmd == "" {
			return nil, ProviderConfig{}, fmt.Errorf("cli プロバイダには cli_cmd の指定が必要です")
		}
		cl := &CLIClient{Command: cmd}
		return cl, DescribeClient(cl), nil

	case "http":
		if model == "" {
			model = "gpt-5"
		}
		apiURL := strings.TrimSpace(in.APIUrl)
		if apiURL == "" {
			return nil, ProviderConfig{}, fmt.Errorf("http プロバイダには api_url の指定が必要です")
		}
		token := firstNonEmpty(in.Token, existingToken, os.Getenv("COPILOT_GITHUB_TOKEN"), os.Getenv("GITHUB_TOKEN"))
		cl := &CopilotHTTPClient{
			Endpoint: apiURL,
			Token:    token,
			Model:    model,
			HTTP:     &http.Client{Timeout: 60 * time.Second},
		}
		return cl, DescribeClient(cl), nil

	case "mock":
		cl := &MockClient{}
		return cl, DescribeClient(cl), nil

	default:
		return nil, ProviderConfig{}, fmt.Errorf("未対応のプロバイダです: %s", provider)
	}
}
