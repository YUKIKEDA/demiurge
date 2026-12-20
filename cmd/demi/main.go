package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/config"
	"demiurge/internal/db"
	"demiurge/internal/github"
	"demiurge/internal/logging"
	"demiurge/internal/mcp"
	"demiurge/internal/runner"
	"demiurge/internal/verify"
)

//go:embed all:web/dist
var webFS embed.FS

func main() {
	cfgPath := flag.String("config", "demi.yaml", "Path to YAML configuration file")
	envPath := flag.String("env", ".env", "Path to .env file")
	svcCmd := flag.String("svc", "", "Windows service control: install, uninstall, start, stop")
	addrFlag := flag.String("addr", "", "HTTP listen address (overrides config)")
	dbFlag := flag.String("db", "", "SQLite database file path (overrides config)")
	specsFlag := flag.String("specs", "", "Specs directory for startup auto-bootstrap and Product Charter (default ./specs)")
	pollFlag := flag.Int("poll", 0, "GitHub polling interval in seconds (overrides config)")
	bootstrapPath := flag.String("bootstrap", "", "Bootstrap specs/ directory (Markdown + YAML Frontmatter) into DB")
	exportDir := flag.String("export", "", "Export SQLite items back to specs/{req,spec,adr}/*.md and exit")
	selfCheck := flag.Bool("self-check", false, "Run structural @relation and strict EARS self-verification against local repo and exit")
	evidencePack := flag.Bool("evidence-pack", false, "Generate a frozen release quality Evidence Pack (HTML / Markdown / JSON) and exit")
	evidenceTitle := flag.String("evidence-title", "", "Optional custom title for -evidence-pack")
	evidenceLiveTests := flag.Bool("live-tests", false, "Run live tests when generating -evidence-pack")
	onboardFlag := flag.Bool("onboard", false, "Analyze an existing repository (read-only) and output STORY/REQ/EARS-SPEC drafts and @relation proposals")
	onboardFormat := flag.String("onboard-format", "markdown", "Output format for -onboard: markdown or json")
	onboardOut := flag.String("onboard-out", "", "Optional output file path for -onboard (stdout when omitted)")
	repoRoot := flag.String("repo-root", "", "Repository root directory for self-check, onboarding, and live evidence scanning (default .)")
	ciReport := flag.Bool("ci-report", false, "Generate CI/PR assurance report (markdown, json, or sarif) and exit")
	baseRef := flag.String("base", "origin/main", "Base git ref for -ci-report diff calculation")
	formatFlag := flag.String("format", "", "Output format for -evidence-pack (html, markdown/md, json; default html) or -ci-report (markdown, json, sarif; default markdown)")
	outFlag := flag.String("out", "", "Optional output file path for -evidence-pack or -ci-report (defaults to stdout)")
	githubMock := flag.Bool("github-mock", false, "Start in stateful in-memory GitHub mock mode for offline verification")
	mcpMode := flag.Bool("mcp", false, "Start built-in read-only MCP server over stdio for AI coding agents")
	flag.Parse()

	if *svcCmd != "" {
		if err := handleServiceControl(*svcCmd, *cfgPath); err != nil {
			log.Fatalf("service %s failed: %v", *svcCmd, err)
		}
		return
	}

	cfg, err := config.Load(*cfgPath, *envPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	logging.Init(cfg.Log.Level, cfg.Log.Format)
	if *addrFlag != "" {
		cfg.Addr = *addrFlag
	}
	if *dbFlag != "" {
		cfg.DBPath = *dbFlag
	}
	if *specsFlag != "" {
		cfg.SpecsDir = *specsFlag
	}
	if *repoRoot != "" {
		cfg.RepoRoot = *repoRoot
	}
	if *pollFlag > 0 {
		cfg.PollIntervalSec = *pollFlag
	}

	if *bootstrapPath != "" || *exportDir != "" || *selfCheck || *ciReport || *evidencePack {
		evOpts := cliEvidencePackOptions{
			Enabled:      *evidencePack,
			Format:       *formatFlag,
			OutPath:      *outFlag,
			Title:        *evidenceTitle,
			RunLiveTests: *evidenceLiveTests,
		}
		code, err := runCLIMode(cfg.DBPath, *bootstrapPath, *exportDir, *selfCheck, *ciReport, cfg.SpecsDir, cfg.RepoRoot, *baseRef, *formatFlag, *outFlag, evOpts)
		if err != nil {
			log.Fatalf("%v", err)
		}
		if code != 0 {
			os.Exit(code)
		}
		if *exportDir != "" || *selfCheck || *ciReport || *evidencePack {
			return
		}
	}

	if *onboardFlag {
		if err := runOnboardCLI(context.Background(), cfg, *onboardFormat, *onboardOut); err != nil {
			log.Fatalf("onboard failed: %v", err)
		}
		return
	}

	if *mcpMode {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		mcpErr := runMCPMode(ctx, cfg)
		cancel()
		if mcpErr != nil {
			log.SetOutput(os.Stderr)
			log.Fatalf("mcp server error: %v", mcpErr)
		}
		return
	}

	enableGHMock := *githubMock || strings.EqualFold(strings.TrimSpace(os.Getenv("DEMI_GITHUB_MOCK")), "true") || strings.TrimSpace(os.Getenv("DEMI_GITHUB_MOCK")) == "1"
	runServer := func(ctx context.Context) error {
		return startDemiurge(ctx, cfg, enableGHMock)
	}

	if isRunningAsService() {
		if err := runAsWindowsService(runServer); err != nil {
			log.Fatalf("windows service error: %v", err)
		}
		return
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	runErr := runServer(ctx)
	cancel()
	if runErr != nil {
		log.Fatalf("server error: %v", runErr)
	}
}

func startDemiurge(ctx context.Context, cfg config.Config, enableGHMock bool) error {
	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() { _ = store.Close() }()

	// 起動時に ./specs ディレクトリが存在する場合は自動読込して空画面を防ぐ
	specsLoaded := false
	if cfg.SpecsDir != "" {
		if st, statErr := os.Stat(cfg.SpecsDir); statErr == nil && st.IsDir() {
			n, bootErr := verify.BootstrapFromDir(ctx, store, cfg.SpecsDir)
			if bootErr != nil {
				log.Printf("[bootstrap] auto-load %s warning: %v", cfg.SpecsDir, bootErr)
			} else {
				specsLoaded = true
				log.Printf("[bootstrap] auto-synced %s (newly created: %d)", cfg.SpecsDir, n)
				if sn, sErr := verify.SyncStrategyFromDir(ctx, store, cfg.SpecsDir); sErr != nil {
					log.Printf("[bootstrap] strategy sync warning: %v", sErr)
				} else if sn > 0 {
					log.Printf("[bootstrap] synced %d strategy theme(s) from %s/strategy", sn, cfg.SpecsDir)
				}
			}
			if dn, dErr := verify.SyncDiscoveryFromDir(ctx, store, cfg.SpecsDir); dErr != nil {
				log.Printf("[discovery] auto-sync %s/discovery warning: %v", cfg.SpecsDir, dErr)
			} else if dn > 0 {
				log.Printf("[discovery] auto-synced %s/discovery (newly created: %d)", cfg.SpecsDir, dn)
			}
		}
	}

	// Product Charter + 厳格EARS + ローカルコード証跡の初回静的検証を実行
	assurance := verify.NewAssuranceEngine(store, cfg.SpecsDir, cfg.RepoRoot)
	if len(cfg.Verify.Runners) > 0 {
		runners := make([]verify.TestRunnerSpec, 0, len(cfg.Verify.Runners))
		for _, rc := range cfg.Verify.Runners {
			runners = append(runners, verify.TestRunnerSpec{
				Name:       rc.Name,
				Kind:       rc.Kind,
				Dir:        rc.Dir,
				Command:    rc.Command,
				ReportFile: rc.ReportFile,
				TimeoutSec: rc.TimeoutSec,
			})
		}
		assurance.SetTestRunners(runners)
	}
	if scanErr := assurance.ScanStatic(); scanErr != nil {
		log.Printf("[assurance] initial static scan warning: %v", scanErr)
	} else {
		log.Printf("[assurance] initial static scan completed (specs=%s, repo=%s)", cfg.SpecsDir, cfg.RepoRoot)
	}

	// 初回ライブテスト検証は起動負荷を抑えるため既定で無効とし、環境変数で明示有効化された場合のみ実行する
	if shouldRunStartupLiveVerification(os.Getenv("DEMI_RUN_STARTUP_LIVE_TEST")) {
		go func() {
			if err := assurance.RunStartupLiveVerification(ctx); err != nil {
				log.Printf("[assurance] background live verification note: %v", err)
			}
		}()
	}

	// demi.yaml に定義されたリポジトリを起動時に同期登録（テンプレートのプレースホルダは除外）
	for _, r := range cfg.GitHub.Repos {
		if r.Owner != "" && r.Repo != "" && !isPlaceholderGitHubRepo(r.Owner, r.Repo) {
			if _, err := store.UpsertGitHubRepo(ctx, r.Owner, r.Repo, r.DefaultBranch, r.LocalPath); err != nil {
				log.Printf("[config] upsert repo %s/%s failed: %v", r.Owner, r.Repo, err)
			}
		}
	}

	ghClient := github.NewRESTClient(cfg.GitHub.Token)
	aiClient := initTeamAIClient(ctx, store, cfg)
	aiMgr := ai.NewClientManager(aiClient)
	defer func() { _ = aiMgr.Close() }()

	verifier := verify.NewPipeline(store, ghClient, aiClient)
	verifier.AIProvider = aiMgr.Acquire
	poller := &github.Poller{
		Store:       store,
		API:         ghClient,
		Interval:    time.Duration(cfg.PollIntervalSec) * time.Second,
		Workers:     2,
		OnPRUpdated: verifier.HandlePRUpdated,
	}
	go poller.Start(ctx)

	implRunner := runner.NewHybridRunner(store, ghClient)
	defer implRunner.Wait()
	implRunner.LocalAgentCmd = cfg.Runner.AgentCmd
	implRunner.LocalTestCmd = cfg.Runner.TestCmd
	if cfg.Runner.CopilotAssignee != "" {
		implRunner.CopilotAgentAccount = cfg.Runner.CopilotAssignee
	}
	implRunner.AgentProvider = aiMgr.AcquireAgent
	if agentExec, ok := aiClient.(ai.AgentExecutor); ok {
		implRunner.Agent = agentExec
	}

	grillEngine := ai.NewGrillEngine(store, aiClient)
	grillEngine.ClientProvider = aiMgr.Acquire

	adminAuth := NewAdminAuthFromConfig(cfg)
	if bootTok, generated := adminAuth.EnsureBootstrapToken(); generated {
		fmt.Fprintf(os.Stderr, "\n============================================================\n")
		fmt.Fprintf(os.Stderr, "[ADMIN] 管理者ログイン用トークン（起動時自動生成）: %s\n", bootTok)
		fmt.Fprintf(os.Stderr, "[ADMIN] 画面左下の「管理者ログイン」から入力して管理者モードへ入れます。\n")
		fmt.Fprintf(os.Stderr, "[ADMIN] 固定する場合は環境変数 DEMI_ADMIN_TOKEN、社内SSO連携は DEMI_AUTH_PROXY_ENABLED=true を設定してください。\n")
		fmt.Fprintf(os.Stderr, "============================================================\n\n")
	}

	srvApp := &Server{
		Store:       store,
		BaseCtx:     ctx,
		AI:          aiClient,
		aiMgr:       aiMgr,
		aiMgrSeed:   aiClient,
		Grill:       grillEngine,
		Poller:      poller,
		Verifier:    verifier,
		Assurance:   assurance,
		Runner:      implRunner,
		GHToken:     cfg.GitHub.Token,
		Admin:       adminAuth,
		SpecsDir:    cfg.SpecsDir,
		SpecsLoaded: specsLoaded,
		RepoRoot:    cfg.RepoRoot,
	}

	if enableGHMock {
		srvApp.setGitHubMockMode(true, false)
	}

	mux := http.NewServeMux()
	srvApp.RegisterRoutes(mux)
	go srvApp.ensureDiscoveryScheduler().Start(ctx)

	subFS, _ := fs.Sub(webFS, "web/dist")
	fileSrv := http.FileServer(http.FS(subFS))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileSrv.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           WrapHTTP(mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("demiurge_started",
			"addr", cfg.Addr,
			"db", cfg.DBPath,
			"specs", cfg.SpecsDir,
			"ai", aiClient.Name(),
			"admin_auth_configured", cfg.AdminToken != "",
			"proxy_auth_enabled", cfg.Auth.ProxyEnabled,
			"log_level", cfg.Log.Level,
			"log_format", cfg.Log.Format,
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("demiurge_shutting_down")
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// @relation(SPEC-018, SPEC-023#AC-1)
func initTeamAIClient(ctx context.Context, store *db.Store, cfg config.Config) ai.Client {
	if store != nil {
		raw, err := store.GetAppSetting(ctx, teamAIConfigSettingKey)
		if err == nil && strings.TrimSpace(raw) != "" {
			var persisted ai.ProviderConfig
			if uErr := json.Unmarshal([]byte(raw), &persisted); uErr == nil {
				defaultTok := strings.TrimSpace(cfg.AI.APIKey)
				pNorm := ai.NormalizeProvider(persisted.Provider)
				if defaultTok == "" && (pNorm == "copilot-sdk" || pNorm == "http") {
					defaultTok = strings.TrimSpace(cfg.GitHub.Token)
				}
				if cl, desc, bErr := ai.BuildClientFromConfig(persisted, defaultTok); bErr == nil {
					log.Printf("[ai] restored team AI config from DB (provider=%s, active=%s)", desc.Provider, desc.ActiveName)
					return cl
				} else {
					log.Printf("[ai] persisted team AI config invalid, falling back to config: %v", bErr)
				}
			} else {
				log.Printf("[ai] failed to parse persisted team AI config, falling back to config: %v", uErr)
			}
		} else if err != nil && !errors.Is(err, db.ErrNotFound) {
			log.Printf("[ai] failed to load persisted team AI config, falling back to config: %v", err)
		}
	}
	return buildAIClient(cfg)
}

func buildAIClient(cfg config.Config) ai.Client {
	rawProvider := strings.ToLower(strings.TrimSpace(cfg.AI.Provider))
	if rawProvider == "" || rawProvider == "auto" {
		if cfg.AI.CLIPath != "" || cfg.AI.CLIUrl != "" {
			return &ai.CopilotSDKClient{
				Model:   cfg.AI.Model,
				CLIPath: cfg.AI.CLIPath,
				CLIUrl:  cfg.AI.CLIUrl,
				Token:   cfg.GitHub.Token,
			}
		}
		if cfg.AI.APIUrl != "" {
			tok := cfg.AI.APIKey
			if tok == "" {
				tok = cfg.GitHub.Token
			}
			return &ai.CopilotHTTPClient{Endpoint: cfg.AI.APIUrl, Token: tok, Model: cfg.AI.Model}
		}
		if cfg.AI.CLICmd != "" {
			return &ai.CLIClient{Command: cfg.AI.CLICmd}
		}
		return ai.NewDefaultClient()
	}

	provider := ai.NormalizeProvider(rawProvider)
	defaultTok := strings.TrimSpace(cfg.AI.APIKey)
	if defaultTok == "" && (provider == "copilot-sdk" || provider == "http") {
		defaultTok = strings.TrimSpace(cfg.GitHub.Token)
	}
	cl, _, err := ai.BuildClientFromConfig(ai.ProviderConfig{
		Provider: provider,
		Model:    cfg.AI.Model,
		CLIPath:  cfg.AI.CLIPath,
		CLIUrl:   cfg.AI.CLIUrl,
		CLICmd:   cfg.AI.CLICmd,
		APIUrl:   cfg.AI.APIUrl,
		Token:    defaultTok,
	}, defaultTok)
	if err != nil {
		log.Printf("[ai] failed to build configured provider %q, falling back to mock: %v", rawProvider, err)
		return &ai.MockClient{}
	}
	return cl
}

type cliEvidencePackOptions struct {
	Enabled      bool
	Format       string
	OutPath      string
	Title        string
	RunLiveTests bool
}

// @relation(SPEC-008)
// @relation(SPEC-010)
// @relation(SPEC-014)
// @relation(SPEC-022)
func runCLIMode(dbPath, bootstrapPath, exportDir string, selfCheck, ciReport bool, specsDir, repoRoot, baseRef, format, outPath string, evOpts cliEvidencePackOptions) (int, error) {
	st, err := db.Open(dbPath)
	if err != nil {
		return 1, fmt.Errorf("failed to open db: %w", err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	if bootstrapPath != "" {
		n, err := verify.BootstrapFromDir(ctx, st, bootstrapPath)
		if err != nil {
			return 1, fmt.Errorf("bootstrap failed: %w", err)
		}
		fmt.Printf("[bootstrap] synced %s (newly created: %d)\n", bootstrapPath, n)
	}
	if exportDir != "" {
		n, err := verify.ExportToDir(ctx, st, exportDir)
		if err != nil {
			return 1, fmt.Errorf("export failed: %w", err)
		}
		fmt.Printf("[export] wrote %d markdown specs to %s\n", n, exportDir)
		if !selfCheck && !ciReport && !evOpts.Enabled {
			return 0, nil
		}
	}
	if selfCheck {
		rep, err := verify.CheckLocalRepo(ctx, st, repoRoot)
		if err != nil {
			return 1, fmt.Errorf("self-check failed: %w", err)
		}
		for _, sp := range rep.Specs {
			mark := "PASS"
			if !sp.Passed {
				mark = "FAIL"
			}
			fmt.Printf("[%s] %s (%s) — %s\n", mark, sp.SpecKey, sp.Title, sp.Reason)
		}
		if len(rep.OrphanKeys) > 0 {
			fmt.Printf("[FAIL] orphan @relation tags: %v\n", rep.OrphanKeys)
		}
		if len(rep.OrphanACTags) > 0 {
			fmt.Printf("[FAIL] orphan AC @relation tags: %v\n", rep.OrphanACTags)
		}
		for _, gv := range rep.GlossaryViolations {
			fmt.Printf("[FAIL] glossary: %s\n", gv.Message)
		}
		eng := verify.NewAssuranceEngine(st, specsDir, repoRoot)
		if scanErr := eng.ScanStatic(); scanErr == nil {
			_, _, _ = eng.RecordSnapshot(ctx, "self_check")
		}
		if !rep.AllPassed {
			return 1, nil
		}
		fmt.Printf("Self-check passed: %d/%d specs verified (strict EARS + @relation).\n", len(rep.Specs), len(rep.Specs))
	}
	if ciReport {
		rep, repErr := verify.BuildCIReport(ctx, st, verify.CIReportOptions{
			RepoRoot: repoRoot,
			SpecsDir: specsDir,
			BaseRef:  baseRef,
		})
		if repErr != nil {
			return 1, fmt.Errorf("ci-report failed: %w", repErr)
		}
		var outBytes []byte
		switch strings.ToLower(strings.TrimSpace(format)) {
		case "", "markdown", "md":
			outBytes = []byte(verify.FormatCIReportMarkdown(rep))
		case "json":
			var fmtErr error
			outBytes, fmtErr = verify.FormatCIReportJSON(rep)
			if fmtErr != nil {
				return 1, fmtErr
			}
		case "sarif":
			var fmtErr error
			outBytes, fmtErr = verify.FormatCIReportSARIF(rep)
			if fmtErr != nil {
				return 1, fmtErr
			}
		default:
			return 1, fmt.Errorf("unsupported -format %q (use markdown, json, or sarif)", format)
		}
		if strings.TrimSpace(outPath) != "" {
			if wErr := os.WriteFile(outPath, outBytes, 0o600); wErr != nil {
				return 1, fmt.Errorf("write ci-report to %s: %w", outPath, wErr)
			}
		} else {
			_, _ = os.Stdout.Write(outBytes)
		}
		if !rep.Passed {
			return 1, nil
		}
	}
	if evOpts.Enabled {
		engine := verify.NewAssuranceEngine(st, specsDir, repoRoot)
		pack, err := verify.BuildEvidencePack(ctx, engine, verify.EvidencePackOptions{
			Title:        strings.TrimSpace(evOpts.Title),
			RunLiveTests: evOpts.RunLiveTests,
		})
		if err != nil {
			return 1, fmt.Errorf("evidence-pack failed: %w", err)
		}
		fmtName := strings.ToLower(strings.TrimSpace(evOpts.Format))
		if fmtName == "" {
			fmtName = "html"
		}
		var payload []byte
		switch fmtName {
		case "html":
			var htmlStr string
			htmlStr, err = verify.FormatEvidencePackHTML(pack)
			payload = []byte(htmlStr)
		case "markdown", "md":
			fmtName = "markdown"
			payload = []byte(verify.FormatEvidencePackMarkdown(pack))
		case "json":
			payload, err = verify.FormatEvidencePackJSON(pack)
		default:
			return 1, fmt.Errorf("unsupported -format %q (use html, markdown, or json)", evOpts.Format)
		}
		if err != nil {
			return 1, fmt.Errorf("format evidence-pack (%s) failed: %w", fmtName, err)
		}
		evOutPath := strings.TrimSpace(evOpts.OutPath)
		if evOutPath == "" {
			if _, err := os.Stdout.Write(payload); err != nil {
				return 1, fmt.Errorf("write evidence-pack to stdout: %w", err)
			}
			return 0, nil
		}
		if dir := filepath.Dir(evOutPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return 1, fmt.Errorf("create output dir %s: %w", dir, err)
			}
		}
		if err := os.WriteFile(evOutPath, payload, 0o600); err != nil {
			return 1, fmt.Errorf("write evidence-pack to %s: %w", evOutPath, err)
		}
		fmt.Printf("[evidence-pack] wrote %s (%d bytes) to %s (commit=%s, specs=%d, warnings=%d)\n",
			fmtName, len(payload), evOutPath, pack.CommitSHA, len(pack.Specs), len(pack.Warnings))
	}
	return 0, nil
}

// @relation(SPEC-008)
// runMCPMode starts the built-in read-only MCP server over stdio without mutating SQLite or workspace files.
func runMCPMode(ctx context.Context, cfg config.Config) error {
	// Ensure diagnostic logs never corrupt stdout JSON-RPC frames.
	log.SetOutput(os.Stderr)

	var store *db.Store
	var openErr error

	if cfg.DBPath != "" {
		if st, statErr := os.Stat(cfg.DBPath); statErr == nil && !st.IsDir() {
			store, openErr = db.OpenReadOnly(cfg.DBPath)
			if openErr == nil {
				// If the on-disk DB exists but has no items yet, prefer an in-memory bootstrap from specs/.
				if items, listErr := store.ListItems(ctx, "", "", ""); listErr == nil && len(items) == 0 && cfg.SpecsDir != "" {
					_ = store.Close()
					store = nil
				}
			}
		}
	}

	if store == nil {
		store, openErr = db.Open(":memory:")
		if openErr != nil {
			return fmt.Errorf("open in-memory db for mcp: %w", openErr)
		}
		if cfg.SpecsDir != "" {
			if st, statErr := os.Stat(cfg.SpecsDir); statErr == nil && st.IsDir() {
				if _, bootErr := verify.BootstrapFromDir(ctx, store, cfg.SpecsDir); bootErr != nil {
					log.Printf("[mcp] in-memory specs bootstrap warning: %v", bootErr)
				}
			}
		}
	}
	defer func() { _ = store.Close() }()

	assurance := verify.NewAssuranceEngine(store, cfg.SpecsDir, cfg.RepoRoot)
	_ = assurance.ScanStatic()

	mcpSrv := mcp.NewServer(store, assurance, cfg.SpecsDir, cfg.RepoRoot)
	return mcpSrv.ServeStdio(ctx, os.Stdin, os.Stdout)
}

// @relation(SPEC-003)
// @relation(SPEC-008)
// @relation(SPEC-009)
// @relation(SPEC-010)
func runOnboardCLI(ctx context.Context, cfg config.Config, format, outPath string) error {
	aiClient := buildAIClient(cfg)
	rep, err := verify.RunReverseOnboarding(ctx, aiClient, cfg.RepoRoot)
	if err != nil {
		return err
	}
	fmtName := strings.ToLower(strings.TrimSpace(format))
	if fmtName == "" {
		fmtName = "markdown"
	}
	var payload []byte
	switch fmtName {
	case "markdown", "md":
		fmtName = "markdown"
		payload = []byte(verify.FormatOnboardReportMarkdown(rep))
	case "json":
		payload, err = verify.FormatOnboardReportJSON(rep)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported -onboard-format %q (use markdown or json)", format)
	}
	out := strings.TrimSpace(outPath)
	if out == "" {
		_, err = os.Stdout.Write(payload)
		return err
	}
	if dir := filepath.Dir(out); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(out, payload, 0o600); err != nil {
		return err
	}
	fmt.Printf("[onboard] wrote %s (%d bytes) to %s (drafts: story=%d req=%d spec=%d, ears_valid=%d/%d, relations=%d)\n",
		fmtName, len(payload), out, rep.Summary.TotalStories, rep.Summary.TotalReqs, rep.Summary.TotalSpecs,
		rep.Summary.EARSValidSpecs, rep.Summary.TotalSpecs, rep.Summary.TotalRelations)
	return nil
}

func shouldRunStartupLiveVerification(envValue string) bool {
	return strings.TrimSpace(envValue) == "1"
}

func isPlaceholderGitHubRepo(owner, repo string) bool {
	o := strings.ToLower(strings.TrimSpace(owner))
	r := strings.ToLower(strings.TrimSpace(repo))
	return o == "your-org" || r == "your-repo"
}
