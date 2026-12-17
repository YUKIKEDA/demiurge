package verify

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"demiurge/internal/db"
)

// ProductPersona describes a target user persona defined in specs/product.md.
type ProductPersona struct {
	Role string `yaml:"role" json:"role"`
	Goal string `yaml:"goal" json:"goal"`
}

// ProductCharter represents specs/product.md (purpose, personas, principles, non-goals).
type ProductCharter struct {
	Loaded     bool             `yaml:"-" json:"loaded"`
	SourceFile string           `yaml:"-" json:"source_file"`
	Name       string           `yaml:"name" json:"name"`
	Tagline    string           `yaml:"tagline" json:"tagline"`
	Version    string           `yaml:"version" json:"version"`
	RepoURL    string           `yaml:"repo_url" json:"repo_url"`
	Purpose    string           `yaml:"purpose" json:"purpose"`
	Personas   []ProductPersona `yaml:"personas" json:"personas"`
	Principles []string         `yaml:"principles" json:"principles"`
	NonGoals   []string         `yaml:"non_goals" json:"non_goals"`
	BodyMD     string           `yaml:"-" json:"body_md"`
}

// @relation(SPEC-008)
// LoadProductCharter parses specs/product.md (YAML Frontmatter + Markdown body).
func LoadProductCharter(specsDir string) (ProductCharter, error) {
	p := filepath.Join(specsDir, "product.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return ProductCharter{
				Loaded:     false,
				SourceFile: filepath.ToSlash(p),
				Name:       "Demiurge",
				Tagline:    "Software Engineering & Quality Assurance Platform",
				Personas:   []ProductPersona{},
				Principles: []string{},
				NonGoals:   []string{},
			}, nil
		}
		return ProductCharter{}, err
	}

	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return ProductCharter{}, fmt.Errorf("%s: missing YAML frontmatter", p)
	}
	rest := text[4:]
	endIdx := strings.Index(rest, "\n---\n")
	var fmRaw, body string
	switch {
	case endIdx != -1:
		fmRaw = rest[:endIdx]
		body = strings.TrimSpace(rest[endIdx+5:])
	case strings.HasSuffix(rest, "\n---"):
		fmRaw = strings.TrimSuffix(rest, "\n---")
	default:
		return ProductCharter{}, fmt.Errorf("%s: unterminated YAML frontmatter", p)
	}

	var charter ProductCharter
	if err := yaml.Unmarshal([]byte(fmRaw), &charter); err != nil {
		return ProductCharter{}, fmt.Errorf("parse %s: %w", p, err)
	}
	charter.Loaded = true
	charter.SourceFile = filepath.ToSlash(p)
	charter.BodyMD = body
	charter.Purpose = strings.TrimSpace(charter.Purpose)
	if charter.Personas == nil {
		charter.Personas = []ProductPersona{}
	}
	if charter.Principles == nil {
		charter.Principles = []string{}
	}
	if charter.NonGoals == nil {
		charter.NonGoals = []string{}
	}
	return charter, nil
}

// CodeEvidence represents a single @relation(SPEC-xxx) reference in implementation or test code.
type CodeEvidence struct {
	SpecKey    string  `json:"spec_key"`
	ACID       string  `json:"ac_id,omitempty"`
	File       string  `json:"file"`
	Line       int     `json:"line"`
	Symbol     string  `json:"symbol"`
	Package    string  `json:"package,omitempty"`
	StartLine  int     `json:"start_line"`
	Snippet    string  `json:"snippet"`
	IsTest     bool    `json:"is_test"`
	Status     string  `json:"status,omitempty"` // pass | fail | skip | not_run (tests only)
	DurationMS float64 `json:"duration_ms"`      // elapsed ms from live test runner (tests only)
	Output     string  `json:"output,omitempty"` // test output excerpt (tests only)
	Runner     string  `json:"runner,omitempty"` // test runner name (go, vitest, playwright, junit, custom)
}

// LiveTestResult stores a single test case outcome parsed from any supported test runner.
type LiveTestResult struct {
	Runner     string  `json:"runner,omitempty"`
	Package    string  `json:"package"`
	File       string  `json:"file,omitempty"`
	Test       string  `json:"test"`
	FullName   string  `json:"full_name,omitempty"`
	Status     string  `json:"status"` // pass | fail | skip
	DurationMS float64 `json:"duration_ms"`
	Output     string  `json:"output,omitempty"`
}

// ACCoverage summarizes implementation and test verification coverage for one EARS Acceptance Criterion (AC-n).
type ACCoverage struct {
	ACID         string `json:"ac_id"`
	ImplCount    int    `json:"impl_count"`
	TestCount    int    `json:"test_count"`
	PassedTests  int    `json:"passed_tests"`
	FailedTests  int    `json:"failed_tests"`
	HasDirectTag bool   `json:"has_direct_tag"`
	Status       string `json:"status"` // verified | static_ok | failed | uncovered
}

// ACCoverageSummary aggregates AC-level coverage for a SPEC to detect partial coverage ("false green").
type ACCoverageSummary struct {
	TotalAC         int          `json:"total_ac"`
	CoveredImplAC   int          `json:"covered_impl_ac"`
	CoveredTestAC   int          `json:"covered_test_ac"`
	VerifiedTestAC  int          `json:"verified_test_ac"`
	UncoveredACIDs  []string     `json:"uncovered_ac_ids"`
	HasACLevelTags  bool         `json:"has_ac_level_tags"`
	PartialCoverage bool         `json:"partial_coverage"`
	Clauses         []ACCoverage `json:"clauses"`
}

// SpecAssurance represents the full verification evidence chain for one SPEC.
type SpecAssurance struct {
	Spec            db.Item              `json:"spec"`
	REQKeys         []string             `json:"req_keys"`
	ADRKeys         []string             `json:"adr_keys"`
	EARS            EARSSpecLint         `json:"ears"`
	ACCoverage      ACCoverageSummary    `json:"ac_coverage"`
	Implementations []CodeEvidence       `json:"implementations"`
	Tests           []CodeEvidence       `json:"tests"`
	LatestPRCheck   *db.ConsistencyCheck `json:"latest_pr_check,omitempty"`
	Drift           *db.SpecDrift        `json:"drift,omitempty"`
	AssuranceStatus string               `json:"assurance_status"` // verified | static_ok | warning | failed
}

// ReqAssurance groups SPECs and ADRs under one Product Requirement (REQ).
type ReqAssurance struct {
	Req          db.Item         `json:"req"`
	StoryKeys    []string        `json:"story_keys,omitempty"`
	Specs        []SpecAssurance `json:"specs"`
	ADRs         []db.Item       `json:"adrs"`
	PassedSpecs  int             `json:"passed_specs"`
	TotalSpecs   int             `json:"total_specs"`
	HealthStatus string          `json:"health_status"` // verified | static_ok | warning | failed
}

// StoryAssurance groups functional Requirements (REQ) under one User Story (STORY).
type StoryAssurance struct {
	Story        db.Item        `json:"story"`
	Requirements []ReqAssurance `json:"requirements"`
	PassedSpecs  int            `json:"passed_specs"`
	TotalSpecs   int            `json:"total_specs"`
	HealthStatus string         `json:"health_status"` // verified | static_ok | warning | failed
}

// AssuranceSummary holds top-level commercial KPI metrics for the landing dashboard.
type AssuranceSummary struct {
	TotalStories      int     `json:"total_stories"`
	TotalReqs         int     `json:"total_reqs"`
	TotalSpecs        int     `json:"total_specs"`
	TotalADRs         int     `json:"total_adrs"`
	EARSValidSpecs    int     `json:"ears_valid_specs"`
	ImplCovered       int     `json:"impl_covered"`
	TestCovered       int     `json:"test_covered"`
	LiveTestsTotal    int     `json:"live_tests_total"`
	LiveTestsPassed   int     `json:"live_tests_passed"`
	LiveTestsFailed   int     `json:"live_tests_failed"`
	DriftWarningSpecs int     `json:"drift_warning_specs"`
	AssuranceScore    float64 `json:"assurance_score"`
}

// AssuranceReport is the complete hybrid 6-layer Product -> Story -> REQ -> EARS SPEC -> Impl -> Test payload.
type AssuranceReport struct {
	Product            ProductCharter     `json:"product"`
	Summary            AssuranceSummary   `json:"summary"`
	Stories            []StoryAssurance   `json:"stories"`
	DirectRequirements []ReqAssurance     `json:"direct_requirements"`
	Requirements       []ReqAssurance     `json:"requirements"`
	UnlinkedSpecs      []SpecAssurance    `json:"unlinked_specs"`
	OrphanKeys         []string           `json:"orphan_keys"`
	RepoRoot           string             `json:"repo_root"`
	SpecsDir           string             `json:"specs_dir"`
	LastStaticScanAt   string             `json:"last_static_scan_at"`
	LastLiveRunAt      string             `json:"last_live_run_at,omitempty"`
	LiveRunStatus      string             `json:"live_run_status"` // idle | running | passed | failed | unavailable
	LiveRunDurationMS  float64            `json:"live_run_duration_ms"`
	LiveRunError       string             `json:"live_run_error,omitempty"`
	RunnerSummaries    []RunnerRunSummary `json:"runner_summaries,omitempty"`
	DriftGitAvailable  bool               `json:"drift_git_available"`
	DriftNote          string             `json:"drift_note,omitempty"`
	NextBestActions    []NextBestAction   `json:"next_best_actions"`
	Healthy            bool               `json:"healthy"`
}

var (
	reCommentRelationLine = regexp.MustCompile(`^\s*(?://|/\*|\*|#|<!--).*@relation\(([^)]+)\)`)
	reRelationToken       = regexp.MustCompile(`(?i)\b([A-Z]+-\d+)(?:#(AC-\d+))?\b`)
	reNonGoFunc           = regexp.MustCompile(`(?:export\s+)?(?:async\s+)?function\s+([A-Za-z0-9_]+)|(?:const|let)\s+([A-Za-z0-9_]+)\s*=\s*(?:async\s+)?\(|\b(?:it|test|describe)\s*\(\s*['"\x60]([^'"\x60]+)['"\x60]|\b(?:async\s+)?def\s+([A-Za-z0-9_]+)\s*\(|\b(?:pub\s+)?(?:async\s+)?fn\s+([A-Za-z0-9_]+)\s*\(`)
)

// RelationRef represents one parsed @relation(SPEC-xxx) or @relation(SPEC-xxx#AC-n) reference.
type RelationRef struct {
	SpecKey string
	ACID    string
}

// ParseCommentRelationLine extracts all @relation(...) targets from a single comment line.
func ParseCommentRelationLine(lineText string) []RelationRef {
	m := reCommentRelationLine.FindStringSubmatch(lineText)
	if len(m) < 2 {
		return nil
	}
	matches := reRelationToken.FindAllStringSubmatch(m[1], -1)
	if len(matches) == 0 {
		return nil
	}
	refs := make([]RelationRef, 0, len(matches))
	for _, tok := range matches {
		ref := RelationRef{
			SpecKey: strings.ToUpper(tok[1]),
		}
		if len(tok) >= 3 && tok[2] != "" {
			ref.ACID = strings.ToUpper(tok[2])
		}
		refs = append(refs, ref)
	}
	return refs
}

// @relation(SPEC-010)
// ScanRepoEvidence walks repoRoot and extracts exact file, line, AST symbol, and snippet
// for every commented @relation(SPEC-xxx) annotation in implementation and test files.
func ScanRepoEvidence(repoRoot string) (implByKey map[string][]CodeEvidence, testByKey map[string][]CodeEvidence, err error) {
	implByKey = make(map[string][]CodeEvidence)
	testByKey = make(map[string][]CodeEvidence)

	modulePath := readGoModulePath(repoRoot)

	err = filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "dist" || name == "tmp" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isScannableSource(d.Name()) {
			return nil
		}

		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}

		rel, _ := filepath.Rel(repoRoot, path)
		rel = filepath.ToSlash(rel)
		isTest := isTestFile(rel)
		lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")

		var goFuncs []goFuncSpan
		var pkgPath string
		if strings.HasSuffix(strings.ToLower(rel), ".go") {
			goFuncs = parseGoFuncSpans(rel, raw)
			pkgPath = resolveGoPackagePath(modulePath, rel)
		}

		for idx, lineText := range lines {
			refs := ParseCommentRelationLine(lineText)
			if len(refs) == 0 {
				continue
			}
			lineNum := idx + 1

			symbol := ""
			if len(goFuncs) > 0 {
				symbol = findEnclosingOrNextGoFunc(goFuncs, lineNum)
			} else {
				symbol = findNextNonGoFunc(lines, idx)
			}
			if symbol == "" {
				symbol = filepath.Base(rel)
			}

			startLine, snippet := extractSnippet(lines, idx, 2, 10)
			for _, ref := range refs {
				ev := CodeEvidence{
					SpecKey:   ref.SpecKey,
					ACID:      ref.ACID,
					File:      rel,
					Line:      lineNum,
					Symbol:    symbol,
					Package:   pkgPath,
					StartLine: startLine,
					Snippet:   snippet,
					IsTest:    isTest,
				}
				if isTest {
					ev.Status = "not_run"
					testByKey[ref.SpecKey] = append(testByKey[ref.SpecKey], ev)
				} else {
					implByKey[ref.SpecKey] = append(implByKey[ref.SpecKey], ev)
				}
			}
		}
		return nil
	})
	return implByKey, testByKey, err
}

type goFuncSpan struct {
	name      string
	startLine int
	endLine   int
}

func parseGoFuncSpans(filename string, src []byte) []goFuncSpan {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil
	}
	spans := make([]goFuncSpan, 0)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil {
			continue
		}
		name := fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) > 0 {
			name = fmt.Sprintf("(%s).%s", formatExprType(fn.Recv.List[0].Type), name)
		}
		spans = append(spans, goFuncSpan{
			name:      name,
			startLine: fset.Position(fn.Pos()).Line,
			endLine:   fset.Position(fn.End()).Line,
		})
	}
	return spans
}

func formatExprType(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return "*" + formatExprType(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return formatExprType(t.X)
	default:
		return "T"
	}
}

func findEnclosingOrNextGoFunc(spans []goFuncSpan, line int) string {
	// First check if line is inside a function body.
	for _, s := range spans {
		if line >= s.startLine && line <= s.endLine {
			return s.name
		}
	}
	// Otherwise look for a function declared right below the @relation comment (within 8 lines).
	bestDist := 9
	bestName := ""
	for _, s := range spans {
		if s.startLine >= line && s.startLine-line < bestDist {
			bestDist = s.startLine - line
			bestName = s.name
		}
	}
	return bestName
}

func findNextNonGoFunc(lines []string, idx int) string {
	end := idx + 6
	if end > len(lines) {
		end = len(lines)
	}
	for i := idx; i < end; i++ {
		if m := reNonGoFunc.FindStringSubmatch(lines[i]); m != nil {
			for _, capGroup := range m[1:] {
				if capGroup != "" {
					return capGroup
				}
			}
		}
	}
	return ""
}

func extractSnippet(lines []string, centerIdx, before, after int) (int, string) {
	start := centerIdx - before
	if start < 0 {
		start = 0
	}
	end := centerIdx + after
	if end >= len(lines) {
		end = len(lines) - 1
	}
	return start + 1, strings.Join(lines[start:end+1], "\n")
}

func readGoModulePath(repoRoot string) string {
	b, err := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

func resolveGoPackagePath(modulePath, relFile string) string {
	dir := filepath.ToSlash(filepath.Dir(relFile))
	if modulePath == "" {
		return dir
	}
	if dir == "." || dir == "" {
		return modulePath
	}
	return modulePath + "/" + dir
}

type goTestEvent struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Elapsed float64 `json:"Elapsed"`
	Output  string  `json:"Output"`
}

// ParseGoTestJSON parses `go test -json` stdout lines into per-test LiveTestResult records.
func ParseGoTestJSON(data []byte) map[string]LiveTestResult {
	results := make(map[string]LiveTestResult)
	outputs := make(map[string]*strings.Builder)

	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev goTestEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		if ev.Test == "" {
			continue
		}
		k := ev.Package + "::" + ev.Test
		switch ev.Action {
		case "output":
			b, ok := outputs[k]
			if !ok {
				b = &strings.Builder{}
				outputs[k] = b
			}
			if b.Len() < 1500 {
				b.WriteString(ev.Output)
			}
		case "pass", "fail", "skip":
			outStr := ""
			if b, ok := outputs[k]; ok {
				outStr = strings.TrimSpace(b.String())
			}
			results[k] = LiveTestResult{
				Package:    ev.Package,
				Test:       ev.Test,
				Status:     ev.Action,
				DurationMS: math.Round(ev.Elapsed*10000) / 10, // 0.1ms precision
				Output:     outStr,
			}
		}
	}
	return results
}

// LiveProgressEvent describes an incremental status or test event during live verification.
type LiveProgressEvent struct {
	Type       string  `json:"type"`             // start | static_done | test | done | error
	Action     string  `json:"action,omitempty"` // run | pass | fail | skip
	Package    string  `json:"package,omitempty"`
	Test       string  `json:"test,omitempty"`
	DurationMS float64 `json:"duration_ms,omitempty"`
	Message    string  `json:"message,omitempty"`
	Passed     int     `json:"passed,omitempty"`
	Failed     int     `json:"failed,omitempty"`
	Skipped    int     `json:"skipped,omitempty"`
	Total      int     `json:"total,omitempty"`
}

// RunLiveGoTests executes `go test -json -count=1 ./...` in repoRoot and returns parsed results.
func RunLiveGoTests(ctx context.Context, repoRoot string) (map[string]LiveTestResult, float64, bool, error) {
	return RunLiveGoTestsWithProgress(ctx, repoRoot, nil)
}

// @relation(SPEC-010)
// RunLiveGoTestsWithProgress executes `go test -json -count=1 ./...` and streams parsed test events via onEvent as they arrive.
func RunLiveGoTestsWithProgress(ctx context.Context, repoRoot string, onEvent func(LiveProgressEvent)) (map[string]LiveTestResult, float64, bool, error) {
	if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err != nil {
		return nil, 0, false, fmt.Errorf("go.mod not found in %s", repoRoot)
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		return nil, 0, false, errors.New("go toolchain not available in PATH")
	}

	runCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	start := time.Now()
	cmd := exec.CommandContext(runCtx, goBin, "test", "-json", "-count=1", "./...")
	cmd.Dir = repoRoot
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdoutPipe, pipeErr := cmd.StdoutPipe()
	if pipeErr != nil {
		return nil, 0, false, pipeErr
	}
	if startErr := cmd.Start(); startErr != nil {
		return nil, 0, false, startErr
	}

	results := make(map[string]LiveTestResult)
	outputs := make(map[string]*strings.Builder)
	passedCount := 0
	failedCount := 0
	skippedCount := 0

	sc := bufio.NewScanner(stdoutPipe)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev goTestEvent
		if unmarshalErr := json.Unmarshal(line, &ev); unmarshalErr != nil {
			continue
		}
		if ev.Test == "" {
			continue
		}
		k := ev.Package + "::" + ev.Test
		switch ev.Action {
		case "output":
			b, ok := outputs[k]
			if !ok {
				b = &strings.Builder{}
				outputs[k] = b
			}
			if b.Len() < 1500 {
				b.WriteString(ev.Output)
			}
		case "pass", "fail", "skip":
			outStr := ""
			if b, ok := outputs[k]; ok {
				outStr = strings.TrimSpace(b.String())
			}
			durMS := math.Round(ev.Elapsed*10000) / 10
			results[k] = LiveTestResult{
				Package:    ev.Package,
				Test:       ev.Test,
				Status:     ev.Action,
				DurationMS: durMS,
				Output:     outStr,
			}
			switch ev.Action {
			case "pass":
				passedCount++
			case "fail":
				failedCount++
			case "skip":
				skippedCount++
			}
			if onEvent != nil {
				onEvent(LiveProgressEvent{
					Type:       "test",
					Action:     ev.Action,
					Package:    ev.Package,
					Test:       ev.Test,
					DurationMS: durMS,
					Passed:     passedCount,
					Failed:     failedCount,
					Skipped:    skippedCount,
					Total:      passedCount + failedCount + skippedCount,
				})
			}
		}
	}
	runErr := cmd.Wait()
	elapsedMS := math.Round(float64(time.Since(start).Microseconds())/100) / 10

	allPassed := runErr == nil
	for _, r := range results {
		if r.Status == "fail" {
			allPassed = false
			break
		}
	}
	if runErr != nil && len(results) == 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = runErr.Error()
		}
		return results, elapsedMS, false, errors.New(msg)
	}
	return results, elapsedMS, allPassed, nil
}

// AssuranceEngine caches Product Charter, static code evidence, and live Go test results.
type AssuranceEngine struct {
	Store    *db.Store
	SpecsDir string
	RepoRoot string

	runMu             sync.Mutex
	mu                sync.RWMutex
	product           ProductCharter
	implByKey         map[string][]CodeEvidence
	testByKey         map[string][]CodeEvidence
	runners           []TestRunnerSpec
	liveResults       map[string]LiveTestResult
	runnerSummaries   []RunnerRunSummary
	lastStaticScanAt  time.Time
	lastLiveRunAt     time.Time
	liveRunStatus     string
	liveRunDurationMS float64
	liveRunError      string
}

func NewAssuranceEngine(store *db.Store, specsDir, repoRoot string) *AssuranceEngine {
	return &AssuranceEngine{
		Store:         store,
		SpecsDir:      specsDir,
		RepoRoot:      repoRoot,
		implByKey:     make(map[string][]CodeEvidence),
		testByKey:     make(map[string][]CodeEvidence),
		liveResults:   make(map[string]LiveTestResult),
		liveRunStatus: "idle",
	}
}

// SetTestRunners configures explicit multi-language test runner suites for live verification.
func (e *AssuranceEngine) SetTestRunners(runners []TestRunnerSpec) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.runners = append([]TestRunnerSpec(nil), runners...)
}

// ScanStatic reloads specs/product.md and rescans local repository @relation annotations.
func (e *AssuranceEngine) ScanStatic() error {
	charter, err := LoadProductCharter(e.SpecsDir)
	if err != nil {
		return err
	}
	impls, tests, err := ScanRepoEvidence(e.RepoRoot)
	if err != nil {
		return err
	}

	e.mu.Lock()
	e.product = charter
	e.implByKey = impls
	e.testByKey = tests
	e.lastStaticScanAt = time.Now().UTC()
	e.mu.Unlock()
	return nil
}

// RunLiveVerification runs static rescan + `go test -json ./...` and caches live test outcomes.
func (e *AssuranceEngine) RunLiveVerification(ctx context.Context) error {
	return e.RunLiveVerificationStream(ctx, nil)
}

// @relation(SPEC-010)
// RunLiveVerificationStream runs static rescan + `go test -json ./...` while streaming progress events via onEvent.
func (e *AssuranceEngine) RunLiveVerificationStream(ctx context.Context, onEvent func(LiveProgressEvent)) error {
	e.runMu.Lock()
	defer e.runMu.Unlock()

	if onEvent != nil {
		onEvent(LiveProgressEvent{
			Type:    "start",
			Message: "静的スキャンと go test -json を開始しています...",
		})
	}

	if err := e.ScanStatic(); err != nil {
		return err
	}

	if onEvent != nil {
		onEvent(LiveProgressEvent{
			Type:    "static_done",
			Message: "静的スキャン完了。go test -json を実行中...",
		})
	}

	e.mu.Lock()
	e.liveRunStatus = "running"
	e.liveRunError = ""
	configured := append([]TestRunnerSpec(nil), e.runners...)
	e.mu.Unlock()

	runnerSpecs := DiscoverTestRunners(e.RepoRoot, configured)
	results, summaries, durMS, allPassed, err := RunAllTestRunnersWithProgress(ctx, e.RepoRoot, runnerSpecs, onEvent)

	e.mu.Lock()
	e.lastLiveRunAt = time.Now().UTC()
	e.liveRunDurationMS = durMS
	e.runnerSummaries = summaries
	if err != nil && len(results) == 0 {
		e.liveRunStatus = "unavailable"
		e.liveRunError = err.Error()
		e.mu.Unlock()
		return nil
	}
	e.liveResults = results
	if allPassed {
		e.liveRunStatus = "passed"
		e.liveRunError = ""
	} else {
		e.liveRunStatus = "failed"
		if err != nil {
			e.liveRunError = err.Error()
		}
	}
	e.mu.Unlock()
	_, _, _ = e.RecordSnapshot(ctx, "live_verify")
	return nil
}

// GetSpecEvidence returns implementation and test evidence (with live test status) for one SPEC key.
func (e *AssuranceEngine) GetSpecEvidence(specKey string) (impls []CodeEvidence, tests []CodeEvidence) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	impls = append([]CodeEvidence{}, e.implByKey[specKey]...)
	tests = e.attachLiveResultsLocked(e.testByKey[specKey])
	return impls, tests
}

func (e *AssuranceEngine) attachLiveResultsLocked(raw []CodeEvidence) []CodeEvidence {
	out := make([]CodeEvidence, 0, len(raw))
	for _, ev := range raw {
		copied := ev
		if copied.Status == "" {
			copied.Status = "not_run"
		}
		if res, ok := e.findLiveResultLocked(copied.Package, copied.File, copied.Symbol); ok {
			copied.Status = res.Status
			copied.DurationMS = res.DurationMS
			copied.Output = res.Output
			copied.Runner = res.Runner
		}
		out = append(out, copied)
	}
	return out
}

func sameTestFilePath(evidenceFile, resultFile string) bool {
	if evidenceFile == "" || resultFile == "" {
		return false
	}
	a := strings.TrimPrefix(filepath.ToSlash(evidenceFile), "./")
	b := strings.TrimPrefix(filepath.ToSlash(resultFile), "./")
	return a == b || strings.HasSuffix(a, "/"+b) || strings.HasSuffix(b, "/"+a)
}

func (e *AssuranceEngine) findLiveResultLocked(pkg, file, sym string) (LiveTestResult, bool) {
	if r, ok := e.liveResults[pkg+"::"+sym]; ok {
		return r, true
	}
	for _, r := range e.liveResults {
		if r.Test == sym && (pkg == "" || r.Package == pkg || strings.HasSuffix(r.Package, "/"+pkg)) {
			return r, true
		}
	}
	// Match non-Go tests by file + exact/nested test name.
	for _, r := range e.liveResults {
		if sameTestFilePath(file, r.File) || sameTestFilePath(file, r.Package) {
			if r.Test == sym || r.FullName == sym || strings.HasSuffix(r.FullName, " "+sym) || strings.HasSuffix(r.FullName, "> "+sym) {
				return r, true
			}
		}
	}
	// File-level aggregate match when @relation is placed at the top of a test file (symbol == basename)
	// or on a describe block that encloses multiple test cases.
	var matched []LiveTestResult
	for _, r := range e.liveResults {
		if !sameTestFilePath(file, r.File) && !sameTestFilePath(file, r.Package) {
			continue
		}
		if sym == filepath.Base(file) || strings.Contains(r.FullName, sym) {
			matched = append(matched, r)
		}
	}
	if len(matched) == 0 {
		return LiveTestResult{}, false
	}
	agg := LiveTestResult{
		Runner:  matched[0].Runner,
		Package: matched[0].Package,
		File:    matched[0].File,
		Test:    sym,
		Status:  "pass",
	}
	allSkip := true
	for _, r := range matched {
		agg.DurationMS += r.DurationMS
		switch r.Status {
		case "fail":
			agg.Status = "fail"
			if agg.Output == "" {
				agg.Output = r.Output
			}
			allSkip = false
		case "pass":
			allSkip = false
		}
	}
	if allSkip && agg.Status != "fail" {
		agg.Status = "skip"
	}
	agg.DurationMS = math.Round(agg.DurationMS*10) / 10
	return agg, true
}

// BuildReport constructs the complete Product -> REQ -> EARS SPEC -> Impl -> Test AssuranceReport.
func (e *AssuranceEngine) BuildReport(ctx context.Context) (AssuranceReport, error) {
	allItems, err := e.Store.ListItems(ctx, "", "", "")
	if err != nil {
		return AssuranceReport{}, err
	}

	itemByKey := make(map[string]db.Item, len(allItems))
	var stories, reqs, specs, adrs []db.Item
	for _, it := range allItems {
		itemByKey[it.Key] = it
		switch it.ItemType {
		case "story":
			stories = append(stories, it)
		case "req":
			reqs = append(reqs, it)
		case "spec":
			specs = append(specs, it)
		case "adr":
			adrs = append(adrs, it)
		}
	}
	sort.Slice(stories, func(i, j int) bool { return stories[i].Key < stories[j].Key })
	sort.Slice(reqs, func(i, j int) bool { return reqs[i].Key < reqs[j].Key })
	sort.Slice(specs, func(i, j int) bool { return specs[i].Key < specs[j].Key })
	sort.Slice(adrs, func(i, j int) bool { return adrs[i].Key < adrs[j].Key })

	e.mu.RLock()
	product := e.product
	lastStatic := e.lastStaticScanAt
	lastLive := e.lastLiveRunAt
	liveStatus := e.liveRunStatus
	liveDur := e.liveRunDurationMS
	liveErr := e.liveRunError
	runnerSummaries := append([]RunnerRunSummary(nil), e.runnerSummaries...)

	implSnap := make(map[string][]CodeEvidence, len(e.implByKey))
	for k, v := range e.implByKey {
		implSnap[k] = append([]CodeEvidence{}, v...)
	}
	testSnap := make(map[string][]CodeEvidence, len(e.testByKey))
	for k, v := range e.testByKey {
		testSnap[k] = e.attachLiveResultsLocked(v)
	}
	e.mu.RUnlock()

	orphanSet := make(map[string]struct{})
	for k := range implSnap {
		if _, ok := itemByKey[k]; !ok {
			orphanSet[k] = struct{}{}
		}
	}
	for k := range testSnap {
		if _, ok := itemByKey[k]; !ok {
			orphanSet[k] = struct{}{}
		}
	}
	orphanKeys := make([]string, 0, len(orphanSet))
	for k := range orphanSet {
		orphanKeys = append(orphanKeys, k)
	}
	sort.Strings(orphanKeys)

	specAssuranceMap := make(map[string]SpecAssurance, len(specs))
	specsByReq := make(map[string][]SpecAssurance)
	adrsByReq := make(map[string]map[string]db.Item)
	unlinkedSpecs := make([]SpecAssurance, 0)

	var summary AssuranceSummary
	summary.TotalStories = len(stories)
	summary.TotalReqs = len(reqs)
	summary.TotalSpecs = len(specs)
	summary.TotalADRs = len(adrs)
	livePassedSpecs := 0
	driftState := prepareGitRepoState(ctx, e.RepoRoot, e.SpecsDir)

	for _, sp := range specs {
		earsLint := ParseAndLintEARS(sp.Key, sp.BodyMD)
		impls := implSnap[sp.Key]
		if impls == nil {
			impls = []CodeEvidence{}
		}
		tests := testSnap[sp.Key]
		if tests == nil {
			tests = []CodeEvidence{}
		}

		links, _ := e.Store.ListLinksForItem(ctx, sp.ID)
		reqKeys := make([]string, 0)
		adrKeys := make([]string, 0)
		for _, l := range links {
			if l.SourceID != sp.ID {
				continue
			}
			switch l.LinkType {
			case "derives_from":
				if target, ok := itemByKey[l.TargetKey]; ok && target.ItemType == "req" {
					reqKeys = appendUnique(reqKeys, target.Key)
				}
			case "decided_by":
				if target, ok := itemByKey[l.TargetKey]; ok && target.ItemType == "adr" {
					adrKeys = appendUnique(adrKeys, target.Key)
				}
			}
		}

		var latestPR *db.ConsistencyCheck
		if checks, err := e.Store.ListConsistencyChecksForItem(ctx, sp.ID); err == nil && len(checks) > 0 {
			c := checks[0]
			latestPR = &c
		}

		anyTestFail := false
		allTestsPass := len(tests) > 0
		for _, t := range tests {
			summary.LiveTestsTotal++
			switch t.Status {
			case "pass":
				summary.LiveTestsPassed++
			case "fail":
				summary.LiveTestsFailed++
				anyTestFail = true
				allTestsPass = false
			default:
				allTestsPass = false
			}
		}

		if earsLint.Valid {
			summary.EARSValidSpecs++
		}
		if len(impls) > 0 {
			summary.ImplCovered++
		}
		if len(tests) > 0 {
			summary.TestCovered++
		}

		acCov := ComputeACCoverage(earsLint, impls, tests)

		var status string
		switch {
		case !earsLint.Valid || anyTestFail:
			status = "failed"
		case len(impls) == 0 || len(tests) == 0 || acCov.PartialCoverage:
			status = "warning"
		case allTestsPass:
			status = "verified"
		default:
			status = "static_ok"
		}

		var latestRevPtr *time.Time
		if revAt, ok, revErr := e.Store.LatestManualRevisionAt(ctx, sp.ID); revErr == nil && ok {
			latestRevPtr = &revAt
		}
		drift := detectSpecDriftWithState(ctx, e.RepoRoot, driftState, sp, impls, latestPR, latestRevPtr, DriftOptions{})
		if drift != nil && drift.Status == "warning" {
			summary.DriftWarningSpecs++
		}

		sa := SpecAssurance{
			Spec:            sp,
			REQKeys:         reqKeys,
			ADRKeys:         adrKeys,
			EARS:            earsLint,
			ACCoverage:      acCov,
			Implementations: impls,
			Tests:           tests,
			LatestPRCheck:   latestPR,
			Drift:           drift,
			AssuranceStatus: status,
		}
		specAssuranceMap[sp.Key] = sa

		if len(reqKeys) == 0 {
			unlinkedSpecs = append(unlinkedSpecs, sa)
		} else {
			for _, rk := range reqKeys {
				specsByReq[rk] = append(specsByReq[rk], sa)
				if _, ok := adrsByReq[rk]; !ok {
					adrsByReq[rk] = make(map[string]db.Item)
				}
				for _, ak := range adrKeys {
					if adrItem, ok := itemByKey[ak]; ok {
						adrsByReq[rk][ak] = adrItem
					}
				}
			}
		}
		if allTestsPass && !acCov.PartialCoverage {
			livePassedSpecs++
		}
	}

	reqNodes := make([]ReqAssurance, 0, len(reqs))
	reqsByStory := make(map[string][]ReqAssurance)
	directReqs := make([]ReqAssurance, 0)
	for _, rq := range reqs {
		childSpecs := specsByReq[rq.Key]
		if childSpecs == nil {
			childSpecs = []SpecAssurance{}
		}
		adrList := make([]db.Item, 0, len(adrsByReq[rq.Key]))
		for _, a := range adrsByReq[rq.Key] {
			adrList = append(adrList, a)
		}
		sort.Slice(adrList, func(i, j int) bool { return adrList[i].Key < adrList[j].Key })

		reqLinks, _ := e.Store.ListLinksForItem(ctx, rq.ID)
		storyKeys := make([]string, 0)
		for _, l := range reqLinks {
			if l.SourceID == rq.ID && l.LinkType == "derives_from" {
				if target, ok := itemByKey[l.TargetKey]; ok && target.ItemType == "story" {
					storyKeys = appendUnique(storyKeys, target.Key)
				}
			}
		}
		sort.Strings(storyKeys)

		passed := 0
		anyFail := false
		anyWarn := false
		allVerified := len(childSpecs) > 0
		for _, cs := range childSpecs {
			switch cs.AssuranceStatus {
			case "verified":
				passed++
			case "static_ok":
				passed++
				allVerified = false
			case "failed":
				anyFail = true
				allVerified = false
			default:
				anyWarn = true
				allVerified = false
			}
		}

		var health string
		switch {
		case anyFail:
			health = "failed"
		case len(childSpecs) == 0 || anyWarn:
			health = "warning"
		case allVerified:
			health = "verified"
		default:
			health = "static_ok"
		}

		rn := ReqAssurance{
			Req:          rq,
			StoryKeys:    storyKeys,
			Specs:        childSpecs,
			ADRs:         adrList,
			PassedSpecs:  passed,
			TotalSpecs:   len(childSpecs),
			HealthStatus: health,
		}
		reqNodes = append(reqNodes, rn)
		if len(storyKeys) == 0 {
			directReqs = append(directReqs, rn)
		} else {
			for _, sk := range storyKeys {
				reqsByStory[sk] = append(reqsByStory[sk], rn)
			}
		}
	}

	storyNodes := buildStoryAssurances(stories, reqsByStory)

	if summary.TotalSpecs > 0 {
		// Weighted score across EARS validity, impl coverage, test coverage, and live test pass rate.
		var pts float64
		if liveStatus == "passed" || liveStatus == "failed" {
			pts = float64(summary.EARSValidSpecs+summary.ImplCovered+summary.TestCovered+livePassedSpecs) / float64(summary.TotalSpecs*4)
		} else {
			pts = float64(summary.EARSValidSpecs+summary.ImplCovered+summary.TestCovered) / float64(summary.TotalSpecs*3)
		}
		summary.AssuranceScore = math.Round(pts*1000) / 10
	}

	rep := AssuranceReport{
		Product:            product,
		Summary:            summary,
		Stories:            storyNodes,
		DirectRequirements: directReqs,
		Requirements:       reqNodes,
		UnlinkedSpecs:      unlinkedSpecs,
		OrphanKeys:         orphanKeys,
		RepoRoot:           filepath.ToSlash(e.RepoRoot),
		SpecsDir:           filepath.ToSlash(e.SpecsDir),
		LiveRunStatus:      liveStatus,
		LiveRunDurationMS:  liveDur,
		LiveRunError:       liveErr,
		RunnerSummaries:    runnerSummaries,
		DriftGitAvailable:  driftState.available,
		DriftNote:          driftState.note,
	}
	if !lastStatic.IsZero() {
		rep.LastStaticScanAt = lastStatic.Format(time.RFC3339)
	}
	if !lastLive.IsZero() {
		rep.LastLiveRunAt = lastLive.Format(time.RFC3339)
	}
	rep.NextBestActions, rep.Healthy = ComputeNextBestActions(rep)
	return rep, nil
}

// @relation(SPEC-014)
// buildStoryAssurances aggregates child Requirements (REQ) under each User Story (STORY)
// for the hybrid 6-layer assurance model.
func buildStoryAssurances(stories []db.Item, reqsByStory map[string][]ReqAssurance) []StoryAssurance {
	storyNodes := make([]StoryAssurance, 0, len(stories))
	for _, st := range stories {
		childReqs := reqsByStory[st.Key]
		if childReqs == nil {
			childReqs = []ReqAssurance{}
		}
		passed := 0
		total := 0
		anyFail := false
		anyWarn := false
		allVerified := len(childReqs) > 0
		for _, cr := range childReqs {
			passed += cr.PassedSpecs
			total += cr.TotalSpecs
			switch cr.HealthStatus {
			case "verified":
			case "static_ok":
				allVerified = false
			case "failed":
				anyFail = true
				allVerified = false
			default:
				anyWarn = true
				allVerified = false
			}
		}
		var health string
		switch {
		case anyFail:
			health = "failed"
		case len(childReqs) == 0 || anyWarn:
			health = "warning"
		case allVerified:
			health = "verified"
		default:
			health = "static_ok"
		}
		storyNodes = append(storyNodes, StoryAssurance{
			Story:        st,
			Requirements: childReqs,
			PassedSpecs:  passed,
			TotalSpecs:   total,
			HealthStatus: health,
		})
	}
	return storyNodes
}

// EnrichComponentStats fills in local assurance status for components that have no PR-based checks yet,
// keeping the Analytics view consistent with Product & Assurance.
func (e *AssuranceEngine) EnrichComponentStats(ctx context.Context, stats []db.ComponentStat) []db.ComponentStat {
	rep, err := e.BuildReport(ctx)
	if err != nil {
		return stats
	}
	byComp := make(map[string][3]int) // [consistent, warning, inconsistent]
	addSpec := func(sa SpecAssurance) {
		comp := strings.TrimSpace(sa.Spec.Component)
		if comp == "" {
			comp = "(未分類)"
		}
		counts := byComp[comp]
		switch sa.AssuranceStatus {
		case "verified", "static_ok":
			counts[0]++
		case "failed":
			counts[2]++
		default:
			counts[1]++
		}
		byComp[comp] = counts
	}
	for _, rq := range rep.Requirements {
		for _, sp := range rq.Specs {
			addSpec(sp)
		}
	}
	for _, sp := range rep.UnlinkedSpecs {
		addSpec(sp)
	}

	out := make([]db.ComponentStat, len(stats))
	for i, s := range stats {
		out[i] = s
		if s.Consistent == 0 && s.Warning == 0 && s.Inconsistent == 0 {
			if c, ok := byComp[s.Component]; ok {
				out[i].Consistent = c[0]
				out[i].Warning = c[1]
				out[i].Inconsistent = c[2]
			}
		}
	}
	return out
}

// EnrichTraceMatrix populates local structural (@relation) and live test (go test -json) evidence
// for SPECs that do not yet have a GitHub PR consistency check.
func (e *AssuranceEngine) EnrichTraceMatrix(ctx context.Context, rows []db.TraceMatrixRow) []db.TraceMatrixRow {
	rep, err := e.BuildReport(ctx)
	if err != nil {
		return rows
	}
	specMap := make(map[string]SpecAssurance)
	for _, rq := range rep.Requirements {
		for _, sp := range rq.Specs {
			specMap[sp.Spec.Key] = sp
		}
	}
	for _, sp := range rep.UnlinkedSpecs {
		specMap[sp.Spec.Key] = sp
	}

	out := make([]db.TraceMatrixRow, len(rows))
	for i, r := range rows {
		out[i] = r
		sa, ok := specMap[r.SpecKey]
		if ok {
			out[i].Drift = sa.Drift
		}
		if r.LatestCheck != nil || !ok {
			continue
		}

		implFiles := make([]string, 0, len(sa.Implementations))
		for _, im := range sa.Implementations {
			implFiles = appendUnique(implFiles, im.File)
		}
		testFiles := make([]string, 0, len(sa.Tests))
		anyFail := false
		allPass := len(sa.Tests) > 0
		for _, ts := range sa.Tests {
			testFiles = appendUnique(testFiles, ts.File)
			if ts.Status == "fail" {
				anyFail = true
				allPass = false
			} else if ts.Status != "pass" {
				allPass = false
			}
		}

		structStatus := "warning"
		if len(implFiles) > 0 && len(testFiles) > 0 && sa.EARS.Valid {
			structStatus = "ok"
		}
		behStatus := "unknown"
		behSummary := "ローカルライブテスト未実行"
		if anyFail {
			behStatus = "failure"
			behSummary = "ローカル go test -json で FAIL 検出"
		} else if allPass {
			behStatus = "success"
			behSummary = fmt.Sprintf("ローカル go test -json PASS (%d件)", len(sa.Tests))
		}

		verdict := "warning"
		switch sa.AssuranceStatus {
		case "verified", "static_ok":
			verdict = "consistent"
		case "failed":
			verdict = "inconsistent"
		}

		det, _ := json.Marshal(VerificationDetails{
			Structural: StructuralResult{
				Status:    structStatus,
				Summary:   fmt.Sprintf("EARS %s / 実装 %d件 / テスト %d件", sa.EARS.Summary, len(sa.Implementations), len(sa.Tests)),
				ImplFiles: implFiles,
				TestFiles: testFiles,
			},
			Behavioral: BehavioralResult{
				Status:  behStatus,
				Summary: behSummary,
			},
		})
		out[i].CIStatus = behStatus
		out[i].LatestCheck = &db.ConsistencyCheck{
			CheckedSHA:  "local",
			Verdict:     verdict,
			Summary:     fmt.Sprintf("ローカル検証: EARS %s, 実装 %d件, テスト %d件", sa.EARS.Summary, len(sa.Implementations), len(sa.Tests)),
			DetailsJSON: string(det),
		}
	}
	return out
}

// ComputeACCoverage aggregates implementation and test evidence per EARS Acceptance Criterion (AC-n).
// When a SPEC uses explicit #AC-n test tags, any AC without a matching test tag is marked uncovered
// (PartialCoverage = true) to prevent "false green" verification status.
func ComputeACCoverage(ears EARSSpecLint, impls, tests []CodeEvidence) ACCoverageSummary {
	summary := ACCoverageSummary{
		TotalAC:        len(ears.Clauses),
		UncoveredACIDs: make([]string, 0),
		Clauses:        make([]ACCoverage, 0, len(ears.Clauses)),
	}
	if len(ears.Clauses) == 0 {
		return summary
	}

	hasACImplTags := false
	hasACTestTags := false
	implsByAC := make(map[string][]CodeEvidence)
	testsByAC := make(map[string][]CodeEvidence)
	var specLevelImpls []CodeEvidence
	var specLevelTests []CodeEvidence

	for _, ev := range impls {
		if ev.ACID != "" {
			hasACImplTags = true
			id := strings.ToUpper(ev.ACID)
			implsByAC[id] = append(implsByAC[id], ev)
		} else {
			specLevelImpls = append(specLevelImpls, ev)
		}
	}
	for _, ev := range tests {
		if ev.ACID != "" {
			hasACTestTags = true
			id := strings.ToUpper(ev.ACID)
			testsByAC[id] = append(testsByAC[id], ev)
		} else {
			specLevelTests = append(specLevelTests, ev)
		}
	}
	summary.HasACLevelTags = hasACImplTags || hasACTestTags

	for _, cl := range ears.Clauses {
		acID := strings.ToUpper(strings.TrimSpace(cl.ID))
		matchedImpls := implsByAC[acID]
		matchedTests := testsByAC[acID]
		hasDirect := len(matchedImpls) > 0 || len(matchedTests) > 0

		// Fall back to spec-level evidence only when the SPEC does not use AC-level tags for that axis.
		effImpls := matchedImpls
		if !hasACImplTags {
			effImpls = specLevelImpls
		}
		effTests := matchedTests
		if !hasACTestTags {
			effTests = specLevelTests
		}

		passed := 0
		failed := 0
		for _, t := range effTests {
			switch t.Status {
			case "pass":
				passed++
			case "fail":
				failed++
			}
		}

		var status string
		switch {
		case failed > 0:
			status = "failed"
		case len(effTests) > 0 && passed == len(effTests):
			status = "verified"
		case len(effTests) > 0:
			status = "static_ok"
		default:
			status = "uncovered"
		}

		if len(effImpls) > 0 {
			summary.CoveredImplAC++
		}
		if len(effTests) > 0 {
			summary.CoveredTestAC++
		}
		if status == "verified" {
			summary.VerifiedTestAC++
		}
		if status == "uncovered" {
			summary.UncoveredACIDs = append(summary.UncoveredACIDs, acID)
		}

		summary.Clauses = append(summary.Clauses, ACCoverage{
			ACID:         acID,
			ImplCount:    len(effImpls),
			TestCount:    len(effTests),
			PassedTests:  passed,
			FailedTests:  failed,
			HasDirectTag: hasDirect,
			Status:       status,
		})
	}

	if hasACTestTags && len(summary.UncoveredACIDs) > 0 {
		summary.PartialCoverage = true
	}
	return summary
}
