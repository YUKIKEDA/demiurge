package verify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"demiurge/internal/db"
)

// DefaultDriftCommitThreshold is the minimum number of implementation commits
// after a SPEC's last update that triggers a Spec Drift Warning.
const DefaultDriftCommitThreshold = 2

// DriftOptions configures Spec Drift detection thresholds.
type DriftOptions struct {
	CommitThreshold int
}

func (o DriftOptions) threshold() int {
	if o.CommitThreshold <= 0 {
		return DefaultDriftCommitThreshold
	}
	return o.CommitThreshold
}

type gitRepoState struct {
	gitBin       string
	available    bool
	shallow      bool
	note         string
	specFileByID map[string]string // SPEC-xxx -> repo-relative slash path
}

// @relation(SPEC-006)
// @relation(SPEC-010)
// DetectSpecDrift evaluates whether a single SPEC shows signs of Spec Drift by
// comparing Git history of linked @relation implementation files against the SPEC's
// last modification time (Git file history or DB item_revisions) and inspecting
// unresolved undocumented_changes from the latest semantic PR consistency check.
func DetectSpecDrift(
	ctx context.Context,
	repoRoot, specsDir string,
	spec db.Item,
	impls []CodeEvidence,
	latestPR *db.ConsistencyCheck,
	latestRevAt *time.Time,
	opts DriftOptions,
) *db.SpecDrift {
	state := prepareGitRepoState(ctx, repoRoot, specsDir)
	return detectSpecDriftWithState(ctx, repoRoot, state, spec, impls, latestPR, latestRevAt, opts)
}

func prepareGitRepoState(ctx context.Context, repoRoot, specsDir string) gitRepoState {
	st := gitRepoState{
		specFileByID: indexSpecFiles(repoRoot, specsDir),
	}
	if strings.TrimSpace(repoRoot) == "" {
		st.note = "repo root is not configured; git-history drift check skipped"
		return st
	}
	gitBin, err := exec.LookPath("git")
	if err != nil {
		st.note = "git executable unavailable; git-history drift check skipped"
		return st
	}
	st.gitBin = gitBin

	if _, err := os.Stat(filepath.Join(repoRoot, ".git")); err != nil {
		out, revErr := runGitCommand(ctx, gitBin, repoRoot, "rev-parse", "--is-inside-work-tree")
		if revErr != nil || strings.TrimSpace(out) != "true" {
			st.note = ".git directory unavailable; git-history drift check skipped"
			return st
		}
	} else {
		out, revErr := runGitCommand(ctx, gitBin, repoRoot, "rev-parse", "--is-inside-work-tree")
		if revErr != nil || strings.TrimSpace(out) != "true" {
			st.note = "git repository unavailable; git-history drift check skipped"
			return st
		}
	}

	// Detect shallow clone via git rev-parse --is-shallow-repository (or .git/shallow).
	shallowOut, shallowErr := runGitCommand(ctx, gitBin, repoRoot, "rev-parse", "--is-shallow-repository")
	if (shallowErr == nil && strings.TrimSpace(shallowOut) == "true") || fileExists(filepath.Join(repoRoot, ".git", "shallow")) {
		st.shallow = true
		st.available = false
		st.note = "shallow git clone detected; git-history drift check skipped"
		return st
	}

	// Ensure repository has at least one commit (HEAD resolvable).
	if _, headErr := runGitCommand(ctx, gitBin, repoRoot, "rev-parse", "--verify", "HEAD"); headErr != nil {
		st.note = "git HEAD is unavailable; git-history drift check skipped"
		return st
	}

	st.available = true
	return st
}

func detectSpecDriftWithState(
	ctx context.Context,
	repoRoot string,
	state gitRepoState,
	spec db.Item,
	impls []CodeEvidence,
	latestPR *db.ConsistencyCheck,
	latestRevAt *time.Time,
	opts DriftOptions,
) *db.SpecDrift {
	threshold := opts.threshold()
	res := &db.SpecDrift{
		Status:       "ok",
		GitAvailable: state.available,
		ShallowClone: state.shallow,
		Note:         state.note,
	}

	// 1. Check unresolved undocumented_changes from the latest PR semantic verification.
	undoc := extractUndocumentedChanges(latestPR)
	if len(undoc) > 0 {
		res.UndocumentedChanges = undoc
		res.Reasons = append(res.Reasons, fmt.Sprintf("直近の PR 意味的検証で仕様未記載の変更 (undocumented_changes) が %d 件検出されています", len(undoc)))
	}

	// 2. Compare Git history of linked implementation files vs SPEC last update.
	specRel := resolveSpecRelPath(repoRoot, state.specFileByID, spec)
	res.SpecFile = specRel

	if state.available {
		implFiles := uniqueImplFiles(impls)
		if len(implFiles) > 0 {
			specHash, specGitTime, hasSpecGit := gitLastCommit(ctx, state.gitBin, repoRoot, specRel)

			// Determine effective spec last-updated timestamp (max of git commit time and DB manual revision time).
			var effectiveSpecTime time.Time
			if hasSpecGit {
				effectiveSpecTime = specGitTime
			}
			useRevCutoff := false
			if latestRevAt != nil && !latestRevAt.IsZero() {
				if !hasSpecGit || latestRevAt.After(effectiveSpecTime) {
					effectiveSpecTime = latestRevAt.UTC()
					useRevCutoff = true
				}
			}
			if !effectiveSpecTime.IsZero() {
				res.SpecLastUpdatedAt = effectiveSpecTime.UTC().Format(time.RFC3339)
			}

			var commits int
			var latestImplTime time.Time
			var driftedFiles []string

			switch {
			case hasSpecGit && !useRevCutoff:
				commits, latestImplTime, driftedFiles = gitImplCommitsAfterRef(ctx, state.gitBin, repoRoot, specHash, implFiles)
			case !effectiveSpecTime.IsZero():
				commits, latestImplTime, driftedFiles = gitImplCommitsAfterTime(ctx, state.gitBin, repoRoot, effectiveSpecTime, implFiles)
			}

			res.ImplCommitsSinceSpec = commits
			if !latestImplTime.IsZero() {
				res.ImplLastUpdatedAt = latestImplTime.UTC().Format(time.RFC3339)
			} else if _, implTime, ok := gitLastCommitAny(ctx, state.gitBin, repoRoot, implFiles); ok {
				res.ImplLastUpdatedAt = implTime.UTC().Format(time.RFC3339)
			}
			if len(driftedFiles) > 0 {
				res.DriftedFiles = driftedFiles
			}

			if commits >= threshold {
				res.Reasons = append(res.Reasons, fmt.Sprintf("仕様の最終更新以降、紐づく実装コードが %d コミット更新されています（閾値: %d）", commits, threshold))
			}
		}
	}

	if len(res.Reasons) > 0 {
		res.Status = "warning"
	} else if !state.available {
		res.Status = "unavailable"
	}
	return res
}

func extractUndocumentedChanges(latestPR *db.ConsistencyCheck) []string {
	if latestPR == nil || strings.TrimSpace(latestPR.DetailsJSON) == "" {
		return nil
	}
	var det VerificationDetails
	if err := json.Unmarshal([]byte(latestPR.DetailsJSON), &det); err != nil {
		return nil
	}
	if det.Semantic == nil || len(det.Semantic.UndocumentedChanges) == 0 {
		return nil
	}
	out := make([]string, 0, len(det.Semantic.UndocumentedChanges))
	for _, s := range det.Semantic.UndocumentedChanges {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func uniqueImplFiles(impls []CodeEvidence) []string {
	seen := make(map[string]struct{}, len(impls))
	out := make([]string, 0, len(impls))
	for _, ev := range impls {
		f := filepath.ToSlash(strings.TrimSpace(ev.File))
		if f == "" {
			continue
		}
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func resolveSpecRelPath(repoRoot string, index map[string]string, spec db.Item) string {
	if spec.SourceRef != nil {
		ref := filepath.ToSlash(strings.TrimSpace(*spec.SourceRef))
		if ref != "" && fileExists(filepath.Join(repoRoot, filepath.FromSlash(ref))) {
			return ref
		}
	}
	if p, ok := index[strings.ToUpper(spec.Key)]; ok {
		return p
	}
	return ""
}

func indexSpecFiles(repoRoot, specsDir string) map[string]string {
	idx := make(map[string]string)
	if strings.TrimSpace(specsDir) == "" {
		return idx
	}
	searchDir := specsDir
	if !filepath.IsAbs(searchDir) && strings.TrimSpace(repoRoot) != "" {
		searchDir = filepath.Join(repoRoot, searchDir)
	}
	_ = filepath.WalkDir(searchDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		rel, relErr := filepath.Rel(repoRoot, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "..") {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr == nil {
			if k := parseFrontmatterKey(string(raw)); k != "" {
				idx[strings.ToUpper(k)] = rel
				return nil
			}
		}
		base := strings.ToUpper(d.Name())
		if strings.HasPrefix(base, "SPEC-") {
			parts := strings.SplitN(strings.TrimSuffix(base, ".MD"), "-", 3)
			if len(parts) >= 2 {
				idx[parts[0]+"-"+parts[1]] = rel
			}
		}
		return nil
	})
	return idx
}

func parseFrontmatterKey(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return ""
	}
	rest := text[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "key:") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "key:"))
			val = strings.Trim(val, `"'`)
			return val
		}
	}
	return ""
}

func gitLastCommit(ctx context.Context, gitBin, repoRoot, relPath string) (string, time.Time, bool) {
	if relPath == "" {
		return "", time.Time{}, false
	}
	out, err := runGitCommand(ctx, gitBin, repoRoot, "log", "-1", "--format=%H\t%at", "--", relPath)
	if err != nil {
		return "", time.Time{}, false
	}
	return parseHashAndUnix(strings.TrimSpace(out))
}

func gitLastCommitAny(ctx context.Context, gitBin, repoRoot string, relPaths []string) (string, time.Time, bool) {
	if len(relPaths) == 0 {
		return "", time.Time{}, false
	}
	args := append([]string{"log", "-1", "--format=%H\t%at", "--"}, relPaths...)
	out, err := runGitCommand(ctx, gitBin, repoRoot, args...)
	if err != nil {
		return "", time.Time{}, false
	}
	return parseHashAndUnix(strings.TrimSpace(out))
}

func gitImplCommitsAfterRef(ctx context.Context, gitBin, repoRoot, specHash string, implFiles []string) (int, time.Time, []string) {
	args := append([]string{"log", specHash + "..HEAD", "--format=COMMIT\t%H\t%at", "--name-only", "--"}, implFiles...)
	out, err := runGitCommand(ctx, gitBin, repoRoot, args...)
	if err != nil {
		return 0, time.Time{}, nil
	}
	return parseCommitLogOutput(out, time.Time{})
}

func gitImplCommitsAfterTime(ctx context.Context, gitBin, repoRoot string, cutoff time.Time, implFiles []string) (int, time.Time, []string) {
	args := append([]string{"log", "--format=COMMIT\t%H\t%at", "--name-only", "--"}, implFiles...)
	out, err := runGitCommand(ctx, gitBin, repoRoot, args...)
	if err != nil {
		return 0, time.Time{}, nil
	}
	return parseCommitLogOutput(out, cutoff)
}

func parseCommitLogOutput(out string, cutoff time.Time) (int, time.Time, []string) {
	seenCommits := make(map[string]struct{})
	seenFiles := make(map[string]struct{})
	var latest time.Time
	includeCurrent := false

	for _, rawLine := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "COMMIT\t") {
			parts := strings.Split(line, "\t")
			if len(parts) < 3 {
				includeCurrent = false
				continue
			}
			hash := parts[1]
			sec, err := strconv.ParseInt(parts[2], 10, 64)
			if err != nil {
				includeCurrent = false
				continue
			}
			ts := time.Unix(sec, 0).UTC()
			if !cutoff.IsZero() && !ts.After(cutoff) {
				includeCurrent = false
				continue
			}
			includeCurrent = true
			seenCommits[hash] = struct{}{}
			if ts.After(latest) {
				latest = ts
			}
			continue
		}
		if includeCurrent {
			seenFiles[filepath.ToSlash(line)] = struct{}{}
		}
	}

	files := make([]string, 0, len(seenFiles))
	for f := range seenFiles {
		files = append(files, f)
	}
	sort.Strings(files)
	return len(seenCommits), latest, files
}

func parseHashAndUnix(line string) (string, time.Time, bool) {
	if line == "" {
		return "", time.Time{}, false
	}
	parts := strings.Split(line, "\t")
	if len(parts) < 2 {
		return "", time.Time{}, false
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err != nil {
		return "", time.Time{}, false
	}
	return strings.TrimSpace(parts[0]), time.Unix(sec, 0).UTC(), true
}

func runGitCommand(ctx context.Context, gitBin, dir string, args ...string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, gitBin, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
