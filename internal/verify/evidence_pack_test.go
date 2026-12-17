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

func runGitEvidenceTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

// @relation(SPEC-008)
// @relation(SPEC-010)
// @relation(SPEC-014)
// @relation(SPEC-022)
func TestBuildEvidencePack_FormatsHTMLMarkdownJSON(t *testing.T) {
	repo := t.TempDir()
	specsDir := filepath.Join(repo, "specs")
	if err := os.MkdirAll(filepath.Join(specsDir, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "internal", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}

	productMD := `---
name: Demiurge Demo
version: 1.2.3
tagline: Quality Assurance Platform
purpose: Deliver auditable release certificates.
principles:
  - Single source of truth
---
`
	if err := os.WriteFile(filepath.Join(specsDir, "product.md"), []byte(productMD), 0o644); err != nil {
		t.Fatal(err)
	}

	// Write sample Go impl + test with @relation(SPEC-001)
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/demo\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	implCode := "package demo\n\n// @relation(SPEC-001)\nfunc ExportEvidence() string { return \"ok\" }\n"
	testCode := "package demo\n\nimport \"testing\"\n\n// @relation(SPEC-001)\nfunc TestExportEvidence(t *testing.T) {\n\tif ExportEvidence() != \"ok\" { t.Fatal(\"bad\") }\n}\n"
	if err := os.WriteFile(filepath.Join(repo, "internal", "demo", "demo.go"), []byte(implCode), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "internal", "demo", "demo_test.go"), []byte(testCode), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, gitErr := exec.LookPath("git"); gitErr == nil {
		runGitEvidenceTest(t, repo, "init")
		runGitEvidenceTest(t, repo, "config", "user.name", "Test User")
		runGitEvidenceTest(t, repo, "config", "user.email", "test@example.com")
		runGitEvidenceTest(t, repo, "add", ".")
		runGitEvidenceTest(t, repo, "commit", "-m", "initial commit")
	}

	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	story, err := store.CreateItem(ctx, db.Item{
		Key:       "STORY-001",
		ItemType:  "story",
		Title:     "QA監査用の証明書出力",
		BodyMD:    "QAエンジニアとしてリリース品質証明書を出力したい。",
		Status:    "approved",
		Component: "verify",
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := store.CreateItem(ctx, db.Item{
		Key:       "REQ-001",
		ItemType:  "req",
		Title:     "Evidence Pack 出力",
		BodyMD:    "HTML/Markdown/JSON 形式で凍結出力できること。",
		Status:    "approved",
		Component: "verify",
	})
	if err != nil {
		t.Fatal(err)
	}
	specBody := `## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件**: ユーザーが Evidence Pack 出力を実行したとき
- **対象**: Demiurge Evidence Pack 生成エンジン
- **事後条件**: コミット SHA と検証結果を含む単一 HTML を出力する`
	spec, err := store.CreateItem(ctx, db.Item{
		Key:       "SPEC-001",
		ItemType:  "spec",
		Title:     "Evidence Pack 凍結出力仕様",
		BodyMD:    specBody,
		Status:    "approved",
		Component: "verify",
	})
	if err != nil {
		t.Fatal(err)
	}
	adr, err := store.CreateItem(ctx, db.Item{
		Key:       "ADR-001",
		ItemType:  "adr",
		Title:     "オフライン自己完結 HTML 採用",
		BodyMD:    "外部 CDN に依存しない単一 HTML を採用する。",
		Status:    "approved",
		Component: "verify",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err = store.CreateLink(ctx, req.ID, story.ID, "derives_from", "test"); err != nil {
		t.Fatal(err)
	}
	if err = store.CreateLink(ctx, spec.ID, req.ID, "derives_from", "test"); err != nil {
		t.Fatal(err)
	}
	if err = store.CreateLink(ctx, spec.ID, adr.ID, "decided_by", "test"); err != nil {
		t.Fatal(err)
	}

	engine := NewAssuranceEngine(store, specsDir, repo)
	if err = engine.ScanStatic(); err != nil {
		t.Fatal(err)
	}
	// Seed simulated live test result with duration_ms so unit test does not spawn nested go test.
	engine.mu.Lock()
	engine.liveRunStatus = "passed"
	engine.liveRunDurationMS = 12.5
	engine.liveResults["example.com/demo/internal/demo::TestExportEvidence"] = LiveTestResult{
		Package:    "example.com/demo/internal/demo",
		Test:       "TestExportEvidence",
		Status:     "pass",
		DurationMS: 4.2,
	}
	engine.mu.Unlock()

	pack, err := BuildEvidencePack(ctx, engine, EvidencePackOptions{
		MilestoneNumber: 1,
		MilestoneTitle:  "v1.0.0",
	})
	if err != nil {
		t.Fatalf("BuildEvidencePack failed: %v", err)
	}
	if pack.Product.Name != "Demiurge Demo" {
		t.Fatalf("expected Product.Name=Demiurge Demo, got %q", pack.Product.Name)
	}
	if len(pack.Stories) != 1 || len(pack.Requirements) != 1 || len(pack.Specs) != 1 || len(pack.ADRs) != 1 {
		t.Fatalf("unexpected item counts: stories=%d reqs=%d specs=%d adrs=%d",
			len(pack.Stories), len(pack.Requirements), len(pack.Specs), len(pack.ADRs))
	}
	if !pack.AllPassed {
		t.Fatalf("expected AllPassed=true, warnings=%v", pack.Warnings)
	}
	if _, gitErr := exec.LookPath("git"); gitErr == nil && len(pack.CommitSHA) != 40 {
		t.Fatalf("expected 40-char commit SHA, got %q", pack.CommitSHA)
	}

	// 1. Verify JSON format
	jsonBytes, err := FormatEvidencePackJSON(pack)
	if err != nil {
		t.Fatalf("FormatEvidencePackJSON failed: %v", err)
	}
	var roundTrip EvidencePack
	if err = json.Unmarshal(jsonBytes, &roundTrip); err != nil {
		t.Fatalf("JSON unmarshal failed: %v", err)
	}
	if roundTrip.CommitSHA != pack.CommitSHA || len(roundTrip.Specs) != 1 {
		t.Fatalf("unexpected JSON round-trip: %+v", roundTrip)
	}

	// 2. Verify Markdown format
	md := FormatEvidencePackMarkdown(pack)
	for _, want := range []string{pack.CommitSHA, "Demiurge Demo", "SPEC-001", "ExportEvidence", "TestExportEvidence", "4.2ms"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q", want)
		}
	}

	// 3. Verify self-contained offline HTML format (zero external CDN / network deps)
	htmlOut, err := FormatEvidencePackHTML(pack)
	if err != nil {
		t.Fatalf("FormatEvidencePackHTML failed: %v", err)
	}
	for _, want := range []string{"<!DOCTYPE html>", pack.CommitSHA, "Demiurge Demo", "SPEC-001", "STORY-001", "REQ-001", "ADR-001", "ExportEvidence", "TestExportEvidence", "4.2 ms"} {
		if !strings.Contains(htmlOut, want) {
			t.Fatalf("HTML missing %q", want)
		}
	}
	lowerHTML := strings.ToLower(htmlOut)
	for _, forbidden := range []string{"<link ", "<script", "@import", "http://", "https://"} {
		if strings.Contains(lowerHTML, forbidden) {
			t.Fatalf("HTML must be completely offline self-contained; found forbidden %q", forbidden)
		}
	}
}

func TestBuildEvidencePack_FilterKeysAndNoGit(t *testing.T) {
	noGitRepo := t.TempDir()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	_, _ = store.CreateItem(ctx, db.Item{Key: "SPEC-001", ItemType: "spec", Title: "Included", Status: "approved"})
	_, _ = store.CreateItem(ctx, db.Item{Key: "SPEC-002", ItemType: "spec", Title: "Excluded", Status: "approved"})

	engine := NewAssuranceEngine(store, filepath.Join(noGitRepo, "specs"), noGitRepo)
	pack, err := BuildEvidencePack(ctx, engine, EvidencePackOptions{
		FilterKeys: []string{"SPEC-001"},
	})
	if err != nil {
		t.Fatalf("BuildEvidencePack failed: %v", err)
	}
	if pack.CommitSHA != "unknown" {
		t.Fatalf("expected CommitSHA=unknown in non-git dir, got %q", pack.CommitSHA)
	}
	if len(pack.Specs) != 1 || pack.Specs[0].Spec.Key != "SPEC-001" {
		t.Fatalf("expected only SPEC-001, got %+v", pack.Specs)
	}
}
