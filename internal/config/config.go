package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// TestRunnerConfig はライブ証跡エンジンで実行・取り込みするテストスイート設定
type TestRunnerConfig struct {
	Name       string   `yaml:"name"`
	Kind       string   `yaml:"kind"` // go_test | vitest | playwright | junit | custom
	Dir        string   `yaml:"dir,omitempty"`
	Command    []string `yaml:"command,omitempty"`
	ReportFile string   `yaml:"report_file,omitempty"`
	TimeoutSec int      `yaml:"timeout_sec,omitempty"`
}

// RepoConfig は起動時に自動登録するGitHub監視リポジトリ設定
type RepoConfig struct {
	Owner         string `yaml:"owner"`
	Repo          string `yaml:"repo"`
	DefaultBranch string `yaml:"default_branch"`
	LocalPath     string `yaml:"local_path"`
}

// Config はDemiurge全体の設定（優先順位: CLIフラグ > 環境変数 > demi.yaml > デフォルト）
type Config struct {
	Addr            string `yaml:"addr"`
	DBPath          string `yaml:"db_path"`
	SpecsDir        string `yaml:"specs_dir"`
	RepoRoot        string `yaml:"repo_root"`
	PollIntervalSec int    `yaml:"poll_interval_sec"`
	AdminToken      string `yaml:"admin_token"`

	Auth struct {
		ProxyEnabled      bool     `yaml:"proxy_enabled"`
		UserHeader        string   `yaml:"user_header"`
		GroupsHeader      string   `yaml:"groups_header"`
		AdminUsers        []string `yaml:"admin_users"`
		AdminGroups       []string `yaml:"admin_groups"`
		TrustedProxyCIDRs []string `yaml:"trusted_proxy_cidrs"`
	} `yaml:"auth"`

	Log struct {
		Level  string `yaml:"level"`  // debug, info, warn, error
		Format string `yaml:"format"` // text, json
	} `yaml:"log"`

	GitHub struct {
		Token string       `yaml:"token"`
		Repos []RepoConfig `yaml:"repos"`
	} `yaml:"github"`

	AI struct {
		Provider string `yaml:"provider"` // auto, copilot-sdk, anthropic, claude-cli, openai, codex-cli, gemini, antigravity-cli, gemini-cli, http, cli, mock
		Model    string `yaml:"model"`
		CLIPath  string `yaml:"cli_path"`
		CLIUrl   string `yaml:"cli_url"`
		APIUrl   string `yaml:"api_url"`
		APIKey   string `yaml:"api_key"`
		CLICmd   string `yaml:"cli_cmd"`
	} `yaml:"ai"`

	Runner struct {
		AgentCmd        string `yaml:"agent_cmd"`
		TestCmd         string `yaml:"test_cmd"`
		CopilotAssignee string `yaml:"copilot_assignee"`
	} `yaml:"runner"`

	Verify struct {
		Runners []TestRunnerConfig `yaml:"runners"`
	} `yaml:"verify"`
}

// Default はデフォルト設定を返す
func Default() Config {
	var c Config
	c.Addr = "127.0.0.1:8080"
	c.DBPath = "demiurge.db"
	c.SpecsDir = "./specs"
	c.RepoRoot = "."
	c.PollIntervalSec = 120
	c.Auth.UserHeader = "X-Forwarded-User"
	c.Auth.GroupsHeader = "X-Forwarded-Groups"
	c.Auth.TrustedProxyCIDRs = []string{"127.0.0.1/32", "::1/128"}
	c.Log.Level = "info"
	c.Log.Format = "text"
	c.AI.Provider = "auto"
	c.AI.Model = ""
	c.Runner.CopilotAssignee = "copilot-swe-agent"
	return c
}

// LoadDotEnv は .env ファイルが存在すれば読み込む（既に設定済みの環境変数は上書きしない）
func LoadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	return sc.Err()
}

// @relation(SPEC-007)
// Load は .env → YAML設定ファイル → 環境変数の順に読み込み、マージしたConfigを返す
func Load(yamlPath, envPath string) (Config, error) {
	if envPath != "" {
		if err := LoadDotEnv(envPath); err != nil {
			return Config{}, fmt.Errorf("load %s: %w", envPath, err)
		}
	}

	cfg := Default()
	if yamlPath != "" {
		data, err := os.ReadFile(yamlPath)
		if err != nil {
			if !os.IsNotExist(err) {
				return Config{}, fmt.Errorf("read %s: %w", yamlPath, err)
			}
		} else {
			if err := yaml.Unmarshal(data, &cfg); err != nil {
				return Config{}, fmt.Errorf("parse %s: %w", yamlPath, err)
			}
		}
	}

	applyEnv(&cfg)
	return cfg, nil
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("DEMI_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("DEMI_DB"); v != "" {
		cfg.DBPath = v
	}
	if v := os.Getenv("DEMI_SPECS_DIR"); v != "" {
		cfg.SpecsDir = v
	}
	if v := os.Getenv("DEMI_REPO_ROOT"); v != "" {
		cfg.RepoRoot = v
	}
	if v := os.Getenv("DEMI_POLL_SEC"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.PollIntervalSec = n
		}
	}
	if v := os.Getenv("DEMI_ADMIN_TOKEN"); v != "" {
		cfg.AdminToken = v
	}
	if v := strings.TrimSpace(strings.ToLower(os.Getenv("DEMI_AUTH_PROXY_ENABLED"))); v == "1" || v == "true" {
		cfg.Auth.ProxyEnabled = true
	}
	if v := strings.TrimSpace(os.Getenv("DEMI_AUTH_PROXY_USER_HEADER")); v != "" {
		cfg.Auth.UserHeader = v
	}
	if v := strings.TrimSpace(os.Getenv("DEMI_AUTH_PROXY_GROUPS_HEADER")); v != "" {
		cfg.Auth.GroupsHeader = v
	}
	if v := os.Getenv("DEMI_ADMIN_USERS"); v != "" {
		cfg.Auth.AdminUsers = splitCSV(v)
	}
	if v := os.Getenv("DEMI_ADMIN_GROUPS"); v != "" {
		cfg.Auth.AdminGroups = splitCSV(v)
	}
	if v := os.Getenv("DEMI_AUTH_PROXY_TRUSTED_CIDRS"); v != "" {
		cfg.Auth.TrustedProxyCIDRs = splitCSV(v)
	}
	if v := os.Getenv("DEMI_LOG_LEVEL"); v != "" {
		cfg.Log.Level = v
	}
	if v := os.Getenv("DEMI_LOG_FORMAT"); v != "" {
		cfg.Log.Format = v
	}
	if v := os.Getenv("GITHUB_TOKEN"); v != "" {
		cfg.GitHub.Token = v
	}
	if v := os.Getenv("COPILOT_SDK"); v == "1" {
		cfg.AI.Provider = "copilot_sdk"
	}
	if v := os.Getenv("COPILOT_MODEL"); v != "" {
		cfg.AI.Model = v
	}
	if v := os.Getenv("COPILOT_CLI_PATH"); v != "" {
		cfg.AI.CLIPath = v
	}
	if v := os.Getenv("COPILOT_CLI_URL"); v != "" {
		cfg.AI.CLIUrl = v
	}
	if v := os.Getenv("COPILOT_API_URL"); v != "" {
		cfg.AI.APIUrl = v
	}
	if v := os.Getenv("COPILOT_API_KEY"); v != "" {
		cfg.AI.APIKey = v
	}
	if v := os.Getenv("COPILOT_CLI_CMD"); v != "" {
		cfg.AI.CLICmd = v
	}
	if v := strings.TrimSpace(os.Getenv("DEMI_AI_PROVIDER")); v != "" {
		cfg.AI.Provider = v
	}
	if v := strings.TrimSpace(os.Getenv("DEMI_AI_MODEL")); v != "" {
		cfg.AI.Model = v
	}
	if v := strings.TrimSpace(os.Getenv("DEMI_AI_API_URL")); v != "" {
		cfg.AI.APIUrl = v
	}
	if v := strings.TrimSpace(os.Getenv("DEMI_AI_API_KEY")); v != "" {
		cfg.AI.APIKey = v
	}
	if v := os.Getenv("DEMI_AGENT_CMD"); v != "" {
		cfg.Runner.AgentCmd = v
	}
	if v := os.Getenv("DEMI_TEST_CMD"); v != "" {
		cfg.Runner.TestCmd = v
	}
	if v := os.Getenv("COPILOT_ASSIGNEE"); v != "" {
		cfg.Runner.CopilotAssignee = v
	}
}
