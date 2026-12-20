package ai

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// @relation(SPEC-023#AC-1, SPEC-023#AC-3)

// ModelSetter is optionally implemented by AI clients whose active model can be changed at runtime.
type ModelSetter interface {
	SetModel(model string)
}

// NormalizeProvider maps provider aliases to canonical provider identifiers.
func NormalizeProvider(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "mock":
		return "mock"
	case "copilot_sdk", "copilot-sdk":
		return "copilot-sdk"
	case "anthropic", "claude", "claude-api":
		return "anthropic"
	case "claude-cli", "claude_code", "claude-code":
		return "claude-cli"
	case "openai", "openai-api", "codex-api":
		return "openai"
	case "codex-cli", "codex":
		return "codex-cli"
	case "gemini", "gemini-api", "google-gemini":
		return "gemini"
	case "antigravity-cli", "antigravity", "agy":
		return "antigravity-cli"
	case "gemini-cli", "gemini_cli":
		return "gemini-cli"
	case "http":
		return "http"
	case "cli":
		return "cli"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func defaultCLIBinary(kind string) string {
	switch NormalizeProvider(kind) {
	case "copilot-sdk":
		return "copilot"
	case "claude-cli":
		return "claude"
	case "codex-cli":
		return "codex"
	case "antigravity-cli":
		return "agy"
	case "gemini-cli":
		return "gemini"
	default:
		return ""
	}
}

func envCLIPath(kind string) string {
	switch NormalizeProvider(kind) {
	case "copilot-sdk":
		return strings.TrimSpace(os.Getenv("COPILOT_CLI_PATH"))
	case "claude-cli":
		return strings.TrimSpace(os.Getenv("CLAUDE_CLI_PATH"))
	case "codex-cli":
		return strings.TrimSpace(os.Getenv("CODEX_CLI_PATH"))
	case "antigravity-cli":
		if p := strings.TrimSpace(os.Getenv("AGY_CLI_PATH")); p != "" {
			return p
		}
		return strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLI_PATH"))
	case "gemini-cli":
		return strings.TrimSpace(os.Getenv("GEMINI_CLI_PATH"))
	default:
		return ""
	}
}

type cliCacheEntry struct {
	envPath string
	found   bool
	path    string
	checked time.Time
}

var (
	aiCLICacheMu sync.Mutex
	aiCLICache   = make(map[string]cliCacheEntry)
)

// DetectAICLI checks whether the CLI binary for provider is available via env override or PATH.
func DetectAICLI(provider string) (bool, string) {
	canonical := NormalizeProvider(provider)
	bin := defaultCLIBinary(canonical)
	if bin == "" {
		return false, ""
	}

	custom := envCLIPath(canonical)
	if custom != "" {
		if _, err := os.Stat(custom); err == nil {
			return true, custom
		}
	}

	aiCLICacheMu.Lock()
	defer aiCLICacheMu.Unlock()
	if ent, ok := aiCLICache[canonical]; ok && ent.envPath == custom && time.Since(ent.checked) < 30*time.Second {
		return ent.found, ent.path
	}

	found := false
	resolved := ""
	if p, err := exec.LookPath(bin); err == nil && p != "" {
		found = true
		resolved = p
	}
	aiCLICache[canonical] = cliCacheEntry{
		envPath: custom,
		found:   found,
		path:    resolved,
		checked: time.Now(),
	}
	return found, resolved
}

// DetectLocalAICLIs scans all supported local AI CLI binaries and returns short family keys mapped to resolved paths.
func DetectLocalAICLIs() map[string]string {
	targets := []struct {
		key      string
		provider string
	}{
		{key: "copilot", provider: "copilot-sdk"},
		{key: "claude", provider: "claude-cli"},
		{key: "codex", provider: "codex-cli"},
		{key: "antigravity", provider: "antigravity-cli"},
		{key: "gemini", provider: "gemini-cli"},
	}
	out := make(map[string]string, len(targets))
	for _, t := range targets {
		if ok, p := DetectAICLI(t.provider); ok {
			out[t.key] = p
		}
	}
	return out
}
