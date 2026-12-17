package verify

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
)

func runGitTestCmd(t *testing.T, dir string, args ...string) {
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

// @relation(SPEC-006)
// @relation(SPEC-010)
func TestDetectSpecDrift_ImplCommitsAfterSpecUpdate(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	repo := t.TempDir()
	runGitTestCmd(t, repo, "init")
	runGitTestCmd(t, repo, "config", "user.name", "Test User")
	runGitTestCmd(t, repo, "config", "user.email", "test@example.com")

	specDir := filepath.Join(repo, "specs", "specs")
	implDir := filepath.Join(repo, "internal", "sample")
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(implDir, 0o755); err != nil {
		t.Fatal(err)
	}

	specPath := filepath.Join(specDir, "SPEC-001.md")
	implPath := filepath.Join(implDir, "sample.go")

	if err := os.WriteFile(specPath, []byte("---\nkey: SPEC-001\ntitle: Sample Spec\n---\nBody v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(implPath, []byte("package sample\n// v1\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, repo, "add", ".")
	runGitTestCmd(t, repo, "commit", "-m", "initial spec and impl")

	specItem := db.Item{
		Key:    "SPEC-001",
		Status: "approved",
	}
	impls := []CodeEvidence{
		{SpecKey: "SPEC-001", File: "internal/sample/sample.go", Symbol: "Run"},
	}

	ctx := context.Background()

	// Initial state: spec and impl committed together -> no drift.
	d0 := DetectSpecDrift(ctx, repo, filepath.Join(repo, "specs"), specItem, impls, nil, nil, DriftOptions{})
	if d0.Status != "ok" {
		t.Fatalf("expected status=ok initially, got %+v", d0)
	}
	if d0.ImplCommitsSinceSpec != 0 {
		t.Fatalf("expected 0 commits since spec update, got %d", d0.ImplCommitsSinceSpec)
	}

	// Commit 1 on impl only (below default threshold of 2) -> still ok, count=1.
	if err := os.WriteFile(implPath, []byte("package sample\n// v2\nfunc Run() { _ = 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, repo, "add", ".")
	runGitTestCmd(t, repo, "commit", "-m", "impl change 1")

	d1 := DetectSpecDrift(ctx, repo, filepath.Join(repo, "specs"), specItem, impls, nil, nil, DriftOptions{})
	if d1.Status != "ok" || d1.ImplCommitsSinceSpec != 1 {
		t.Fatalf("expected status=ok and count=1 after 1 impl commit, got %+v", d1)
	}

	// Commit 2 on impl only (reaches threshold=2) -> drift warning!
	if err := os.WriteFile(implPath, []byte("package sample\n// v3\nfunc Run() { _ = 2 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, repo, "add", ".")
	runGitTestCmd(t, repo, "commit", "-m", "impl change 2")

	d2 := DetectSpecDrift(ctx, repo, filepath.Join(repo, "specs"), specItem, impls, nil, nil, DriftOptions{})
	if d2.Status != "warning" {
		t.Fatalf("expected status=warning after 2 impl commits, got %+v", d2)
	}
	if d2.ImplCommitsSinceSpec != 2 {
		t.Fatalf("expected ImplCommitsSinceSpec=2, got %d", d2.ImplCommitsSinceSpec)
	}
	if len(d2.DriftedFiles) != 1 || d2.DriftedFiles[0] != "internal/sample/sample.go" {
		t.Fatalf("unexpected drifted files: %v", d2.DriftedFiles)
	}
	if len(d2.Reasons) == 0 {
		t.Fatalf("expected drift reason to be populated")
	}

	// Manual DB revision newer than the impl commits should clear git drift.
	futureRev := time.Now().UTC().Add(1 * time.Hour)
	dRev := DetectSpecDrift(ctx, repo, filepath.Join(repo, "specs"), specItem, impls, nil, &futureRev, DriftOptions{})
	if dRev.Status != "ok" || dRev.ImplCommitsSinceSpec != 0 {
		t.Fatalf("expected manual DB revision to clear drift, got %+v", dRev)
	}

	// Updating the spec file in git should also clear drift back to ok.
	if err := os.WriteFile(specPath, []byte("---\nkey: SPEC-001\ntitle: Sample Spec\n---\nBody v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, repo, "add", ".")
	runGitTestCmd(t, repo, "commit", "-m", "update spec to match impl")

	d3 := DetectSpecDrift(ctx, repo, filepath.Join(repo, "specs"), specItem, impls, nil, nil, DriftOptions{})
	if d3.Status != "ok" || d3.ImplCommitsSinceSpec != 0 {
		t.Fatalf("expected status=ok after spec update commit, got %+v", d3)
	}
}

func TestDetectSpecDrift_UndocumentedChangesFromPRCheck(t *testing.T) {
	noGitDir := t.TempDir()
	detBytes, _ := json.Marshal(VerificationDetails{
		Semantic: &ai.SemanticVerifyOutput{
			Verdict:             "warning",
			Summary:             "undocumented change found",
			UndocumentedChanges: []string{"Added unrecorded retry timeout parameter"},
		},
	})
	prCheck := &db.ConsistencyCheck{
		Verdict:     "warning",
		DetailsJSON: string(detBytes),
	}

	d := DetectSpecDrift(context.Background(), noGitDir, filepath.Join(noGitDir, "specs"), db.Item{Key: "SPEC-001"}, nil, prCheck, nil, DriftOptions{})
	if d.Status != "warning" {
		t.Fatalf("expected status=warning from undocumented_changes, got %+v", d)
	}
	if len(d.UndocumentedChanges) != 1 {
		t.Fatalf("expected 1 undocumented change, got %v", d.UndocumentedChanges)
	}
	if d.GitAvailable {
		t.Fatalf("expected GitAvailable=false in non-git dir")
	}
}

func TestDetectSpecDrift_GracefulDegradationNoGitAndShallowClone(t *testing.T) {
	ctx := context.Background()

	// Case 1: Directory without .git
	noGitDir := t.TempDir()
	dNoGit := DetectSpecDrift(ctx, noGitDir, filepath.Join(noGitDir, "specs"), db.Item{Key: "SPEC-001"}, []CodeEvidence{
		{SpecKey: "SPEC-001", File: "main.go"},
	}, nil, nil, DriftOptions{})
	if dNoGit.Status != "unavailable" || dNoGit.GitAvailable || dNoGit.ShallowClone {
		t.Fatalf("expected graceful unavailable without .git, got %+v", dNoGit)
	}

	// Case 2: Real shallow clone (--depth=1)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	originRepo := t.TempDir()
	runGitTestCmd(t, originRepo, "init")
	runGitTestCmd(t, originRepo, "config", "user.name", "Test User")
	runGitTestCmd(t, originRepo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(originRepo, "a.txt"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, originRepo, "add", ".")
	runGitTestCmd(t, originRepo, "commit", "-m", "c1")
	if err := os.WriteFile(filepath.Join(originRepo, "a.txt"), []byte("2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, originRepo, "add", ".")
	runGitTestCmd(t, originRepo, "commit", "-m", "c2")

	shallowDir := filepath.Join(t.TempDir(), "shallow")
	runGitTestCmd(t, t.TempDir(), "clone", "--depth=1", "file://"+originRepo, shallowDir)

	dShallow := DetectSpecDrift(ctx, shallowDir, filepath.Join(shallowDir, "specs"), db.Item{Key: "SPEC-001"}, []CodeEvidence{
		{SpecKey: "SPEC-001", File: "a.txt"},
	}, nil, nil, DriftOptions{})
	if dShallow.Status != "unavailable" || dShallow.GitAvailable || !dShallow.ShallowClone {
		t.Fatalf("expected graceful unavailable on shallow clone, got %+v", dShallow)
	}
}
