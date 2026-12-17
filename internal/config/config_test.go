package config

import (
	"os"
	"path/filepath"
	"testing"
)

// @relation(SPEC-007)
func TestLoadYAMLAndEnvPrecedence(t *testing.T) {
	dir := t.TempDir()
	yamlFile := filepath.Join(dir, "demi.yaml")
	envFile := filepath.Join(dir, ".env")

	yamlBody := `
addr: "0.0.0.0:9090"
db_path: "team.db"
poll_interval_sec: 60
github:
  repos:
    - owner: "my-org"
      repo: "my-app"
      default_branch: "main"
ai:
  provider: "copilot_sdk"
  model: "gpt-5"
`
	if err := os.WriteFile(yamlFile, []byte(yamlBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envFile, []byte("GITHUB_TOKEN=from_dotenv\nCOPILOT_MODEL=gpt-5.4\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("COPILOT_MODEL", "")
	t.Setenv("DEMI_ADDR", "127.0.0.1:7777")

	cfg, err := Load(yamlFile, envFile)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Addr != "127.0.0.1:7777" {
		t.Fatalf("expected env override addr, got %s", cfg.Addr)
	}
	if cfg.DBPath != "team.db" || cfg.PollIntervalSec != 60 {
		t.Fatalf("unexpected yaml values: %+v", cfg)
	}
	if cfg.GitHub.Token != "from_dotenv" {
		t.Fatalf("expected token from .env, got %q", cfg.GitHub.Token)
	}
	if cfg.AI.Model != "gpt-5.4" {
		t.Fatalf("expected model override from .env, got %q", cfg.AI.Model)
	}
	if len(cfg.GitHub.Repos) != 1 || cfg.GitHub.Repos[0].Repo != "my-app" {
		t.Fatalf("expected 1 repo from yaml, got %+v", cfg.GitHub.Repos)
	}
}

func TestLoadVerifyRunnersFromYAML(t *testing.T) {
	dir := t.TempDir()
	yamlFile := filepath.Join(dir, "demi.yaml")
	yamlBody := `
verify:
  runners:
    - name: "go-backend"
      kind: "go_test"
      dir: "."
    - name: "frontend-vitest"
      kind: "vitest"
      dir: "frontend"
      timeout_sec: 60
    - name: "python-junit"
      kind: "junit"
      report_file: "reports/junit.xml"
`
	if err := os.WriteFile(yamlFile, []byte(yamlBody), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(yamlFile, "")
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(cfg.Verify.Runners) != 3 {
		t.Fatalf("expected 3 runners, got %d", len(cfg.Verify.Runners))
	}
	if cfg.Verify.Runners[0].Name != "go-backend" || cfg.Verify.Runners[1].Kind != "vitest" || cfg.Verify.Runners[1].TimeoutSec != 60 || cfg.Verify.Runners[2].ReportFile != "reports/junit.xml" {
		t.Fatalf("unexpected runners parsed: %+v", cfg.Verify.Runners)
	}
}
