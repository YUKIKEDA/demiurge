package verify

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"demiurge/internal/db"
)

func setupCIReportFixture(t *testing.T) (string, *db.Store) {
	t.Helper()
	repoDir := t.TempDir()
	specsDir := filepath.Join(repoDir, "specs")
	if err := os.MkdirAll(specsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	store, err := db.Open(filepath.Join(t.TempDir(), "ci.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	story, err := store.CreateItem(ctx, db.Item{
		Key: "STORY-001", ItemType: "story", Title: "CI自動フィードバック", Component: "verify", Status: "approved", CreatedBy: "test",
		BodyMD: "PRで品質状況を即座に把握できる。",
	})
	if err != nil {
		t.Fatal(err)
	}
	reqItem, err := store.CreateItem(ctx, db.Item{
		Key: "REQ-001", ItemType: "req", Title: "CIレポート要件", Component: "verify", Status: "approved", CreatedBy: "test",
		BodyMD: "変更ファイルから影響仕様を抽出する。",
	})
	if err != nil {
		t.Fatal(err)
	}
	specItem, err := store.CreateItem(ctx, db.Item{
		Key: "SPEC-001", ItemType: "spec", Title: "CIレポート出力仕様", Component: "verify", Status: "approved", CreatedBy: "test",
		BodyMD: "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** CIレポートを実行したとき\n- **対象:** CLIレポーター\n- **事後条件:** Markdown/JSON/SARIF形式で結果を出力する",
	})
	if err != nil {
		t.Fatal(err)
	}
	if linkErr := store.CreateLink(ctx, reqItem.ID, story.ID, "derives_from", "test"); linkErr != nil {
		t.Fatal(linkErr)
	}
	if linkErr := store.CreateLink(ctx, specItem.ID, reqItem.ID, "derives_from", "test"); linkErr != nil {
		t.Fatal(linkErr)
	}

	if mkErr := os.MkdirAll(filepath.Join(repoDir, "pkg"), 0o755); mkErr != nil {
		t.Fatal(mkErr)
	}
	if wErr := os.WriteFile(filepath.Join(repoDir, "pkg", "reporter.go"), []byte("package pkg\n\n// @relation(SPEC-001)\nfunc Report() {}\n"), 0o600); wErr != nil {
		t.Fatal(wErr)
	}
	if wErr := os.WriteFile(filepath.Join(repoDir, "pkg", "reporter_test.go"), []byte("package pkg\n\nimport \"testing\"\n\n// @relation(SPEC-001)\nfunc TestReport(t *testing.T) {}\n"), 0o600); wErr != nil {
		t.Fatal(wErr)
	}
	return repoDir, store
}

func TestBuildCIReport_FormatsMarkdownJSONAndSARIF(t *testing.T) {
	repoDir, store := setupCIReportFixture(t)

	rep, err := BuildCIReport(context.Background(), store, CIReportOptions{
		RepoRoot:     repoDir,
		BaseRef:      "origin/main",
		ChangedFiles: []string{"pkg/reporter.go", "pkg/untagged.go"},
	})
	if err != nil {
		t.Fatalf("BuildCIReport failed: %v", err)
	}
	if !rep.Passed {
		t.Fatalf("expected Passed=true, got findings: %+v", rep.Findings)
	}
	if len(rep.ImpactedSpecs) != 1 || rep.ImpactedSpecs[0].SpecKey != "SPEC-001" {
		t.Fatalf("expected SPEC-001 impacted, got: %+v", rep.ImpactedSpecs)
	}
	if len(rep.ImpactedSpecs[0].REQKeys) != 1 || rep.ImpactedSpecs[0].REQKeys[0] != "REQ-001" {
		t.Fatalf("expected parent REQ-001, got: %+v", rep.ImpactedSpecs[0].REQKeys)
	}
	if len(rep.ImpactedSpecs[0].StoryKeys) != 1 || rep.ImpactedSpecs[0].StoryKeys[0] != "STORY-001" {
		t.Fatalf("expected parent STORY-001, got: %+v", rep.ImpactedSpecs[0].StoryKeys)
	}
	if len(rep.UntaggedChangedFiles) != 1 || rep.UntaggedChangedFiles[0] != "pkg/untagged.go" {
		t.Fatalf("expected pkg/untagged.go in untagged list, got: %+v", rep.UntaggedChangedFiles)
	}

	md := FormatCIReportMarkdown(rep)
	for _, want := range []string{"Demiurge CI Assurance Report — PASS", "`SPEC-001`", "REQ-001", "STORY-001", "pkg/untagged.go"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}

	jsonBytes, err := FormatCIReportJSON(rep)
	if err != nil {
		t.Fatalf("FormatCIReportJSON: %v", err)
	}
	var decoded CIReport
	if unmErr := json.Unmarshal(jsonBytes, &decoded); unmErr != nil {
		t.Fatalf("invalid JSON output: %v", unmErr)
	}

	sarifBytes, err := FormatCIReportSARIF(rep)
	if err != nil {
		t.Fatalf("FormatCIReportSARIF: %v", err)
	}
	var sarif map[string]any
	if unmErr := json.Unmarshal(sarifBytes, &sarif); unmErr != nil {
		t.Fatalf("invalid SARIF output: %v", unmErr)
	}
	if sarif["version"] != "2.1.0" {
		t.Fatalf("expected SARIF 2.1.0, got: %+v", sarif["version"])
	}
}

func TestBuildCIReport_BoundaryNoGitAndUntaggedAndFailure(t *testing.T) {
	repoDir, store := setupCIReportFixture(t)

	// 1. No .git directory -> graceful fallback without error
	repNoGit, err := BuildCIReport(context.Background(), store, CIReportOptions{
		RepoRoot: repoDir,
		BaseRef:  "origin/main",
	})
	if err != nil {
		t.Fatalf("expected graceful handling without .git, got: %v", err)
	}
	if repNoGit.GitDiffAvailable {
		t.Fatalf("expected GitDiffAvailable=false for non-git dir")
	}
	if repNoGit.GitDiffNote == "" {
		t.Fatalf("expected explanatory GitDiffNote when .git is missing")
	}

	// 2. Add orphan relation tag for SPEC-999 -> Passed=false and SARIF includes DEMI-ORPHAN-RELATION
	if wErr := os.WriteFile(filepath.Join(repoDir, "pkg", "orphan.go"), []byte("package pkg\n\n// @relation(SPEC-999)\nfunc Orphan() {}\n"), 0o600); wErr != nil {
		t.Fatal(wErr)
	}
	repFail, err := BuildCIReport(context.Background(), store, CIReportOptions{
		RepoRoot:     repoDir,
		BaseRef:      "origin/main",
		ChangedFiles: []string{"pkg/no_tags.go"},
	})
	if err != nil {
		t.Fatalf("BuildCIReport failed: %v", err)
	}
	if repFail.Passed {
		t.Fatalf("expected Passed=false when orphan @relation exists")
	}
	sarifBytes, err := FormatCIReportSARIF(repFail)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sarifBytes), "DEMI-ORPHAN-RELATION") {
		t.Fatalf("expected DEMI-ORPHAN-RELATION in SARIF:\n%s", string(sarifBytes))
	}
}

func TestBuildCIReport_RealGitDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	repoDir, store := setupCIReportFixture(t)

	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}
	runGit("init", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	runGit("add", "-A")
	runGit("commit", "-m", "initial")

	// Modify pkg/reporter.go in a second commit
	if wErr := os.WriteFile(filepath.Join(repoDir, "pkg", "reporter.go"), []byte("package pkg\n\n// @relation(SPEC-001)\nfunc Report() { /* updated */ }\n"), 0o600); wErr != nil {
		t.Fatal(wErr)
	}
	runGit("add", "pkg/reporter.go")
	runGit("commit", "-m", "update reporter")

	rep, err := BuildCIReport(context.Background(), store, CIReportOptions{
		RepoRoot: repoDir,
		BaseRef:  "HEAD~1",
	})
	if err != nil {
		t.Fatalf("BuildCIReport with git diff failed: %v", err)
	}
	if !rep.GitDiffAvailable {
		t.Fatalf("expected GitDiffAvailable=true")
	}
	if len(rep.ChangedFiles) != 1 || rep.ChangedFiles[0] != "pkg/reporter.go" {
		t.Fatalf("expected pkg/reporter.go from git diff, got: %+v", rep.ChangedFiles)
	}
	if len(rep.ImpactedSpecs) != 1 || rep.ImpactedSpecs[0].SpecKey != "SPEC-001" {
		t.Fatalf("expected SPEC-001 impacted from real git diff, got: %+v", rep.ImpactedSpecs)
	}
}
