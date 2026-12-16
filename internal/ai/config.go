package ai

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// @relation(SPEC-018)
// ProviderConfig represents the runtime configuration for the AI / GitHub Copilot SDK client.
type ProviderConfig struct {
	Provider   string `json:"provider"` // "copilot-sdk" | "cli" | "http" | "mock"
	Model      string `json:"model"`    // e.g. "gpt-5", "claude-sonnet-4", "gpt-4o"
	CLIPath    string `json:"cli_path"` // optional path to copilot CLI binary
	CLIUrl     string `json:"cli_url"`  // optional Copilot CLI server URL
	CLICmd     string `json:"cli_cmd"`  // optional custom CLI wrapper command
	APIUrl     string `json:"api_url"`  // optional OpenAI-compatible endpoint URL
	Token      string `json:"token,omitempty"`
	TokenSet   bool   `json:"token_set"`
	ActiveName string `json:"active_name"`
	Configured bool   `json:"configured"`
	Reason     string `json:"reason"`
}

// @relation(SPEC-018)
// SanitizeForPersistence strips secrets and transient display fields before persisting ProviderConfig to SQLite.
func SanitizeForPersistence(in ProviderConfig) ProviderConfig {
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	switch provider {
	case "", "mock":
		provider = "mock"
	case "copilot_sdk", "copilot-sdk":
		provider = "copilot-sdk"
	}
	return ProviderConfig{
		Provider: provider,
		Model:    strings.TrimSpace(in.Model),
		CLIPath:  strings.TrimSpace(in.CLIPath),
		CLIUrl:   strings.TrimSpace(in.CLIUrl),
		CLICmd:   strings.TrimSpace(in.CLICmd),
		APIUrl:   strings.TrimSpace(in.APIUrl),
	}
}

// @relation(SPEC-018)
// DescribeClient inspects a live Client and returns a sanitized ProviderConfig for UI display.
func DescribeClient(c Client) ProviderConfig {
	switch cl := c.(type) {
	case *CopilotSDKClient:
		return ProviderConfig{
			Provider:   "copilot-sdk",
			Model:      cl.Model,
			CLIPath:    cl.CLIPath,
			CLIUrl:     cl.CLIUrl,
			TokenSet:   strings.TrimSpace(cl.Token) != "",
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
		return ProviderConfig{
			Provider:   "http",
			Model:      cl.Model,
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
			Reason:     "現在はオフライン検証用の mock-copilot-sdk で動作しています。GitHub Copilot SDK タブから有効化してください。",
		}
	}
}

// @relation(SPEC-018)
// BuildClientFromConfig constructs a Client from user-supplied ProviderConfig without exposing secrets.
func BuildClientFromConfig(in ProviderConfig, existingToken string) (Client, ProviderConfig, error) {
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider == "" {
		provider = "mock"
	}
	model := strings.TrimSpace(in.Model)
	if model == "" {
		model = "gpt-5"
	}
	token := strings.TrimSpace(in.Token)
	if token == "" {
		token = strings.TrimSpace(existingToken)
	}
	if token == "" {
		token = strings.TrimSpace(os.Getenv("COPILOT_GITHUB_TOKEN"))
	}
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	}

	switch provider {
	case "copilot-sdk", "copilot_sdk":
		cl := &CopilotSDKClient{
			Model:   model,
			CLIPath: strings.TrimSpace(in.CLIPath),
			CLIUrl:  strings.TrimSpace(in.CLIUrl),
			Token:   token,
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
		apiURL := strings.TrimSpace(in.APIUrl)
		if apiURL == "" {
			return nil, ProviderConfig{}, fmt.Errorf("http プロバイダには api_url の指定が必要です")
		}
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
