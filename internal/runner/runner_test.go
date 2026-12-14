package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"demiurge/internal/db"
)

// @relation(SPEC-019)
func TestParseCommandArgs(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr error
	}{
		{
			name:  "windows quoted path with spaces",
			input: `"C:\Program Files\tool\bin.exe" --flag`,
			want:  []string{`C:\Program Files\tool\bin.exe`, "--flag"},
		},
		{
			name:  "single quoted arguments",
			input: `'my tool.sh' --msg 'hello world'`,
			want:  []string{"my tool.sh", "--msg", "hello world"},
		},
		{
			name:  "escaped double quote inside double quotes",
			input: `copilot --prompt "say \"hello\""`,
			want:  []string{"copilot", "--prompt", `say "hello"`},
		},
		{
			name:  "standard go test command",
			input: `go test -v ./...`,
			want:  []string{"go", "test", "-v", "./..."},
		},
		{
			name:    "whitespace only returns error without panic",
			input:   "   \t\n  ",
			wantErr: ErrEmptyCommand,
		},
		{
			name:    "empty string returns error",
			input:   "",
			wantErr: ErrEmptyCommand,
		},
		{
			name:    "unterminated double quote returns error",
			input:   `"C:\Program Files\tool\bin.exe --flag`,
			wantErr: ErrUnterminatedQuote,
		},
		{
			name:    "unterminated single quote returns error",
			input:   `'unclosed arg`,
			wantErr: ErrUnterminatedQuote,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCommandArgs(tc.input)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("ParseCommandArgs(%q) err=%v, want %v", tc.input, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCommandArgs(%q) unexpected err: %v", tc.input, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseCommandArgs(%q) = %#v, want %#v", tc.input, got, tc.want)
			}
		})
	}
}

func initTempGitRepo(t *testing.T) string {
	t.Helper()
	repoDir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=tester",
			"GIT_AUTHOR_EMAIL=tester@example.com",
			"GIT_COMMITTER_NAME=tester",
			"GIT_COMMITTER_EMAIL=tester@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# demo\n"), 0o600); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")
	return repoDir
}

// @relation(SPEC-019)
func TestHybridRunner_WhitespaceCommandsDoNotPanic(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "runner.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	repoDir := initTempGitRepo(t)
	repo, err := store.UpsertGitHubRepo(ctx, "example-org", "whitespace-test", "main", repoDir)
	if err != nil {
		t.Fatalf("UpsertGitHubRepo: %v", err)
	}
	spec, err := store.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "Whitespace Command Guard",
		BodyMD:    "### AC-1\n- **事前条件:** 空白コマンド\n- **対象:** HybridRunner\n- **事後条件:** panic しない",
		Status:    "approved",
		Component: "runner",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	// Case 1: Whitespace-only LocalAgentCmd must fail cleanly without panic.
	r1 := NewHybridRunner(store, nil)
	r1.LocalAgentCmd = "   \t  "
	r1.LocalTestCmd = ""
	job1, err := r1.Start(ctx, RunRequest{SpecKey: spec.Key, Mode: "local", RepoID: repo.ID, StartedBy: "tester"})
	if err == nil {
		t.Fatalf("expected error for whitespace-only LocalAgentCmd")
	}
	if job1.Status != "failed" || !strings.Contains(job1.LogText, "LocalAgentCmd が不正です") {
		t.Fatalf("unexpected job1 result: status=%s log=%s", job1.Status, job1.LogText)
	}

	// Case 2: Whitespace-only LocalTestCmd must fail cleanly without panic.
	r2 := NewHybridRunner(store, nil)
	r2.LocalAgentCmd = ""
	r2.LocalTestCmd = "    "
	job2, err := r2.Start(ctx, RunRequest{SpecKey: spec.Key, Mode: "local", RepoID: repo.ID, StartedBy: "tester"})
	if err == nil {
		t.Fatalf("expected error for whitespace-only LocalTestCmd")
	}
	if job2.Status != "failed" || !strings.Contains(job2.LogText, "LocalTestCmd が不正です") {
		t.Fatalf("unexpected job2 result: status=%s log=%s", job2.Status, job2.LogText)
	}
}

type blockingAgent struct {
	started chan struct{}
	unblock chan struct{}
}

func (b *blockingAgent) RunAgentInWorkdir(ctx context.Context, _, _ string) (string, error) {
	select {
	case <-b.started:
	default:
		close(b.started)
	}
	select {
	case <-b.unblock:
		return "agent finished", nil
	case <-ctx.Done():
		return "agent canceled", ctx.Err()
	}
}

// @relation(SPEC-019)
func TestHybridRunner_StartAsync_CancelUpdatesDB(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "runner-cancel.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	repoDir := initTempGitRepo(t)
	repo, err := store.UpsertGitHubRepo(ctx, "example-org", "cancel-test", "main", repoDir)
	if err != nil {
		t.Fatalf("UpsertGitHubRepo: %v", err)
	}
	spec, err := store.CreateItem(ctx, db.Item{
		ItemType:  "spec",
		Title:     "Async Cancel Test",
		BodyMD:    "### AC-1\n- **事前条件:** キャンセル\n- **対象:** HybridRunner\n- **事後条件:** failed 記録",
		Status:    "approved",
		Component: "runner",
		Priority:  1,
		CreatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	ag := &blockingAgent{started: make(chan struct{}), unblock: make(chan struct{})}
	r := NewHybridRunner(store, nil)
	r.Agent = ag
	r.LocalAgentCmd = ""
	r.LocalTestCmd = ""
	r.JobTimeout = 30 * time.Second

	job, err := r.StartAsync(ctx, RunRequest{SpecKey: spec.Key, Mode: "local", RepoID: repo.ID, StartedBy: "tester"})
	if err != nil {
		t.Fatalf("StartAsync: %v", err)
	}
	if job.ID == "" || job.Status != "queued" {
		t.Fatalf("expected queued job with ID, got %+v", job)
	}

	<-ag.started
	if !r.CancelJob(job.ID) {
		t.Fatalf("expected CancelJob(%s) to return true", job.ID)
	}
	r.Wait()

	finalJob, err := store.GetImplJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetImplJob: %v", err)
	}
	if finalJob.Status != "failed" {
		t.Fatalf("expected canceled job status=failed, got %s (log=%s)", finalJob.Status, finalJob.LogText)
	}
}
