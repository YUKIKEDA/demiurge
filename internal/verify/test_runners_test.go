package verify

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"demiurge/internal/db"
)

func TestParseVitestPlaywrightAndJUnit(t *testing.T) {
	repoRoot := t.TempDir()

	// 1. Vitest JSON
	vitestJSON := []byte(`{
		"success": true,
		"testResults": [
			{
				"name": "` + filepath.ToSlash(filepath.Join(repoRoot, "frontend", "src", "lib", "ears.test.ts")) + `",
				"assertionResults": [
					{"fullName": "EARS parser parses valid clauses", "title": "parses valid clauses", "status": "passed", "duration": 4.2},
					{"fullName": "EARS parser detects missing subject", "title": "detects missing subject", "status": "failed", "duration": 1.5, "failureMessages": ["expected false to be true"]}
				]
			}
		]
	}`)
	vRes := ParseVitestJSON(vitestJSON, repoRoot, "frontend")
	if len(vRes) != 2 {
		t.Fatalf("expected 2 vitest results, got %d (%+v)", len(vRes), vRes)
	}
	var foundPass, foundFail bool
	for _, r := range vRes {
		if r.File != "frontend/src/lib/ears.test.ts" {
			t.Fatalf("unexpected vitest rel file: %q", r.File)
		}
		if r.Test == "parses valid clauses" && r.Status == "pass" {
			foundPass = true
		}
		if r.Test == "detects missing subject" && r.Status == "fail" && r.Output != "" {
			foundFail = true
		}
	}
	if !foundPass || !foundFail {
		t.Fatalf("missing expected vitest pass/fail entries: %+v", vRes)
	}

	// 2. Playwright JSON
	pwJSON := []byte(`{
		"suites": [
			{
				"title": "e2e/demiurge.spec.ts",
				"file": "e2e/demiurge.spec.ts",
				"suites": [
					{
						"title": "Demiurge E2E",
						"specs": [
							{
								"title": "enforces 100dvh app shell",
								"file": "e2e/demiurge.spec.ts",
								"tests": [
									{"results": [{"status": "passed", "duration": 1250}]}
								]
							}
						]
					}
				]
			}
		]
	}`)
	pwRes := ParsePlaywrightJSON(pwJSON, repoRoot, "frontend")
	if len(pwRes) != 1 {
		t.Fatalf("expected 1 playwright result, got %d", len(pwRes))
	}
	for _, r := range pwRes {
		if r.File != "frontend/e2e/demiurge.spec.ts" || r.Status != "pass" || r.DurationMS != 1250 {
			t.Fatalf("unexpected playwright result: %+v", r)
		}
	}

	// 3. JUnit XML (pytest / cargo-nextest style)
	junitXML := []byte(`<?xml version="1.0" encoding="utf-8"?>
<testsuites>
  <testsuite name="pytest" tests="3" failures="1" skipped="1">
    <testcase classname="tests.test_auth" file="tests/test_auth.py" name="test_login_success" time="0.025"/>
    <testcase classname="tests.test_auth" file="tests/test_auth.py" name="test_login_denied" time="0.010">
      <failure message="AssertionError">expected 403</failure>
    </testcase>
    <testcase classname="tests.test_auth" file="tests/test_auth.py" name="test_sso_optional" time="0.001">
      <skipped message="no sso"/>
    </testcase>
  </testsuite>
</testsuites>`)
	jRes := ParseJUnitXML(junitXML, repoRoot, ".")
	if len(jRes) != 3 {
		t.Fatalf("expected 3 junit results, got %d", len(jRes))
	}
	if jRes["junit::tests.test_auth::test_login_success"].Status != "pass" {
		t.Fatalf("expected pass for test_login_success: %+v", jRes)
	}
	if jRes["junit::tests.test_auth::test_login_denied"].Status != "fail" {
		t.Fatalf("expected fail for test_login_denied: %+v", jRes)
	}
	if jRes["junit::tests.test_auth::test_sso_optional"].Status != "skip" {
		t.Fatalf("expected skip for test_sso_optional: %+v", jRes)
	}
}

func TestDiscoverTestRunnersZeroConfigAndAutoDetect(t *testing.T) {
	// Pure Go repo -> only go_test
	goOnly := t.TempDir()
	if err := os.WriteFile(filepath.Join(goOnly, "go.mod"), []byte("module example.com/demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rGo := DiscoverTestRunners(goOnly, nil)
	if len(rGo) != 1 || rGo[0].Kind != "go_test" {
		t.Fatalf("expected single go_test runner for Go-only repo, got %+v", rGo)
	}

	// Go + frontend Vitest installed -> both detected
	feDir := filepath.Join(goOnly, "frontend")
	binDir := filepath.Join(feDir, "node_modules", ".bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(feDir, "package.json"), []byte(`{"devDependencies":{"vitest":"^2.0.0"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	binName := "vitest"
	if runtime.GOOS == "windows" {
		binName = "vitest.cmd"
	}
	if err := os.WriteFile(filepath.Join(binDir, binName), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	rBoth := DiscoverTestRunners(goOnly, nil)
	if len(rBoth) != 2 || rBoth[0].Kind != "go_test" || rBoth[1].Kind != "vitest" {
		t.Fatalf("expected go_test + vitest runners, got %+v", rBoth)
	}

	// Non-Go repo with junit.xml -> junit auto-detected
	pyRepo := t.TempDir()
	if err := os.WriteFile(filepath.Join(pyRepo, "junit.xml"), []byte(`<testsuite name="py"/>`), 0o644); err != nil {
		t.Fatal(err)
	}
	rJUnit := DiscoverTestRunners(pyRepo, nil)
	if len(rJUnit) != 1 || rJUnit[0].Kind != "junit" {
		t.Fatalf("expected junit fallback runner, got %+v", rJUnit)
	}
}

// @relation(SPEC-010)
func TestAssuranceEngine_MultiLanguageRunnerAggregation(t *testing.T) {
	ctx := context.Background()
	repoRoot := t.TempDir()
	specsDir := filepath.Join(repoRoot, "specs")

	// Write minimal multi-language repo: TS impl + Vitest test + Python impl + pytest JUnit test
	if err := os.MkdirAll(filepath.Join(repoRoot, "frontend", "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repoRoot, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repoRoot, "reports"), 0o755); err != nil {
		t.Fatal(err)
	}

	tsImpl := "// @relation(SPEC-001)\nexport function formatScore() { return 100; }\n"
	tsTest := "// @relation(SPEC-001)\nit('formats score cleanly', () => {});\n"
	pyImpl := "# @relation(SPEC-002)\ndef verify_token():\n    return True\n"
	pyTest := "# @relation(SPEC-002)\ndef test_verify_token():\n    assert True\n"

	if err := os.WriteFile(filepath.Join(repoRoot, "frontend", "src", "score.ts"), []byte(tsImpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "frontend", "src", "score.test.ts"), []byte(tsTest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "auth.py"), []byte(pyImpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "tests", "test_auth.py"), []byte(pyTest), 0o644); err != nil {
		t.Fatal(err)
	}

	vitestReport := `{
		"testResults": [{
			"name": "` + filepath.ToSlash(filepath.Join(repoRoot, "frontend", "src", "score.test.ts")) + `",
			"assertionResults": [
				{"fullName": "score formats score cleanly", "title": "formats score cleanly", "status": "passed", "duration": 3.5}
			]
		}]
	}`
	junitReport := `<testsuite name="pytest"><testcase classname="tests.test_auth" file="tests/test_auth.py" name="test_verify_token" time="0.015"/></testsuite>`

	if err := os.WriteFile(filepath.Join(repoRoot, "reports", "vitest.json"), []byte(vitestReport), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "reports", "junit.xml"), []byte(junitReport), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := db.Open(filepath.Join(repoRoot, "multi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	earsBody := "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** テストを実行したとき\n- **対象:** エンジン\n- **事後条件:** 結果を記録する"
	if _, createErr := st.CreateItem(ctx, db.Item{Key: "SPEC-001", ItemType: "spec", Title: "TS仕様", BodyMD: earsBody, Status: "approved", Component: "ui", CreatedBy: "tester"}); createErr != nil {
		t.Fatal(createErr)
	}
	if _, createErr := st.CreateItem(ctx, db.Item{Key: "SPEC-002", ItemType: "spec", Title: "Python仕様", BodyMD: earsBody, Status: "approved", Component: "auth", CreatedBy: "tester"}); createErr != nil {
		t.Fatal(createErr)
	}

	eng := NewAssuranceEngine(st, specsDir, repoRoot)
	eng.SetTestRunners([]TestRunnerSpec{
		{Name: "frontend-vitest", Kind: "vitest", Dir: "frontend", ReportFile: filepath.Join(repoRoot, "reports", "vitest.json")},
		{Name: "backend-pytest", Kind: "junit", Dir: ".", ReportFile: filepath.Join("reports", "junit.xml")},
	})

	if runErr := eng.RunLiveVerification(ctx); runErr != nil {
		t.Fatalf("RunLiveVerification: %v", runErr)
	}

	rep, err := eng.BuildReport(ctx)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	if rep.LiveRunStatus != "passed" {
		t.Fatalf("expected LiveRunStatus=passed, got %q (err=%q)", rep.LiveRunStatus, rep.LiveRunError)
	}
	if len(rep.RunnerSummaries) != 2 {
		t.Fatalf("expected 2 runner summaries, got %+v", rep.RunnerSummaries)
	}
	if rep.Summary.LiveTestsTotal != 2 || rep.Summary.LiveTestsPassed != 2 || rep.Summary.LiveTestsFailed != 0 {
		t.Fatalf("expected 2/2 live tests passed across both runners, got summary=%+v", rep.Summary)
	}
}

func TestIsTestFileAndTruncateOutput(t *testing.T) {
	if isTestFile("internal/verify/test_runners.go") {
		t.Fatalf("expected internal/verify/test_runners.go not to be classified as a test file")
	}
	if !isTestFile("internal/verify/test_runners_test.go") {
		t.Fatalf("expected internal/verify/test_runners_test.go to be classified as a test file")
	}
	if !isTestFile("pkg/test_auth.py") {
		t.Fatalf("expected pkg/test_auth.py to be classified as a test file")
	}
	if isTestFile("src/test_helper.ts") {
		t.Fatalf("expected src/test_helper.ts not to be classified as a test file")
	}

	jp := strings.Repeat("日本語テスト", 400)
	truncated := truncateOutput(jp, 1500)
	if !utf8.ValidString(truncated) {
		t.Fatalf("truncated output is not valid UTF-8")
	}
	if utf8.RuneCountInString(truncated) != 1500 {
		t.Fatalf("expected 1500 runes, got %d", utf8.RuneCountInString(truncated))
	}
}
