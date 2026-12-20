package verify

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"demiurge/internal/db"
)

// DefaultDriftCommitThreshold is the minimum number of implementation commits
// after a SPEC's last update that triggers a Spec Drift Warning.
const DefaultDriftCommitThreshold = 2

// maxGitPathspecChars caps pathspec CLI argument size so Windows CreateProcess (32,767 chars) never overflows.
const maxGitPathspecChars = 20000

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
	headSHA      string
	available    bool
	shallow      bool
	note         string
	specIndexSig string
	specFileByID map[string]string // SPEC-xxx -> repo-relative slash path
}

type gitCommitNode struct {
	hash      string
	parents   []string
	timestamp time.Time
	files     map[string]struct{}
}

type gitHistoryGraph struct {
	headSHA     string
	pathsSig    string
	commits     []gitCommitNode // ordered newest-first
	indexByHash map[string]int
	lastByFile  map[string]int // relPath -> index of newest commit touching relPath
}

type specFileIndexCache struct {
	mu           sync.Mutex
	repoRoot     string
	specsDir     string
	signature    string
	checkedAt    time.Time
	specFileByID map[string]string
}

var (
	globalSpecIndexCache specFileIndexCache

	gitLookPathMu     sync.Mutex
	gitLookPathCached string
	gitLookPathAt     time.Time
)

func cachedGitExecutable() (string, error) {
	gitLookPathMu.Lock()
	defer gitLookPathMu.Unlock()
	if gitLookPathCached != "" && time.Since(gitLookPathAt) < 30*time.Second {
		if fileExists(gitLookPathCached) {
			return gitLookPathCached, nil
		}
	}
	p, err := exec.LookPath("git")
	if err != nil {
		gitLookPathCached = ""
		return "", err
	}
	gitLookPathCached = p
	gitLookPathAt = time.Now()
	return p, nil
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
	var graph *gitHistoryGraph
	if state.available {
		specRel := resolveSpecRelPath(repoRoot, state.specFileByID, spec)
		tracked := uniqueImplFiles(impls)
		if specRel != "" {
			tracked = append(tracked, specRel)
		}
		graph = buildGitHistoryGraph(ctx, state.gitBin, repoRoot, state.headSHA, tracked)
	}
	return detectSpecDriftWithGraph(repoRoot, state, graph, spec, impls, latestPR, latestRevAt, opts)
}

func prepareGitRepoState(ctx context.Context, repoRoot, specsDir string) gitRepoState {
	idxMap, idxSig := cachedIndexSpecFiles(repoRoot, specsDir)
	st := gitRepoState{
		specIndexSig: idxSig,
		specFileByID: idxMap,
	}
	if strings.TrimSpace(repoRoot) == "" {
		st.note = "repo root is not configured; git-history drift check skipped"
		return st
	}
	gitBin, err := cachedGitExecutable()
	if err != nil {
		st.note = "git executable unavailable; git-history drift check skipped"
		return st
	}
	st.gitBin = gitBin

	// Fast path: inspect .git/HEAD, refs, and shallow directly in pure Go (zero subprocesses).
	if fastHead, fastShallow, fastStatus := inspectGitHeadPureGo(repoRoot); fastStatus != pureGitFallback {
		switch fastStatus {
		case pureGitShallow:
			st.shallow = true
			st.available = false
			st.note = "shallow git clone detected; git-history drift check skipped"
			return st
		case pureGitUnborn:
			st.note = "git HEAD is unavailable; git-history drift check skipped"
			return st
		case pureGitOK:
			st.headSHA = fastHead
			st.shallow = fastShallow
			st.available = true
			return st
		}
	}

	// Fallback for ancestor .git directories or non-standard ref backends (single git rev-parse call).
	out, revErr := runGitCommand(ctx, gitBin, repoRoot, "rev-parse", "--is-inside-work-tree", "--is-shallow-repository")
	if revErr != nil {
		st.note = ".git directory unavailable; git-history drift check skipped"
		return st
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(out, "\r\n", "\n")), "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != "true" {
		st.note = "git repository unavailable; git-history drift check skipped"
		return st
	}
	if strings.TrimSpace(lines[1]) == "true" || fileExists(filepath.Join(repoRoot, ".git", "shallow")) {
		st.shallow = true
		st.available = false
		st.note = "shallow git clone detected; git-history drift check skipped"
		return st
	}

	headOut, headErr := runGitCommand(ctx, gitBin, repoRoot, "rev-parse", "--verify", "HEAD")
	if headErr != nil {
		st.note = "git HEAD is unavailable; git-history drift check skipped"
		return st
	}
	st.headSHA = strings.ToLower(strings.TrimSpace(headOut))
	st.available = true
	return st
}

type pureGitResult int

const (
	pureGitFallback pureGitResult = iota
	pureGitOK
	pureGitShallow
	pureGitUnborn
)

func inspectGitHeadPureGo(repoRoot string) (headSHA string, shallow bool, status pureGitResult) {
	dotGit := filepath.Join(repoRoot, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return "", false, pureGitFallback
	}

	gitDir := dotGit
	if !info.IsDir() {
		raw, readErr := os.ReadFile(dotGit)
		if readErr != nil {
			return "", false, pureGitFallback
		}
		line := strings.TrimSpace(string(raw))
		if !strings.HasPrefix(line, "gitdir:") {
			return "", false, pureGitFallback
		}
		relDir := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
		if !filepath.IsAbs(relDir) {
			relDir = filepath.Join(repoRoot, relDir)
		}
		gitDir = filepath.Clean(relDir)
	}

	commonDir := gitDir
	if rawCommon, cErr := os.ReadFile(filepath.Join(gitDir, "commondir")); cErr == nil {
		relCommon := strings.TrimSpace(string(rawCommon))
		if relCommon != "" {
			if !filepath.IsAbs(relCommon) {
				relCommon = filepath.Join(gitDir, relCommon)
			}
			commonDir = filepath.Clean(relCommon)
		}
	}

	if fileExists(filepath.Join(gitDir, "shallow")) || fileExists(filepath.Join(commonDir, "shallow")) {
		return "", true, pureGitShallow
	}
	if fileExists(filepath.Join(commonDir, "reftable")) {
		return "", false, pureGitFallback
	}

	headBytes, hErr := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if hErr != nil {
		return "", false, pureGitFallback
	}
	headText := strings.TrimSpace(string(headBytes))
	if isHex40(headText) {
		return strings.ToLower(headText), false, pureGitOK
	}
	if !strings.HasPrefix(headText, "ref:") {
		return "", false, pureGitFallback
	}
	refName := strings.TrimSpace(strings.TrimPrefix(headText, "ref:"))
	if refName == "" || strings.Contains(refName, "..") {
		return "", false, pureGitFallback
	}

	for _, base := range []string{gitDir, commonDir} {
		refPath := filepath.Join(base, filepath.FromSlash(refName))
		if refBytes, rErr := os.ReadFile(refPath); rErr == nil {
			cand := strings.TrimSpace(string(refBytes))
			if isHex40(cand) {
				return strings.ToLower(cand), false, pureGitOK
			}
		}
	}

	if packedSHA, ok := lookupPackedRef(filepath.Join(commonDir, "packed-refs"), refName); ok {
		return packedSHA, false, pureGitOK
	}

	// Standard refs directory exists with no matching branch file or packed-ref -> unborn HEAD (0 commits).
	if st, sErr := os.Stat(filepath.Join(commonDir, "refs")); sErr == nil && st.IsDir() {
		return "", false, pureGitUnborn
	}
	return "", false, pureGitFallback
}

func isHex40(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func lookupPackedRef(packedRefsPath, targetRef string) (string, bool) {
	f, err := os.Open(packedRefsPath)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == '^' {
			continue
		}
		spaceIdx := strings.IndexByte(line, ' ')
		if spaceIdx <= 0 {
			continue
		}
		sha := line[:spaceIdx]
		ref := strings.TrimSpace(line[spaceIdx+1:])
		if ref == targetRef && isHex40(sha) {
			return strings.ToLower(sha), true
		}
	}
	return "", false
}

func normalizeTrackedPaths(paths []string) ([]string, string) {
	if len(paths) == 0 {
		return nil, ""
	}
	seen := make(map[string]struct{}, len(paths))
	dedup := make([]string, 0, len(paths))
	for _, p := range paths {
		clean := filepath.ToSlash(strings.TrimSpace(p))
		if clean == "" {
			continue
		}
		if _, exists := seen[clean]; exists {
			continue
		}
		seen[clean] = struct{}{}
		dedup = append(dedup, clean)
	}
	sort.Strings(dedup)
	sum := sha256.Sum256([]byte(strings.Join(dedup, "\x00")))
	return dedup, hex.EncodeToString(sum[:16])
}

func buildGitHistoryGraph(ctx context.Context, gitBin, repoRoot, headSHA string, trackedPaths []string) *gitHistoryGraph {
	cleanPaths, pathsSig := normalizeTrackedPaths(trackedPaths)
	graph := &gitHistoryGraph{
		headSHA:     headSHA,
		pathsSig:    pathsSig,
		indexByHash: make(map[string]int),
		lastByFile:  make(map[string]int),
	}
	if gitBin == "" || repoRoot == "" {
		return graph
	}

	args := []string{"log", "--date-order", "--parents", "-c", "--format=COMMIT\t%H\t%P\t%at", "--name-only", "HEAD"}
	if len(cleanPaths) > 0 {
		totalChars := 0
		for _, p := range cleanPaths {
			totalChars += len(p) + 1
		}
		if totalChars <= maxGitPathspecChars {
			args = append(args, "--")
			args = append(args, cleanPaths...)
		} else {
			graph.pathsSig = "*"
		}
	} else {
		graph.pathsSig = "*"
	}

	out, err := runGitCommand(ctx, gitBin, repoRoot, args...)
	if err != nil {
		return graph
	}

	curIdx := -1
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "COMMIT\t") {
			parts := strings.Split(line, "\t")
			if len(parts) < 4 {
				curIdx = -1
				continue
			}
			sec, parseErr := strconv.ParseInt(strings.TrimSpace(parts[3]), 10, 64)
			if parseErr != nil {
				curIdx = -1
				continue
			}
			hash := strings.TrimSpace(parts[1])
			var parents []string
			if rawParents := strings.TrimSpace(parts[2]); rawParents != "" {
				parents = strings.Fields(rawParents)
			}
			node := gitCommitNode{
				hash:      hash,
				parents:   parents,
				timestamp: time.Unix(sec, 0).UTC(),
				files:     make(map[string]struct{}),
			}
			curIdx = len(graph.commits)
			graph.commits = append(graph.commits, node)
			graph.indexByHash[hash] = curIdx
			continue
		}
		if curIdx >= 0 {
			rel := filepath.ToSlash(line)
			graph.commits[curIdx].files[rel] = struct{}{}
			if _, exists := graph.lastByFile[rel]; !exists {
				graph.lastByFile[rel] = curIdx
			}
		}
	}
	return graph
}

func (g *gitHistoryGraph) lastCommitForFile(relPath string) (string, time.Time, bool) {
	if g == nil || relPath == "" {
		return "", time.Time{}, false
	}
	idx, ok := g.lastByFile[relPath]
	if !ok || idx < 0 || idx >= len(g.commits) {
		return "", time.Time{}, false
	}
	c := g.commits[idx]
	return c.hash, c.timestamp, true
}

func (g *gitHistoryGraph) lastCommitForAny(relPaths []string) (string, time.Time, bool) {
	if g == nil || len(relPaths) == 0 {
		return "", time.Time{}, false
	}
	bestIdx := -1
	var bestTime time.Time
	for _, p := range relPaths {
		idx, ok := g.lastByFile[p]
		if !ok {
			continue
		}
		ts := g.commits[idx].timestamp
		if bestIdx == -1 || ts.After(bestTime) || (ts.Equal(bestTime) && idx < bestIdx) {
			bestIdx = idx
			bestTime = ts
		}
	}
	if bestIdx < 0 {
		return "", time.Time{}, false
	}
	c := g.commits[bestIdx]
	return c.hash, c.timestamp, true
}

func (g *gitHistoryGraph) ancestorsOf(startHash string) map[string]struct{} {
	if g == nil || startHash == "" {
		return nil
	}
	startIdx, ok := g.indexByHash[startHash]
	if !ok {
		return map[string]struct{}{startHash: {}}
	}
	seen := make(map[string]struct{}, len(g.commits)-startIdx)
	stack := []string{startHash}
	for len(stack) > 0 {
		h := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, exists := seen[h]; exists {
			continue
		}
		seen[h] = struct{}{}
		if cIdx, found := g.indexByHash[h]; found {
			stack = append(stack, g.commits[cIdx].parents...)
		}
	}
	return seen
}

func (g *gitHistoryGraph) implCommitsSince(specHash string, useRevCutoff bool, cutoff time.Time, implFiles []string) (int, time.Time, []string) {
	if g == nil || len(implFiles) == 0 || len(g.commits) == 0 {
		return 0, time.Time{}, nil
	}

	var excluded map[string]struct{}
	if !useRevCutoff && specHash != "" {
		excluded = g.ancestorsOf(specHash)
	}

	seenFiles := make(map[string]struct{})
	var latest time.Time
	count := 0

	for i := range g.commits {
		c := &g.commits[i]
		if excluded != nil {
			if _, isAnc := excluded[c.hash]; isAnc {
				continue
			}
		} else if !cutoff.IsZero() && !c.timestamp.After(cutoff) {
			continue
		}

		touched := false
		for _, f := range implFiles {
			if _, hit := c.files[f]; hit {
				touched = true
				seenFiles[f] = struct{}{}
			}
		}
		if touched {
			count++
			if c.timestamp.After(latest) {
				latest = c.timestamp
			}
		}
	}

	if len(seenFiles) == 0 {
		return count, latest, nil
	}
	files := make([]string, 0, len(seenFiles))
	for f := range seenFiles {
		files = append(files, f)
	}
	sort.Strings(files)
	return count, latest, files
}

func detectSpecDriftWithGraph(
	repoRoot string,
	state gitRepoState,
	graph *gitHistoryGraph,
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

	if state.available && graph != nil {
		implFiles := uniqueImplFiles(impls)
		if len(implFiles) > 0 {
			specHash, specGitTime, hasSpecGit := graph.lastCommitForFile(specRel)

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
				commits, latestImplTime, driftedFiles = graph.implCommitsSince(specHash, false, time.Time{}, implFiles)
			case !effectiveSpecTime.IsZero():
				commits, latestImplTime, driftedFiles = graph.implCommitsSince("", true, effectiveSpecTime, implFiles)
			}

			res.ImplCommitsSinceSpec = commits
			if !latestImplTime.IsZero() {
				res.ImplLastUpdatedAt = latestImplTime.UTC().Format(time.RFC3339)
			} else if _, implTime, ok := graph.lastCommitForAny(implFiles); ok {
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

func cachedIndexSpecFiles(repoRoot, specsDir string) (map[string]string, string) {
	if strings.TrimSpace(specsDir) == "" {
		return map[string]string{}, ""
	}

	globalSpecIndexCache.mu.Lock()
	if globalSpecIndexCache.repoRoot == repoRoot &&
		globalSpecIndexCache.specsDir == specsDir &&
		globalSpecIndexCache.specFileByID != nil &&
		time.Since(globalSpecIndexCache.checkedAt) < 250*time.Millisecond {
		copied := make(map[string]string, len(globalSpecIndexCache.specFileByID))
		for k, v := range globalSpecIndexCache.specFileByID {
			copied[k] = v
		}
		sig := globalSpecIndexCache.signature
		globalSpecIndexCache.mu.Unlock()
		return copied, sig
	}
	globalSpecIndexCache.mu.Unlock()

	searchDir := specsDir
	if !filepath.IsAbs(searchDir) && strings.TrimSpace(repoRoot) != "" {
		searchDir = filepath.Join(repoRoot, searchDir)
	}

	var count int
	var totalBytes int64
	var maxMtime int64
	_ = filepath.WalkDir(searchDir, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		count++
		if st, sErr := d.Info(); sErr == nil {
			totalBytes += st.Size()
			if mt := st.ModTime().UnixNano(); mt > maxMtime {
				maxMtime = mt
			}
		}
		return nil
	})
	sig := fmt.Sprintf("%d:%d:%d", count, totalBytes, maxMtime)

	globalSpecIndexCache.mu.Lock()
	defer globalSpecIndexCache.mu.Unlock()
	if globalSpecIndexCache.repoRoot == repoRoot &&
		globalSpecIndexCache.specsDir == specsDir &&
		globalSpecIndexCache.signature == sig &&
		globalSpecIndexCache.specFileByID != nil {
		globalSpecIndexCache.checkedAt = time.Now()
		copied := make(map[string]string, len(globalSpecIndexCache.specFileByID))
		for k, v := range globalSpecIndexCache.specFileByID {
			copied[k] = v
		}
		return copied, sig
	}

	built := indexSpecFiles(repoRoot, specsDir)
	globalSpecIndexCache.repoRoot = repoRoot
	globalSpecIndexCache.specsDir = specsDir
	globalSpecIndexCache.signature = sig
	globalSpecIndexCache.checkedAt = time.Now()
	globalSpecIndexCache.specFileByID = make(map[string]string, len(built))
	for k, v := range built {
		globalSpecIndexCache.specFileByID[k] = v
	}
	return built, sig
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
