package ai

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// @relation(SPEC-023#AC-1, SPEC-023#AC-3, SPEC-023#AC-4)

const agyInlinePromptLimit = 20000

// CLIExecFunc runs a local CLI binary and returns separated stdout and stderr streams.
type CLIExecFunc func(ctx context.Context, dir string, stdin string, bin string, args ...string) (stdout string, stderr string, err error)

func defaultCLIExec(ctx context.Context, dir string, stdin string, bin string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	err := cmd.Run()
	return stdoutBuf.String(), stderrBuf.String(), err
}

// AgentCLIClient wraps local AI coding agent CLIs (claude, codex, agy, gemini) for both inference and worktree execution.
type AgentCLIClient struct {
	Kind    string // "claude-cli" | "codex-cli" | "antigravity-cli" | "gemini-cli"
	CLIPath string
	Model   string
	Exec    CLIExecFunc

	mu sync.RWMutex
}

// AntigravityCLIClient extends AgentCLIClient with dynamic model listing via `agy models`.
type AntigravityCLIClient struct {
	*AgentCLIClient
}

func (c *AgentCLIClient) canonicalKind() string {
	return NormalizeProvider(c.Kind)
}

func (c *AgentCLIClient) getModel() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return strings.TrimSpace(c.Model)
}

// SetModel updates the active CLI model in a thread-safe manner.
func (c *AgentCLIClient) SetModel(model string) {
	c.mu.Lock()
	c.Model = strings.TrimSpace(model)
	c.mu.Unlock()
}

func (c *AgentCLIClient) resolveBinary() string {
	if p := strings.TrimSpace(c.CLIPath); p != "" {
		return p
	}
	if ok, p := DetectAICLI(c.canonicalKind()); ok {
		return p
	}
	return defaultCLIBinary(c.canonicalKind())
}

func (c *AgentCLIClient) execFn() CLIExecFunc {
	if c.Exec != nil {
		return c.Exec
	}
	return defaultCLIExec
}

func (c *AgentCLIClient) Name() string {
	kind := c.canonicalKind()
	model := c.getModel()
	if model == "" {
		return kind
	}
	return kind + ":" + model
}

func cliError(kind string, err error, stderr, stdout string) error {
	detail := strings.TrimSpace(stderr)
	if detail == "" {
		detail = strings.TrimSpace(stdout)
	}
	if detail != "" {
		return fmt.Errorf("%s failed: %w (%s)", kind, err, truncate(detail, 300))
	}
	return fmt.Errorf("%s failed: %w", kind, err)
}

// Complete runs a non-interactive text completion through the configured local AI CLI.
func (c *AgentCLIClient) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	kind := c.canonicalKind()
	bin := c.resolveBinary()
	model := c.getModel()
	runDir := os.TempDir()
	execFn := c.execFn()

	switch kind {
	case "antigravity-cli":
		combined := "Respond directly with the requested output only. Do not call tools, run commands, or edit files.\n\n[SYSTEM]\n" + systemPrompt + "\n\n[USER]\n" + userPrompt
		args := []string{"--disable-slash-commands", "--output-format", "text"}
		if model != "" {
			args = append(args, "--model", model)
		}
		if len(combined) > agyInlinePromptLimit {
			tmpDir, err := os.MkdirTemp("", "demi-agy-*")
			if err != nil {
				return "", fmt.Errorf("create temp prompt dir: %w", err)
			}
			defer func() { _ = os.RemoveAll(tmpDir) }()
			promptPath := filepath.Join(tmpDir, "prompt.md")
			if err := os.WriteFile(promptPath, []byte(combined), 0o600); err != nil {
				return "", fmt.Errorf("write temp prompt: %w", err)
			}
			args = append(args, "--add-dir", tmpDir, "--print", "Read "+promptPath+" and reply directly to its instructions without modifying any files.")
		} else {
			args = append(args, "--print", combined)
		}
		stdout, stderr, err := execFn(ctx, runDir, "", bin, args...)
		if err != nil {
			return "", cliError(kind, err, stderr, stdout)
		}
		return strings.TrimSpace(stdout), nil

	case "claude-cli":
		sys := "Do not use tools or modify files. Respond directly.\n\n" + systemPrompt
		args := []string{"-p", "--output-format", "text", "--system-prompt", sys}
		if model != "" {
			args = append(args, "--model", model)
		}
		stdout, stderr, err := execFn(ctx, runDir, userPrompt, bin, args...)
		if err != nil {
			return "", cliError(kind, err, stderr, stdout)
		}
		return strings.TrimSpace(stdout), nil

	case "codex-cli":
		outFile, err := os.CreateTemp("", "demi-codex-*.txt")
		if err != nil {
			return "", fmt.Errorf("create codex output file: %w", err)
		}
		outPath := outFile.Name()
		_ = outFile.Close()
		defer func() { _ = os.Remove(outPath) }()

		args := []string{"exec", "--skip-git-repo-check", "--sandbox", "read-only", "-o", outPath}
		if model != "" {
			args = append(args, "-m", model)
		}
		args = append(args, "-")
		stdin := "[SYSTEM]\n" + systemPrompt + "\n\n[USER]\n" + userPrompt
		stdout, stderr, runErr := execFn(ctx, runDir, stdin, bin, args...)
		if runErr != nil {
			return "", cliError(kind, runErr, stderr, stdout)
		}
		if b, readErr := os.ReadFile(outPath); readErr == nil && len(strings.TrimSpace(string(b))) > 0 {
			return strings.TrimSpace(string(b)), nil
		}
		return strings.TrimSpace(stdout), nil

	case "gemini-cli":
		var args []string
		if model != "" {
			args = append(args, "-m", model)
		}
		args = append(args, "-p", "Follow the [SYSTEM] and [USER] instructions from stdin. Do not call tools or edit files; output only the response.")
		stdin := "[SYSTEM]\n" + systemPrompt + "\n\n[USER]\n" + userPrompt
		stdout, stderr, err := execFn(ctx, runDir, stdin, bin, args...)
		if err != nil {
			return "", cliError(kind, err, stderr, stdout)
		}
		return strings.TrimSpace(stdout), nil

	default:
		return "", fmt.Errorf("unsupported agent cli kind: %s", kind)
	}
}

// RunAgentInWorkdir executes the local AI coding CLI inside workDir to implement prompt autonomously.
func (c *AgentCLIClient) RunAgentInWorkdir(ctx context.Context, workDir, prompt string) (string, error) {
	kind := c.canonicalKind()
	bin := c.resolveBinary()
	model := c.getModel()
	execFn := c.execFn()

	switch kind {
	case "antigravity-cli":
		args := []string{"--dangerously-skip-permissions", "--disable-slash-commands", "--output-format", "text"}
		if model != "" {
			args = append(args, "--model", model)
		}
		if len(prompt) > agyInlinePromptLimit {
			taskFile := filepath.Join(workDir, ".demiurge-agy-task.md")
			if err := os.WriteFile(taskFile, []byte(prompt), 0o600); err != nil {
				return "", fmt.Errorf("write agy task file: %w", err)
			}
			defer func() { _ = os.Remove(taskFile) }()
			args = append(args, "--print", "Read .demiurge-agy-task.md in the workspace and implement all requirements in it.")
		} else {
			args = append(args, "--print", prompt)
		}
		stdout, stderr, err := execFn(ctx, workDir, "", bin, args...)
		if err != nil {
			return strings.TrimSpace(stdout), cliError(kind, err, stderr, stdout)
		}
		return strings.TrimSpace(stdout), nil

	case "claude-cli":
		args := []string{"-p", "--output-format", "text", "--dangerously-skip-permissions"}
		if model != "" {
			args = append(args, "--model", model)
		}
		stdout, stderr, err := execFn(ctx, workDir, prompt, bin, args...)
		if err != nil {
			return strings.TrimSpace(stdout), cliError(kind, err, stderr, stdout)
		}
		return strings.TrimSpace(stdout), nil

	case "codex-cli":
		outFile, err := os.CreateTemp("", "demi-codex-agent-*.txt")
		if err != nil {
			return "", fmt.Errorf("create codex output file: %w", err)
		}
		outPath := outFile.Name()
		_ = outFile.Close()
		defer func() { _ = os.Remove(outPath) }()

		args := []string{"exec", "--full-auto", "-o", outPath}
		if model != "" {
			args = append(args, "-m", model)
		}
		args = append(args, "-")
		stdout, stderr, runErr := execFn(ctx, workDir, prompt, bin, args...)
		if runErr != nil {
			return strings.TrimSpace(stdout), cliError(kind, runErr, stderr, stdout)
		}
		if b, readErr := os.ReadFile(outPath); readErr == nil && len(strings.TrimSpace(string(b))) > 0 {
			return strings.TrimSpace(string(b)), nil
		}
		return strings.TrimSpace(stdout), nil

	case "gemini-cli":
		var args []string
		if model != "" {
			args = append(args, "-m", model)
		}
		args = append(args, "--yolo", "-p", "Implement all requirements provided on stdin in this repository.")
		stdout, stderr, err := execFn(ctx, workDir, prompt, bin, args...)
		if err != nil {
			return strings.TrimSpace(stdout), cliError(kind, err, stderr, stdout)
		}
		return strings.TrimSpace(stdout), nil

	default:
		return "", fmt.Errorf("unsupported agent cli kind: %s", kind)
	}
}

// ListModels runs `agy models` and parses tab-separated `<id>\t<name>` lines from stdout only.
func (c *AntigravityCLIClient) ListModels(ctx context.Context) ([]AvailableModel, error) {
	if c == nil || c.AgentCLIClient == nil {
		return nil, fmt.Errorf("antigravity cli client is nil")
	}
	bin := c.resolveBinary()
	stdout, stderr, err := c.execFn()(ctx, os.TempDir(), "", bin, "models")
	if err != nil {
		return nil, cliError("antigravity-cli models", err, stderr, stdout)
	}
	out := parseAgyModels(stdout)
	if len(out) == 0 {
		return nil, fmt.Errorf("antigravity-cli returned no models")
	}
	return out, nil
}

func parseAgyModels(stdout string) []AvailableModel {
	lines := strings.Split(strings.ReplaceAll(stdout, "\r\n", "\n"), "\n")
	out := make([]AvailableModel, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if id, name, ok := strings.Cut(line, "\t"); ok {
			id = strings.TrimSpace(id)
			name = strings.TrimSpace(name)
			if id == "" {
				continue
			}
			if name == "" {
				name = id
			}
			out = append(out, AvailableModel{ID: id, Name: name})
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		id := fields[0]
		name := id
		if len(fields) > 1 {
			name = strings.Join(fields[1:], " ")
		}
		out = append(out, AvailableModel{ID: id, Name: name})
	}
	return out
}
