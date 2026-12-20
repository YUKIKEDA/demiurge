package verify

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// TestRunnerSpec configures a live verification test runner suite.
type TestRunnerSpec struct {
	Name       string   `yaml:"name" json:"name"`
	Kind       string   `yaml:"kind" json:"kind"` // "go_test" | "vitest" | "playwright" | "junit" | "custom"
	Dir        string   `yaml:"dir,omitempty" json:"dir,omitempty"`
	Command    []string `yaml:"command,omitempty" json:"command,omitempty"`
	ReportFile string   `yaml:"report_file,omitempty" json:"report_file,omitempty"`
	TimeoutSec int      `yaml:"timeout_sec,omitempty" json:"timeout_sec,omitempty"`
	UseCache   bool     `yaml:"-" json:"-"`
}

// RunnerRunSummary reports aggregated execution metrics for a single test runner suite.
type RunnerRunSummary struct {
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Dir        string  `json:"dir,omitempty"`
	Status     string  `json:"status"` // passed | failed | unavailable
	Total      int     `json:"total"`
	Passed     int     `json:"passed"`
	Failed     int     `json:"failed"`
	Skipped    int     `json:"skipped"`
	DurationMS float64 `json:"duration_ms"`
	Error      string  `json:"error,omitempty"`
}

// TestRunnerAdapter executes or ingests results for a specific test framework.
type TestRunnerAdapter interface {
	Name() string
	Kind() string
	Run(ctx context.Context, repoRoot string) (map[string]LiveTestResult, RunnerRunSummary, error)
}

func normalizeResultFile(repoRoot, runnerDir, rawPath string) string {
	cleaned := strings.TrimSpace(rawPath)
	if cleaned == "" {
		return ""
	}
	cleaned = strings.ReplaceAll(cleaned, "\\", "/")
	absRepo, errRepo := filepath.Abs(repoRoot)
	if errRepo == nil {
		absRepoSlash := filepath.ToSlash(absRepo)
		if strings.HasPrefix(cleaned, absRepoSlash+"/") {
			return strings.TrimPrefix(cleaned, absRepoSlash+"/")
		}
		if filepath.IsAbs(rawPath) {
			if rel, relErr := filepath.Rel(absRepo, rawPath); relErr == nil && !strings.HasPrefix(rel, "..") {
				return filepath.ToSlash(rel)
			}
		}
	}
	if runnerDir != "" && runnerDir != "." {
		rd := strings.Trim(filepath.ToSlash(runnerDir), "/")
		if !strings.HasPrefix(cleaned, rd+"/") {
			return rd + "/" + strings.TrimPrefix(cleaned, "./")
		}
	}
	return strings.TrimPrefix(cleaned, "./")
}

// ParseVitestJSON parses Vitest `--reporter=json` output into LiveTestResult records.
func ParseVitestJSON(data []byte, repoRoot, runnerDir string) map[string]LiveTestResult {
	results := make(map[string]LiveTestResult)
	raw := bytes.TrimSpace(data)
	if idx := bytes.IndexByte(raw, '{'); idx > 0 {
		raw = raw[idx:]
	}
	if len(raw) == 0 {
		return results
	}

	var payload struct {
		TestResults []struct {
			Name             string `json:"name"`
			AssertionResults []struct {
				FullName        string   `json:"fullName"`
				Title           string   `json:"title"`
				Status          string   `json:"status"`
				Duration        float64  `json:"duration"`
				FailureMessages []string `json:"failureMessages"`
			} `json:"assertionResults"`
		} `json:"testResults"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return results
	}

	for _, suite := range payload.TestResults {
		relFile := normalizeResultFile(repoRoot, runnerDir, suite.Name)
		for _, a := range suite.AssertionResults {
			status := mapExternalTestStatus(a.Status)
			testName := strings.TrimSpace(a.Title)
			if testName == "" {
				testName = strings.TrimSpace(a.FullName)
			}
			if testName == "" {
				continue
			}
			fullName := strings.TrimSpace(a.FullName)
			if fullName == "" {
				fullName = testName
			}
			out := strings.TrimSpace(strings.Join(a.FailureMessages, "\n"))
			out = truncateOutput(out, 1500)
			key := "vitest::" + relFile + "::" + fullName
			results[key] = LiveTestResult{
				Runner:     "vitest",
				Package:    relFile,
				File:       relFile,
				Test:       testName,
				FullName:   fullName,
				Status:     status,
				DurationMS: math.Round(a.Duration*10) / 10,
				Output:     out,
			}
		}
	}
	return results
}

type pwSuite struct {
	Title  string    `json:"title"`
	File   string    `json:"file"`
	Suites []pwSuite `json:"suites"`
	Specs  []struct {
		Title string `json:"title"`
		File  string `json:"file"`
		Tests []struct {
			Results []struct {
				Status   string  `json:"status"`
				Duration float64 `json:"duration"`
				Error    *struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"results"`
		} `json:"tests"`
	} `json:"specs"`
}

// ParsePlaywrightJSON parses Playwright `--reporter=json` output into LiveTestResult records.
func ParsePlaywrightJSON(data []byte, repoRoot, runnerDir string) map[string]LiveTestResult {
	results := make(map[string]LiveTestResult)
	raw := bytes.TrimSpace(data)
	if idx := bytes.IndexByte(raw, '{'); idx > 0 {
		raw = raw[idx:]
	}
	if len(raw) == 0 {
		return results
	}

	var payload struct {
		Suites []pwSuite `json:"suites"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return results
	}

	var walk func(s pwSuite, prefix string)
	walk = func(s pwSuite, prefix string) {
		nextPrefix := prefix
		if strings.TrimSpace(s.Title) != "" {
			if nextPrefix == "" {
				nextPrefix = s.Title
			} else {
				nextPrefix = nextPrefix + " > " + s.Title
			}
		}
		for _, sp := range s.Specs {
			file := sp.File
			if file == "" {
				file = s.File
			}
			relFile := normalizeResultFile(repoRoot, runnerDir, file)
			for _, tc := range sp.Tests {
				if len(tc.Results) == 0 {
					continue
				}
				last := tc.Results[len(tc.Results)-1]
				status := mapExternalTestStatus(last.Status)
				out := ""
				if last.Error != nil {
					out = strings.TrimSpace(last.Error.Message)
					out = truncateOutput(out, 1500)
				}
				fullName := sp.Title
				if nextPrefix != "" {
					fullName = nextPrefix + " > " + sp.Title
				}
				key := "playwright::" + relFile + "::" + fullName
				results[key] = LiveTestResult{
					Runner:     "playwright",
					Package:    relFile,
					File:       relFile,
					Test:       sp.Title,
					FullName:   fullName,
					Status:     status,
					DurationMS: math.Round(last.Duration*10) / 10,
					Output:     out,
				}
			}
		}
		for _, child := range s.Suites {
			walk(child, nextPrefix)
		}
	}

	for _, s := range payload.Suites {
		walk(s, "")
	}
	return results
}

type junitTestSuites struct {
	XMLName xml.Name         `xml:"testsuites"`
	Suites  []junitTestSuite `xml:"testsuite"`
}

type junitTestSuite struct {
	XMLName   xml.Name         `xml:"testsuite"`
	Name      string           `xml:"name,attr"`
	File      string           `xml:"file,attr"`
	TestCases []junitTestCase  `xml:"testcase"`
	Suites    []junitTestSuite `xml:"testsuite"`
}

type junitTestCase struct {
	Name      string        `xml:"name,attr"`
	ClassName string        `xml:"classname,attr"`
	File      string        `xml:"file,attr"`
	Time      float64       `xml:"time,attr"`
	Failure   *junitMessage `xml:"failure"`
	Error     *junitMessage `xml:"error"`
	Skipped   *junitMessage `xml:"skipped"`
}

type junitMessage struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

// ParseJUnitXML parses standard JUnit XML reports (pytest, cargo-nextest, Jest, Maven, etc.).
func ParseJUnitXML(data []byte, repoRoot, runnerDir string) map[string]LiveTestResult {
	results := make(map[string]LiveTestResult)
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 {
		return results
	}

	var suites []junitTestSuite
	var wrapper junitTestSuites
	if err := xml.Unmarshal(raw, &wrapper); err == nil && len(wrapper.Suites) > 0 {
		suites = wrapper.Suites
	} else {
		var single junitTestSuite
		if err2 := xml.Unmarshal(raw, &single); err2 == nil && (len(single.TestCases) > 0 || len(single.Suites) > 0) {
			suites = []junitTestSuite{single}
		} else {
			return results
		}
	}

	var collect func(ts junitTestSuite)
	collect = func(ts junitTestSuite) {
		for _, tc := range ts.TestCases {
			status := "pass"
			var outParts []string
			switch {
			case tc.Failure != nil:
				status = "fail"
				if tc.Failure.Message != "" {
					outParts = append(outParts, tc.Failure.Message)
				}
				if body := strings.TrimSpace(tc.Failure.Body); body != "" {
					outParts = append(outParts, body)
				}
			case tc.Error != nil:
				status = "fail"
				if tc.Error.Message != "" {
					outParts = append(outParts, tc.Error.Message)
				}
				if body := strings.TrimSpace(tc.Error.Body); body != "" {
					outParts = append(outParts, body)
				}
			case tc.Skipped != nil:
				status = "skip"
				if tc.Skipped.Message != "" {
					outParts = append(outParts, tc.Skipped.Message)
				}
			}

			file := tc.File
			if file == "" {
				file = ts.File
			}
			relFile := normalizeResultFile(repoRoot, runnerDir, file)
			pkg := tc.ClassName
			if pkg == "" {
				pkg = relFile
			}
			if pkg == "" {
				pkg = ts.Name
			}
			out := strings.TrimSpace(strings.Join(outParts, "\n"))
			out = truncateOutput(out, 1500)
			key := "junit::" + pkg + "::" + tc.Name
			results[key] = LiveTestResult{
				Runner:     "junit",
				Package:    pkg,
				File:       relFile,
				Test:       tc.Name,
				FullName:   strings.TrimSpace(pkg + "::" + tc.Name),
				Status:     status,
				DurationMS: math.Round(tc.Time*10000) / 10,
				Output:     out,
			}
		}
		for _, sub := range ts.Suites {
			collect(sub)
		}
	}

	for _, ts := range suites {
		collect(ts)
	}
	return results
}

func truncateOutput(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

func mapExternalTestStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "passed", "pass", "expected":
		return "pass"
	case "failed", "fail", "unexpected", "timedout", "interrupted", "error":
		return "fail"
	default:
		return "skip"
	}
}

func summarizeLiveResults(name, kind, dir string, parsed map[string]LiveTestResult, durMS float64, runErr error) (RunnerRunSummary, bool) {
	sum := RunnerRunSummary{
		Name:       name,
		Kind:       kind,
		Dir:        dir,
		DurationMS: durMS,
	}
	for _, r := range parsed {
		sum.Total++
		switch r.Status {
		case "pass":
			sum.Passed++
		case "fail":
			sum.Failed++
		default:
			sum.Skipped++
		}
	}
	if runErr != nil && sum.Total == 0 {
		sum.Status = "unavailable"
		sum.Error = runErr.Error()
		return sum, false
	}
	allPassed := runErr == nil && sum.Failed == 0
	if allPassed {
		sum.Status = "passed"
	} else {
		sum.Status = "failed"
		if runErr != nil {
			sum.Error = runErr.Error()
		}
	}
	return sum, allPassed
}

type specAdapter struct {
	spec TestRunnerSpec
}

func (a *specAdapter) Name() string {
	if strings.TrimSpace(a.spec.Name) != "" {
		return a.spec.Name
	}
	return a.Kind()
}

func (a *specAdapter) Kind() string {
	k := strings.ToLower(strings.TrimSpace(a.spec.Kind))
	if k == "" {
		return "go_test"
	}
	return k
}

func (a *specAdapter) workDir(repoRoot string) string {
	if strings.TrimSpace(a.spec.Dir) == "" || a.spec.Dir == "." {
		return repoRoot
	}
	if filepath.IsAbs(a.spec.Dir) {
		return a.spec.Dir
	}
	return filepath.Join(repoRoot, a.spec.Dir)
}

func (a *specAdapter) timeout() time.Duration {
	if a.spec.TimeoutSec > 0 {
		return time.Duration(a.spec.TimeoutSec) * time.Second
	}
	return 90 * time.Second
}

func (a *specAdapter) Run(ctx context.Context, repoRoot string) (map[string]LiveTestResult, RunnerRunSummary, error) {
	return a.runWithProgress(ctx, repoRoot, nil)
}

func (a *specAdapter) runWithProgress(ctx context.Context, repoRoot string, onEvent func(LiveProgressEvent)) (map[string]LiveTestResult, RunnerRunSummary, error) {
	kind := a.Kind()
	dir := a.workDir(repoRoot)
	relDir := a.spec.Dir
	if relDir == "" {
		relDir = "."
	}

	if kind == "go_test" && len(a.spec.Command) == 0 && a.spec.ReportFile == "" {
		parsed, durMS, _, err := runLiveGoTestsInternal(ctx, dir, a.spec.UseCache, onEvent)
		for k, v := range parsed {
			v.Runner = a.Name()
			parsed[k] = v
		}
		sum, _ := summarizeLiveResults(a.Name(), kind, relDir, parsed, durMS, err)
		return parsed, sum, err
	}

	if onEvent != nil {
		onEvent(LiveProgressEvent{
			Type:    "runner_start",
			Message: fmt.Sprintf("テストランナー %s (%s) を実行中...", a.Name(), kind),
		})
	}

	start := time.Now()
	var stdout, stderr bytes.Buffer
	var runErr error

	cmdArgs := a.spec.Command
	if len(cmdArgs) == 0 && a.spec.ReportFile == "" {
		switch kind {
		case "vitest":
			cmdArgs = []string{"npx", "vitest", "run", "--reporter=json"}
		case "playwright":
			cmdArgs = []string{"npx", "playwright", "test", "--reporter=json"}
		case "go_test":
			cmdArgs = []string{"go", "test", "-json", "-count=1", "./..."}
		default:
			err := fmt.Errorf("runner %q (%s) requires command or report_file", a.Name(), kind)
			sum, _ := summarizeLiveResults(a.Name(), kind, relDir, nil, 0, err)
			return nil, sum, err
		}
	}

	if len(cmdArgs) > 0 {
		runCtx, cancel := context.WithTimeout(ctx, a.timeout())
		defer cancel()
		cmd := exec.CommandContext(runCtx, cmdArgs[0], cmdArgs[1:]...)
		cmd.Dir = dir
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		runErr = cmd.Run()
	}
	durMS := math.Round(float64(time.Since(start).Microseconds())/100) / 10

	var payload []byte
	if strings.TrimSpace(a.spec.ReportFile) != "" {
		reportPath := a.spec.ReportFile
		if !filepath.IsAbs(reportPath) {
			reportPath = filepath.Join(dir, reportPath)
		}
		raw, readErr := os.ReadFile(reportPath)
		if readErr != nil {
			err := readErr
			if runErr != nil {
				err = fmt.Errorf("%w (report read: %w)", runErr, readErr)
			}
			sum, _ := summarizeLiveResults(a.Name(), kind, relDir, nil, durMS, err)
			return nil, sum, err
		}
		payload = raw
	} else {
		payload = stdout.Bytes()
	}

	parsed := parseRunnerOutput(kind, payload, repoRoot, relDir)
	for k, v := range parsed {
		v.Runner = a.Name()
		parsed[k] = v
	}

	if runErr != nil && len(parsed) == 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = runErr.Error()
		}
		err := errors.New(msg)
		sum, _ := summarizeLiveResults(a.Name(), kind, relDir, parsed, durMS, err)
		return parsed, sum, err
	}

	sum, _ := summarizeLiveResults(a.Name(), kind, relDir, parsed, durMS, runErr)
	return parsed, sum, nil
}

func parseRunnerOutput(kind string, data []byte, repoRoot, runnerDir string) map[string]LiveTestResult {
	switch kind {
	case "go_test":
		return ParseGoTestJSON(data)
	case "vitest":
		return ParseVitestJSON(data, repoRoot, runnerDir)
	case "playwright":
		return ParsePlaywrightJSON(data, repoRoot, runnerDir)
	case "junit":
		return ParseJUnitXML(data, repoRoot, runnerDir)
	default:
		trimmed := bytes.TrimSpace(data)
		if len(trimmed) == 0 {
			return map[string]LiveTestResult{}
		}
		if trimmed[0] == '<' {
			return ParseJUnitXML(trimmed, repoRoot, runnerDir)
		}
		if res := ParseVitestJSON(trimmed, repoRoot, runnerDir); len(res) > 0 {
			return res
		}
		if res := ParsePlaywrightJSON(trimmed, repoRoot, runnerDir); len(res) > 0 {
			return res
		}
		return ParseGoTestJSON(trimmed)
	}
}

func hasInstalledVitest(dir string) bool {
	pkgBytes, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil || !bytes.Contains(pkgBytes, []byte(`"vitest"`)) {
		return false
	}
	binName := "vitest"
	if runtime.GOOS == "windows" {
		binName = "vitest.cmd"
	}
	if _, statErr := os.Stat(filepath.Join(dir, "node_modules", ".bin", binName)); statErr == nil {
		return true
	}
	return false
}

// DiscoverTestRunners returns explicitly configured test runners, or auto-detects runners in repoRoot.
// Pure Go repositories continue to run `go test -json -count=1 ./...` with zero configuration.
func DiscoverTestRunners(repoRoot string, configured []TestRunnerSpec) []TestRunnerSpec {
	if len(configured) > 0 {
		out := make([]TestRunnerSpec, len(configured))
		copy(out, configured)
		return out
	}

	discovered := make([]TestRunnerSpec, 0, 2)
	if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err == nil {
		discovered = append(discovered, TestRunnerSpec{
			Name: "go",
			Kind: "go_test",
			Dir:  ".",
		})
	}
	for _, candidate := range []string{".", "frontend"} {
		absDir := repoRoot
		if candidate != "." {
			absDir = filepath.Join(repoRoot, candidate)
		}
		if hasInstalledVitest(absDir) {
			name := "vitest"
			if candidate != "." {
				name = "vitest-" + candidate
			}
			discovered = append(discovered, TestRunnerSpec{
				Name: name,
				Kind: "vitest",
				Dir:  candidate,
			})
		}
	}
	if len(discovered) == 0 {
		for _, candidate := range []string{"junit.xml", "test-results/junit.xml"} {
			if _, err := os.Stat(filepath.Join(repoRoot, candidate)); err == nil {
				discovered = append(discovered, TestRunnerSpec{
					Name:       "junit",
					Kind:       "junit",
					Dir:        ".",
					ReportFile: candidate,
				})
				break
			}
		}
	}
	return discovered
}

// @relation(SPEC-010)
// RunAllTestRunners executes all configured/discovered test runner adapters and merges their results.
func RunAllTestRunners(ctx context.Context, repoRoot string, specs []TestRunnerSpec) (map[string]LiveTestResult, []RunnerRunSummary, float64, bool, error) {
	return RunAllTestRunnersWithProgress(ctx, repoRoot, specs, nil)
}

// @relation(SPEC-010)
// RunAllTestRunnersWithProgress executes all configured/discovered test runner adapters while streaming progress via onEvent.
func RunAllTestRunnersWithProgress(ctx context.Context, repoRoot string, specs []TestRunnerSpec, onEvent func(LiveProgressEvent)) (map[string]LiveTestResult, []RunnerRunSummary, float64, bool, error) {
	if len(specs) == 0 {
		return nil, nil, 0, false, fmt.Errorf("no test runners configured or detected in %s", repoRoot)
	}

	merged := make(map[string]LiveTestResult)
	summaries := make([]RunnerRunSummary, 0, len(specs))
	var totalDur float64
	allPassed := true
	var errMsgs []string

	for _, sp := range specs {
		adapter := &specAdapter{spec: sp}
		res, sum, err := adapter.runWithProgress(ctx, repoRoot, onEvent)
		summaries = append(summaries, sum)
		totalDur += sum.DurationMS
		for k, v := range res {
			merged[k] = v
		}
		if sum.Status != "passed" {
			allPassed = false
		}
		if err != nil {
			errMsgs = append(errMsgs, fmt.Sprintf("%s: %s", adapter.Name(), err.Error()))
		}
	}

	totalDur = math.Round(totalDur*10) / 10
	var combinedErr error
	if len(errMsgs) > 0 {
		combinedErr = errors.New(strings.Join(errMsgs, "; "))
	}
	return merged, summaries, totalDur, allPassed, combinedErr
}
