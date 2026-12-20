package verify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"demiurge/internal/db"
	"demiurge/internal/github"
)

// SpecSyncFile describes the synchronization state between SQLite and specs/*.md on disk.
type SpecSyncFile struct {
	Key         string `json:"key"`
	ItemType    string `json:"item_type"`
	Title       string `json:"title"`
	RelPath     string `json:"rel_path"`
	Status      string `json:"status"` // "added" | "modified" | "unchanged" | "disk_only"
	DiskContent string `json:"disk_content"`
	DBContent   string `json:"db_content"`
}

// SpecSyncSummary aggregates counts across all planned spec files.
type SpecSyncSummary struct {
	Added     int `json:"added"`
	Modified  int `json:"modified"`
	Unchanged int `json:"unchanged"`
	DiskOnly  int `json:"disk_only"`
}

// SpecsExportPlan is the dry-run diff preview between SQLite and the local specs directory.
type SpecsExportPlan struct {
	SpecsDir string          `json:"specs_dir"`
	Summary  SpecSyncSummary `json:"summary"`
	Files    []SpecSyncFile  `json:"files"`
}

// SpecsExportResult reports what was written to specs/*.md.
type SpecsExportResult struct {
	SpecsDir     string   `json:"specs_dir"`
	WrittenCount int      `json:"written_count"`
	WrittenFiles []string `json:"written_files"`
	SkippedCount int      `json:"skipped_count"`
}

// SpecsPRResult reports the result of committing exported specs and opening a GitHub Pull Request.
type SpecsPRResult struct {
	Mode         string   `json:"mode"` // "git" | "mock"
	WrittenFiles []string `json:"written_files"`
	Branch       string   `json:"branch"`
	BaseBranch   string   `json:"base_branch"`
	CommitSHA    string   `json:"commit_sha"`
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	PRTitle      string   `json:"pr_title"`
}

// RenderItemMarkdown renders a SQLite item into canonical YAML Frontmatter + Markdown bytes.
func RenderItemMarkdown(ctx context.Context, store *db.Store, it db.Item) ([]byte, error) {
	fm := SpecFrontmatter{
		Key:       it.Key,
		ItemType:  it.ItemType,
		Title:     it.Title,
		Component: it.Component,
		Priority:  it.Priority,
		Status:    it.Status,
	}
	links, err := store.ListLinksForItem(ctx, it.ID)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		if l.SourceID == it.ID {
			fm.Links = append(fm.Links, struct {
				Target string `yaml:"target"`
				Type   string `yaml:"type"`
			}{Target: l.TargetKey, Type: l.LinkType})
		}
	}
	sort.Slice(fm.Links, func(i, j int) bool {
		if fm.Links[i].Target != fm.Links[j].Target {
			return fm.Links[i].Target < fm.Links[j].Target
		}
		return fm.Links[i].Type < fm.Links[j].Type
	})

	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if encodeErr := enc.Encode(fm); encodeErr != nil {
		return nil, encodeErr
	}
	_ = enc.Close()
	buf.WriteString("---\n\n")
	body := strings.TrimSpace(strings.ReplaceAll(it.BodyMD, "\r\n", "\n"))
	if body != "" {
		buf.WriteString(body)
		buf.WriteString("\n")
	}
	return buf.Bytes(), nil
}

func normalizeLinks(links []struct {
	Target string `yaml:"target"`
	Type   string `yaml:"type"`
}) []string {
	out := make([]string, 0, len(links))
	for _, l := range links {
		lt := l.Type
		if lt == "" {
			lt = "derives_from"
		}
		out = append(out, l.Target+"|"+lt)
	}
	sort.Strings(out)
	return out
}

func specSemanticallyEqual(diskRaw, dbRaw []byte) bool {
	diskNorm := strings.ReplaceAll(string(diskRaw), "\r\n", "\n")
	dbNorm := strings.ReplaceAll(string(dbRaw), "\r\n", "\n")
	if diskNorm == dbNorm {
		return true
	}
	diskFM, diskBody, errA := ParseMarkdownSpec(diskRaw)
	dbFM, dbBody, errB := ParseMarkdownSpec(dbRaw)
	if errA != nil || errB != nil {
		return false
	}
	if diskFM.Key != dbFM.Key ||
		diskFM.ItemType != dbFM.ItemType ||
		diskFM.Title != dbFM.Title ||
		diskFM.Component != dbFM.Component ||
		diskFM.Priority != dbFM.Priority ||
		diskFM.Status != dbFM.Status ||
		strings.TrimSpace(diskBody) != strings.TrimSpace(dbBody) {
		return false
	}
	linksA := normalizeLinks(diskFM.Links)
	linksB := normalizeLinks(dbFM.Links)
	if len(linksA) != len(linksB) {
		return false
	}
	for i := range linksA {
		if linksA[i] != linksB[i] {
			return false
		}
	}
	return true
}

func validateSpecSegment(seg string) error {
	if seg == "" || strings.Contains(seg, "/") || strings.Contains(seg, "\\") || strings.Contains(seg, "..") {
		return fmt.Errorf("invalid spec path segment: %q", seg)
	}
	return nil
}

func isNonItemManagedSpecFile(relSlash, baseName string) bool {
	isRoot := !strings.Contains(relSlash, "/")
	if isRoot && (strings.EqualFold(baseName, "product.md") || strings.EqualFold(baseName, "glossary.md")) {
		return true
	}
	firstSeg := relSlash
	if slash := strings.IndexByte(relSlash, '/'); slash >= 0 {
		firstSeg = relSlash[:slash]
	}
	if strings.EqualFold(firstSeg, "discovery") || strings.EqualFold(firstSeg, "strategy") {
		return true
	}
	upperBase := strings.ToUpper(baseName)
	return isRoot && (strings.HasPrefix(upperBase, "INSIGHT-") || strings.HasPrefix(upperBase, "STRAT-")) //nolint:misspell
}

// @relation(SPEC-008)
// PlanSpecsExport computes the diff between SQLite items and specs/*.md files on disk without modifying files.
func PlanSpecsExport(ctx context.Context, store *db.Store, specsDir string) (SpecsExportPlan, error) {
	if strings.TrimSpace(specsDir) == "" {
		return SpecsExportPlan{}, errors.New("specs directory is not configured")
	}
	items, err := store.ListItems(ctx, "", "", "")
	if err != nil {
		return SpecsExportPlan{}, err
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].ItemType != items[j].ItemType {
			return items[i].ItemType < items[j].ItemType
		}
		return items[i].Key < items[j].Key
	})

	plan := SpecsExportPlan{
		SpecsDir: specsDir,
		Files:    make([]SpecSyncFile, 0, len(items)),
	}
	seenRel := make(map[string]struct{}, len(items))

	for _, it := range items {
		if segErr := validateSpecSegment(it.ItemType); segErr != nil {
			return SpecsExportPlan{}, segErr
		}
		if segErr := validateSpecSegment(it.Key); segErr != nil {
			return SpecsExportPlan{}, segErr
		}
		rendered, renderErr := RenderItemMarkdown(ctx, store, it)
		if renderErr != nil {
			return SpecsExportPlan{}, renderErr
		}
		relPath := filepath.ToSlash(filepath.Join(it.ItemType, it.Key+".md"))
		seenRel[relPath] = struct{}{}
		absPath := filepath.Join(specsDir, it.ItemType, it.Key+".md")

		diskRaw, readErr := os.ReadFile(absPath)
		switch {
		case errors.Is(readErr, os.ErrNotExist):
			plan.Summary.Added++
			plan.Files = append(plan.Files, SpecSyncFile{
				Key:         it.Key,
				ItemType:    it.ItemType,
				Title:       it.Title,
				RelPath:     relPath,
				Status:      "added",
				DiskContent: "",
				DBContent:   string(rendered),
			})
		case readErr != nil:
			return SpecsExportPlan{}, readErr
		default:
			diskNorm := strings.ReplaceAll(string(diskRaw), "\r\n", "\n")
			status := "modified"
			if specSemanticallyEqual(diskRaw, rendered) {
				status = "unchanged"
				plan.Summary.Unchanged++
			} else {
				plan.Summary.Modified++
			}
			plan.Files = append(plan.Files, SpecSyncFile{
				Key:         it.Key,
				ItemType:    it.ItemType,
				Title:       it.Title,
				RelPath:     relPath,
				Status:      status,
				DiskContent: diskNorm,
				DBContent:   string(rendered),
			})
		}
	}

	// Detect specs/*.md files present on disk that are not in SQLite (informational only).
	if st, statErr := os.Stat(specsDir); statErr == nil && st.IsDir() {
		walkErr := filepath.WalkDir(specsDir, func(path string, d fs.DirEntry, wErr error) error {
			if wErr != nil {
				return wErr
			}
			if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				return nil
			}
			rel, relErr := filepath.Rel(specsDir, path)
			if relErr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			if isNonItemManagedSpecFile(relSlash, d.Name()) {
				return nil
			}
			if _, ok := seenRel[relSlash]; ok {
				return nil
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			key := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			itemType := filepath.ToSlash(filepath.Dir(rel))
			title := key
			if fm, _, parseErr := ParseMarkdownSpec(raw); parseErr == nil {
				key = fm.Key
				itemType = fm.ItemType
				title = fm.Title
			}
			plan.Summary.DiskOnly++
			plan.Files = append(plan.Files, SpecSyncFile{
				Key:         key,
				ItemType:    itemType,
				Title:       title,
				RelPath:     relSlash,
				Status:      "disk_only",
				DiskContent: strings.ReplaceAll(string(raw), "\r\n", "\n"),
				DBContent:   "",
			})
			return nil
		})
		if walkErr != nil {
			return SpecsExportPlan{}, walkErr
		}
	}

	return plan, nil
}

// @relation(SPEC-008)
// ExportSpecs writes added or modified SQLite items to specsDir. If keys is non-empty, only matching keys are written.
func ExportSpecs(ctx context.Context, store *db.Store, specsDir string, keys []string) (SpecsExportResult, error) {
	plan, err := PlanSpecsExport(ctx, store, specsDir)
	if err != nil {
		return SpecsExportResult{}, err
	}

	keyFilter := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		trimmed := strings.TrimSpace(k)
		if trimmed != "" {
			keyFilter[trimmed] = struct{}{}
		}
	}

	res := SpecsExportResult{
		SpecsDir:     specsDir,
		WrittenFiles: make([]string, 0),
	}
	for _, f := range plan.Files {
		if f.Status == "disk_only" {
			continue
		}
		if len(keyFilter) > 0 {
			if _, ok := keyFilter[f.Key]; !ok {
				res.SkippedCount++
				continue
			}
		} else if f.Status == "unchanged" {
			res.SkippedCount++
			continue
		}

		outFile := filepath.Join(specsDir, filepath.FromSlash(f.RelPath))
		if mkErr := os.MkdirAll(filepath.Dir(outFile), 0o755); mkErr != nil {
			return res, mkErr
		}
		if writeErr := os.WriteFile(outFile, []byte(f.DBContent), 0o644); writeErr != nil {
			return res, writeErr
		}
		res.WrittenFiles = append(res.WrittenFiles, f.RelPath)
		res.WrittenCount++
	}
	return res, nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)), fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// CreateSpecsPRFromWorktree commits exported specs/*.md files in an isolated temporary git worktree,
// pushes the new branch to origin, and opens a Pull Request via GitHub API without disturbing repoRoot's working tree.
func CreateSpecsPRFromWorktree(
	ctx context.Context,
	repoRoot, specsDir string,
	writtenRelPaths []string,
	branchName, baseBranch, commitMsg, prTitle, prBody string,
	gh github.API,
	owner, repo string,
) (SpecsPRResult, error) {
	if len(writtenRelPaths) == 0 {
		return SpecsPRResult{}, errors.New("書き出し対象の仕様変更がありません")
	}
	if gh == nil {
		return SpecsPRResult{}, errors.New("GitHub API クライアントが未設定です")
	}
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
		return SpecsPRResult{}, errors.New("対象 GitHub リポジトリが未設定です")
	}

	absRepo, err := filepath.Abs(repoRoot)
	if err != nil {
		return SpecsPRResult{}, err
	}
	absSpecs, err := filepath.Abs(specsDir)
	if err != nil {
		return SpecsPRResult{}, err
	}
	relSpecsToRepo, err := filepath.Rel(absRepo, absSpecs)
	if err != nil || strings.HasPrefix(relSpecsToRepo, "..") {
		return SpecsPRResult{}, fmt.Errorf("specs ディレクトリ (%s) はリポジトリ (%s) 配下にある必要があります", absSpecs, absRepo)
	}

	if baseBranch == "" {
		baseBranch = "main"
	}

	wtDir, err := os.MkdirTemp("", "demi-specs-pr-*")
	if err != nil {
		return SpecsPRResult{}, err
	}
	defer func() {
		_, _ = runGit(context.Background(), absRepo, "worktree", "remove", "--force", wtDir)
		_ = os.RemoveAll(wtDir)
	}()

	// Prefer origin/<baseBranch> when available, fallback to local <baseBranch> or HEAD.
	startRef := "HEAD"
	if _, refErr := runGit(ctx, absRepo, "rev-parse", "--verify", "origin/"+baseBranch); refErr == nil {
		startRef = "origin/" + baseBranch
	} else if _, localErr := runGit(ctx, absRepo, "rev-parse", "--verify", baseBranch); localErr == nil {
		startRef = baseBranch
	}

	if _, wtErr := runGit(ctx, absRepo, "worktree", "add", "-B", branchName, wtDir, startRef); wtErr != nil {
		return SpecsPRResult{}, wtErr
	}

	stagePaths := make([]string, 0, len(writtenRelPaths))
	for _, rel := range writtenRelPaths {
		srcPath := filepath.Join(absSpecs, filepath.FromSlash(rel))
		dstRel := filepath.Join(relSpecsToRepo, filepath.FromSlash(rel))
		dstPath := filepath.Join(wtDir, dstRel)
		raw, readErr := os.ReadFile(srcPath)
		if readErr != nil {
			return SpecsPRResult{}, readErr
		}
		if mkErr := os.MkdirAll(filepath.Dir(dstPath), 0o755); mkErr != nil {
			return SpecsPRResult{}, mkErr
		}
		if writeErr := os.WriteFile(dstPath, raw, 0o644); writeErr != nil {
			return SpecsPRResult{}, writeErr
		}
		stagePaths = append(stagePaths, filepath.ToSlash(dstRel))
	}

	addArgs := append([]string{"add", "--"}, stagePaths...)
	if _, addErr := runGit(ctx, wtDir, addArgs...); addErr != nil {
		return SpecsPRResult{}, addErr
	}

	statusOut, statusErr := runGit(ctx, wtDir, "status", "--porcelain")
	if statusErr != nil {
		return SpecsPRResult{}, statusErr
	}
	if strings.TrimSpace(statusOut) == "" {
		return SpecsPRResult{}, errors.New("ベースブランチと比較して specs/*.md に差分がありません")
	}

	if _, commitErr := runGit(ctx, wtDir, "commit", "-m", commitMsg); commitErr != nil {
		return SpecsPRResult{}, commitErr
	}
	commitSHA, shaErr := runGit(ctx, wtDir, "rev-parse", "HEAD")
	if shaErr != nil {
		return SpecsPRResult{}, shaErr
	}
	if _, pushErr := runGit(ctx, wtDir, "push", "-u", "origin", branchName); pushErr != nil {
		return SpecsPRResult{}, pushErr
	}

	pr, prErr := gh.CreatePullRequest(ctx, owner, repo, prTitle, prBody, branchName, baseBranch)
	if prErr != nil {
		return SpecsPRResult{}, prErr
	}

	return SpecsPRResult{
		Mode:         "git",
		WrittenFiles: writtenRelPaths,
		Branch:       branchName,
		BaseBranch:   baseBranch,
		CommitSHA:    commitSHA,
		PRNumber:     pr.Number,
		PRURL:        pr.HTMLURL,
		PRTitle:      pr.Title,
	}, nil
}
