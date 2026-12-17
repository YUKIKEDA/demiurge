package verify

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"demiurge/internal/db"
)

// ProductCharterDiff summarizes pending or uncommitted differences for specs/product.md.
type ProductCharterDiff struct {
	SourceFile  string `json:"source_file"`
	HasChanges  bool   `json:"has_changes"`
	CurrentMD   string `json:"current_md"`
	ProposedMD  string `json:"proposed_md"`
	UnifiedDiff string `json:"unified_diff"`
	GitHeadDiff string `json:"git_head_diff,omitempty"`
}

// ValidateProductCharter enforces required structured fields on specs/product.md.
func ValidateProductCharter(ch *ProductCharter) error {
	ch.Name = strings.TrimSpace(ch.Name)
	ch.Tagline = strings.TrimSpace(ch.Tagline)
	ch.Version = strings.TrimSpace(ch.Version)
	ch.RepoURL = strings.TrimSpace(ch.RepoURL)
	ch.Purpose = strings.TrimSpace(ch.Purpose)
	ch.BodyMD = strings.TrimSpace(ch.BodyMD)

	if ch.Name == "" {
		return errors.New("product name is required")
	}
	if ch.Purpose == "" {
		return errors.New("product purpose is required")
	}
	cleanPersonas := make([]ProductPersona, 0, len(ch.Personas))
	for _, p := range ch.Personas {
		r := strings.TrimSpace(p.Role)
		g := strings.TrimSpace(p.Goal)
		if r == "" && g == "" {
			continue
		}
		if r == "" || g == "" {
			return errors.New("every persona must include both role and goal")
		}
		cleanPersonas = append(cleanPersonas, ProductPersona{Role: r, Goal: g})
	}
	if len(cleanPersonas) == 0 {
		return errors.New("at least one target persona (role + goal) is required")
	}
	ch.Personas = cleanPersonas

	cleanPrinciples := make([]string, 0, len(ch.Principles))
	for _, pr := range ch.Principles {
		if s := strings.TrimSpace(pr); s != "" {
			cleanPrinciples = append(cleanPrinciples, s)
		}
	}
	if len(cleanPrinciples) == 0 {
		return errors.New("at least one design principle is required")
	}
	ch.Principles = cleanPrinciples

	cleanNonGoals := make([]string, 0, len(ch.NonGoals))
	for _, ng := range ch.NonGoals {
		if s := strings.TrimSpace(ng); s != "" {
			cleanNonGoals = append(cleanNonGoals, s)
		}
	}
	if len(cleanNonGoals) == 0 {
		return errors.New("at least one non_goal is required")
	}
	ch.NonGoals = cleanNonGoals
	return nil
}

type productFrontmatter struct {
	Name       string           `yaml:"name"`
	Tagline    string           `yaml:"tagline,omitempty"`
	Version    string           `yaml:"version,omitempty"`
	RepoURL    string           `yaml:"repo_url,omitempty"`
	Purpose    string           `yaml:"purpose"`
	Personas   []ProductPersona `yaml:"personas"`
	Principles []string         `yaml:"principles"`
	NonGoals   []string         `yaml:"non_goals"`
}

// FormatProductCharterMarkdown serializes a ProductCharter to YAML Frontmatter + Markdown body.
func FormatProductCharterMarkdown(ch ProductCharter) (string, error) {
	if err := ValidateProductCharter(&ch); err != nil {
		return "", err
	}
	fm := productFrontmatter{
		Name:       ch.Name,
		Tagline:    ch.Tagline,
		Version:    ch.Version,
		RepoURL:    ch.RepoURL,
		Purpose:    ch.Purpose,
		Personas:   ch.Personas,
		Principles: ch.Principles,
		NonGoals:   ch.NonGoals,
	}
	raw, err := yaml.Marshal(fm)
	if err != nil {
		return "", fmt.Errorf("marshal product charter yaml: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.Write(raw)
	if !strings.HasSuffix(string(raw), "\n") {
		sb.WriteString("\n")
	}
	sb.WriteString("---\n")
	if ch.BodyMD != "" {
		sb.WriteString("\n")
		sb.WriteString(ch.BodyMD)
		sb.WriteString("\n")
	}
	return sb.String(), nil
}

// SaveProductCharter validates and writes specs/product.md atomically, returning the reloaded charter.
func SaveProductCharter(specsDir string, ch ProductCharter) (ProductCharter, error) {
	formatted, err := FormatProductCharterMarkdown(ch)
	if err != nil {
		return ProductCharter{}, err
	}
	if err := os.MkdirAll(specsDir, 0o755); err != nil {
		return ProductCharter{}, err
	}
	p := filepath.Join(specsDir, "product.md")
	if err := os.WriteFile(p, []byte(formatted), 0o644); err != nil {
		return ProductCharter{}, err
	}
	return LoadProductCharter(specsDir)
}

// DiffProductCharter compares current specs/product.md against a proposed charter (or git HEAD when proposed == nil).
func DiffProductCharter(specsDir string, proposed *ProductCharter) (ProductCharterDiff, error) {
	p := filepath.Join(specsDir, "product.md")
	currentRaw, err := os.ReadFile(p)
	currentMD := ""
	if err == nil {
		currentMD = strings.ReplaceAll(string(currentRaw), "\r\n", "\n")
	} else if !os.IsNotExist(err) {
		return ProductCharterDiff{}, err
	}

	proposedMD := currentMD
	if proposed != nil {
		formatted, fmtErr := FormatProductCharterMarkdown(*proposed)
		if fmtErr != nil {
			return ProductCharterDiff{}, fmtErr
		}
		proposedMD = formatted
	}

	gitHeadDiff := ""
	if headDiff, ok := runGitDiffForFile(specsDir, "product.md"); ok {
		gitHeadDiff = headDiff
	}

	hasChanges := currentMD != proposedMD
	if proposed == nil && gitHeadDiff != "" {
		hasChanges = true
	}

	return ProductCharterDiff{
		SourceFile:  filepath.ToSlash(p),
		HasChanges:  hasChanges,
		CurrentMD:   currentMD,
		ProposedMD:  proposedMD,
		UnifiedDiff: buildLineDiff("a/specs/product.md", "b/specs/product.md", currentMD, proposedMD),
		GitHeadDiff: gitHeadDiff,
	}, nil
}

func runGitDiffForFile(specsDir, relName string) (string, bool) {
	absSpecs, err := filepath.Abs(specsDir)
	if err != nil {
		return "", false
	}
	target := filepath.Join(absSpecs, relName)
	cmd := exec.Command("git", "-C", absSpecs, "diff", "HEAD", "--", target)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

func buildLineDiff(aLabel, bLabel, aText, bText string) string {
	if aText == bText {
		return ""
	}
	aLines := strings.Split(strings.TrimSuffix(aText, "\n"), "\n")
	bLines := strings.Split(strings.TrimSuffix(bText, "\n"), "\n")
	if aText == "" {
		aLines = nil
	}
	if bText == "" {
		bLines = nil
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", aLabel, bLabel)

	// Simple prefix/suffix trimming + hunk output for clean readable diffs.
	prefix := 0
	for prefix < len(aLines) && prefix < len(bLines) && aLines[prefix] == bLines[prefix] {
		prefix++
	}
	aEnd := len(aLines)
	bEnd := len(bLines)
	for aEnd > prefix && bEnd > prefix && aLines[aEnd-1] == bLines[bEnd-1] {
		aEnd--
		bEnd--
	}

	fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n", prefix+1, aEnd-prefix, prefix+1, bEnd-prefix)
	for i := prefix; i < aEnd; i++ {
		sb.WriteString("-" + aLines[i] + "\n")
	}
	for i := prefix; i < bEnd; i++ {
		sb.WriteString("+" + bLines[i] + "\n")
	}
	return strings.TrimSpace(sb.String())
}

// StrategySyncDiffEntry represents a GitOps comparison entry between SQLite and specs/strategy/*.md.
type StrategySyncDiffEntry struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"` // in_sync | only_in_db | only_in_git | modified
	File   string `json:"file,omitempty"`
}

type strategyFrontmatter struct {
	Key           string   `yaml:"key"`
	Title         string   `yaml:"title"`
	TargetPersona string   `yaml:"target_persona"`
	KPIName       string   `yaml:"kpi_name"`
	KPITarget     string   `yaml:"kpi_target"`
	KPICurrent    string   `yaml:"kpi_current,omitempty"`
	KPIUnit       string   `yaml:"kpi_unit,omitempty"`
	PriorityScore int      `yaml:"priority_score"`
	Timeframe     string   `yaml:"timeframe,omitempty"`
	Status        string   `yaml:"status"`
	LinkedStories []string `yaml:"linked_stories,omitempty"`
}

// ParseStrategyMarkdown parses a specs/strategy/<KEY>.md file into a db.StrategyTheme.
func ParseStrategyMarkdown(raw []byte) (db.StrategyTheme, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return db.StrategyTheme{}, errors.New("missing YAML frontmatter")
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
		return db.StrategyTheme{}, errors.New("unterminated YAML frontmatter")
	}

	var fm strategyFrontmatter
	if err := yaml.Unmarshal([]byte(fmRaw), &fm); err != nil {
		return db.StrategyTheme{}, fmt.Errorf("parse strategy yaml: %w", err)
	}
	if strings.TrimSpace(fm.Key) == "" {
		return db.StrategyTheme{}, errors.New("strategy key is required")
	}
	stories := make([]string, 0, len(fm.LinkedStories))
	for _, s := range fm.LinkedStories {
		if k := strings.ToUpper(strings.TrimSpace(s)); k != "" {
			stories = append(stories, k)
		}
	}
	sort.Strings(stories)

	return db.StrategyTheme{
		Key:           strings.ToUpper(strings.TrimSpace(fm.Key)),
		Title:         strings.TrimSpace(fm.Title),
		Objective:     body,
		TargetPersona: strings.TrimSpace(fm.TargetPersona),
		KPIName:       strings.TrimSpace(fm.KPIName),
		KPITarget:     strings.TrimSpace(fm.KPITarget),
		KPICurrent:    strings.TrimSpace(fm.KPICurrent),
		KPIUnit:       strings.TrimSpace(fm.KPIUnit),
		PriorityScore: fm.PriorityScore,
		Timeframe:     strings.TrimSpace(fm.Timeframe),
		Status:        strings.ToLower(strings.TrimSpace(fm.Status)),
		LinkedStories: stories,
		CreatedBy:     "gitops",
	}, nil
}

// FormatStrategyMarkdown serializes a db.StrategyTheme to YAML Frontmatter + Markdown body.
func FormatStrategyMarkdown(th db.StrategyTheme) (string, error) {
	stories := append([]string(nil), th.LinkedStories...)
	sort.Strings(stories)
	fm := strategyFrontmatter{
		Key:           strings.ToUpper(strings.TrimSpace(th.Key)),
		Title:         strings.TrimSpace(th.Title),
		TargetPersona: strings.TrimSpace(th.TargetPersona),
		KPIName:       strings.TrimSpace(th.KPIName),
		KPITarget:     strings.TrimSpace(th.KPITarget),
		KPICurrent:    strings.TrimSpace(th.KPICurrent),
		KPIUnit:       strings.TrimSpace(th.KPIUnit),
		PriorityScore: th.PriorityScore,
		Timeframe:     strings.TrimSpace(th.Timeframe),
		Status:        strings.ToLower(strings.TrimSpace(th.Status)),
		LinkedStories: stories,
	}
	raw, err := yaml.Marshal(fm)
	if err != nil {
		return "", fmt.Errorf("marshal strategy yaml: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.Write(raw)
	if !strings.HasSuffix(string(raw), "\n") {
		sb.WriteString("\n")
	}
	sb.WriteString("---\n")
	if obj := strings.TrimSpace(th.Objective); obj != "" {
		sb.WriteString("\n")
		sb.WriteString(obj)
		sb.WriteString("\n")
	}
	return sb.String(), nil
}

func loadStrategyDir(specsDir string) (map[string]db.StrategyTheme, error) {
	dir := filepath.Join(specsDir, "strategy")
	entries, err := os.ReadDir(dir)
	out := make(map[string]db.StrategyTheme)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".md") {
			continue
		}
		p := filepath.Join(dir, ent.Name())
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		th, err := ParseStrategyMarkdown(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		out[th.Key] = th
	}
	return out, nil
}

// SyncStrategyFromDir imports specs/strategy/*.md into SQLite idempotently.
func SyncStrategyFromDir(ctx context.Context, store *db.Store, specsDir string) (int, error) {
	if strings.TrimSpace(specsDir) == "" {
		return 0, nil
	}
	files, err := loadStrategyDir(specsDir)
	if err != nil {
		return 0, err
	}
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	count := 0
	for _, k := range keys {
		if _, err := store.UpsertStrategyTheme(ctx, files[k], true); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// ExportStrategyToDir writes all SQLite strategy themes to specs/strategy/<KEY>.md.
func ExportStrategyToDir(ctx context.Context, store *db.Store, specsDir string) (int, error) {
	if strings.TrimSpace(specsDir) == "" {
		return 0, errors.New("specsDir is empty")
	}
	dir := filepath.Join(specsDir, "strategy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	themes, err := store.ListStrategyThemes(ctx, "all")
	if err != nil {
		return 0, err
	}
	count := 0
	for _, th := range themes {
		md, err := FormatStrategyMarkdown(th)
		if err != nil {
			return count, err
		}
		p := filepath.Join(dir, th.Key+".md")
		if err := os.WriteFile(p, []byte(md), 0o644); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func strategyEqual(a, b db.StrategyTheme) bool {
	if a.Key != b.Key ||
		strings.TrimSpace(a.Title) != strings.TrimSpace(b.Title) ||
		strings.TrimSpace(a.Objective) != strings.TrimSpace(b.Objective) ||
		strings.TrimSpace(a.TargetPersona) != strings.TrimSpace(b.TargetPersona) ||
		strings.TrimSpace(a.KPIName) != strings.TrimSpace(b.KPIName) ||
		strings.TrimSpace(a.KPITarget) != strings.TrimSpace(b.KPITarget) ||
		strings.TrimSpace(a.KPICurrent) != strings.TrimSpace(b.KPICurrent) ||
		strings.TrimSpace(a.KPIUnit) != strings.TrimSpace(b.KPIUnit) ||
		a.PriorityScore != b.PriorityScore ||
		strings.TrimSpace(a.Timeframe) != strings.TrimSpace(b.Timeframe) ||
		!strings.EqualFold(strings.TrimSpace(a.Status), strings.TrimSpace(b.Status)) {
		return false
	}
	as := append([]string(nil), a.LinkedStories...)
	bs := append([]string(nil), b.LinkedStories...)
	sort.Strings(as)
	sort.Strings(bs)
	if len(as) != len(bs) {
		return false
	}
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

// DiffStrategyWithDir compares SQLite strategy themes against specs/strategy/*.md.
func DiffStrategyWithDir(ctx context.Context, store *db.Store, specsDir string) ([]StrategySyncDiffEntry, error) {
	dbThemes, err := store.ListStrategyThemes(ctx, "all")
	if err != nil {
		return nil, err
	}
	gitThemes, err := loadStrategyDir(specsDir)
	if err != nil {
		return nil, err
	}

	dbMap := make(map[string]db.StrategyTheme, len(dbThemes))
	keySet := make(map[string]struct{}, len(dbThemes)+len(gitThemes))
	for _, t := range dbThemes {
		dbMap[t.Key] = t
		keySet[t.Key] = struct{}{}
	}
	for k := range gitThemes {
		keySet[k] = struct{}{}
	}

	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]StrategySyncDiffEntry, 0, len(keys))
	for _, k := range keys {
		dt, inDB := dbMap[k]
		gt, inGit := gitThemes[k]
		fileRel := filepath.ToSlash(filepath.Join("specs", "strategy", k+".md"))
		switch {
		case inDB && !inGit:
			out = append(out, StrategySyncDiffEntry{Key: k, Title: dt.Title, Status: "only_in_db", File: fileRel})
		case !inDB && inGit:
			out = append(out, StrategySyncDiffEntry{Key: k, Title: gt.Title, Status: "only_in_git", File: fileRel})
		case !strategyEqual(dt, gt):
			out = append(out, StrategySyncDiffEntry{Key: k, Title: dt.Title, Status: "modified", File: fileRel})
		default:
			out = append(out, StrategySyncDiffEntry{Key: k, Title: dt.Title, Status: "in_sync", File: fileRel})
		}
	}
	return out, nil
}

// StrategyProgress aggregates downstream STORY -> REQ -> SPEC -> EARS / Impl / Test metrics for a theme.
type StrategyProgress struct {
	StoryCount          int      `json:"story_count"`
	ReqCount            int      `json:"req_count"`
	SpecCount           int      `json:"spec_count"`
	EARSCompliantCount  int      `json:"ears_compliant_count"`
	EARSCompliancePct   float64  `json:"ears_compliance_pct"`
	ImplEvidencedCount  int      `json:"impl_evidenced_count"`
	ImplCoveragePct     float64  `json:"impl_coverage_pct"`
	TestsPassed         int      `json:"tests_passed"`
	TestsTotal          int      `json:"tests_total"`
	TestPassPct         float64  `json:"test_pass_pct"`
	VerifiedSpecCount   int      `json:"verified_spec_count"`
	OverallReadinessPct float64  `json:"overall_readiness_pct"`
	HasStoryGap         bool     `json:"has_story_gap"`
	DownstreamReqs      []string `json:"downstream_reqs"`
	DownstreamSpecs     []string `json:"downstream_specs"`
}

// StrategyThemeWithProgress pairs a StrategyTheme with its live downstream assurance rollup.
type StrategyThemeWithProgress struct {
	db.StrategyTheme
	Progress StrategyProgress `json:"progress"`
}

func roundPct(num, den int) float64 {
	if den <= 0 {
		return 0
	}
	return math.Round((float64(num)/float64(den))*1000) / 10
}

// ComputeStrategyProgress aggregates downstream REQ/SPEC EARS & live test assurance per strategy theme.
func ComputeStrategyProgress(
	ctx context.Context,
	store *db.Store,
	themes []db.StrategyTheme,
	report AssuranceReport,
) ([]StrategyThemeWithProgress, error) {
	items, err := store.ListItems(ctx, "", "", "")
	if err != nil {
		return nil, err
	}
	byID := make(map[string]db.Item, len(items))
	byKey := make(map[string]db.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
		byKey[it.Key] = it
	}

	// Build parent -> child derives_from adjacency using item keys.
	// In Demiurge: child derives_from parent (source_id -> target_id).
	reqsByStory := make(map[string][]string)
	specsByParent := make(map[string][]string)
	for _, it := range items {
		if it.ItemType != "req" && it.ItemType != "spec" {
			continue
		}
		links, lErr := store.ListLinksForItem(ctx, it.ID)
		if lErr != nil {
			return nil, lErr
		}
		for _, lk := range links {
			if lk.LinkType != "derives_from" || lk.SourceID != it.ID {
				continue
			}
			parent, ok := byID[lk.TargetID]
			if !ok {
				continue
			}
			if it.ItemType == "req" && parent.ItemType == "story" {
				reqsByStory[parent.Key] = append(reqsByStory[parent.Key], it.Key)
			} else if it.ItemType == "spec" && (parent.ItemType == "req" || parent.ItemType == "story") {
				specsByParent[parent.Key] = append(specsByParent[parent.Key], it.Key)
			}
		}
	}

	specMap := make(map[string]SpecAssurance)
	for _, rq := range report.Requirements {
		for _, sp := range rq.Specs {
			specMap[sp.Spec.Key] = sp
		}
	}
	for _, rq := range report.DirectRequirements {
		for _, sp := range rq.Specs {
			specMap[sp.Spec.Key] = sp
		}
	}
	for _, st := range report.Stories {
		for _, rq := range st.Requirements {
			for _, sp := range rq.Specs {
				specMap[sp.Spec.Key] = sp
			}
		}
	}
	for _, sp := range report.UnlinkedSpecs {
		specMap[sp.Spec.Key] = sp
	}

	out := make([]StrategyThemeWithProgress, 0, len(themes))
	for _, th := range themes {
		reqSet := make(map[string]struct{})
		specSet := make(map[string]struct{})

		for _, storyKey := range th.LinkedStories {
			for _, rk := range reqsByStory[storyKey] {
				reqSet[rk] = struct{}{}
				for _, sk := range specsByParent[rk] {
					specSet[sk] = struct{}{}
				}
			}
			for _, sk := range specsByParent[storyKey] {
				specSet[sk] = struct{}{}
			}
		}

		downstreamReqs := make([]string, 0, len(reqSet))
		for rk := range reqSet {
			downstreamReqs = append(downstreamReqs, rk)
		}
		sort.Strings(downstreamReqs)

		downstreamSpecs := make([]string, 0, len(specSet))
		for sk := range specSet {
			downstreamSpecs = append(downstreamSpecs, sk)
		}
		sort.Strings(downstreamSpecs)

		var earsOK, implOK, verifiedOK, testsPassed, testsTotal int
		for _, sk := range downstreamSpecs {
			sp, ok := specMap[sk]
			if !ok {
				continue
			}
			if sp.EARS.Valid {
				earsOK++
			}
			if len(sp.Implementations) > 0 {
				implOK++
			}
			if sp.AssuranceStatus == "verified" {
				verifiedOK++
			}
			for _, tr := range sp.Tests {
				testsTotal++
				if tr.Status == "pass" {
					testsPassed++
				}
			}
		}

		prog := StrategyProgress{
			StoryCount:          len(th.LinkedStories),
			ReqCount:            len(downstreamReqs),
			SpecCount:           len(downstreamSpecs),
			EARSCompliantCount:  earsOK,
			EARSCompliancePct:   roundPct(earsOK, len(downstreamSpecs)),
			ImplEvidencedCount:  implOK,
			ImplCoveragePct:     roundPct(implOK, len(downstreamSpecs)),
			TestsPassed:         testsPassed,
			TestsTotal:          testsTotal,
			TestPassPct:         roundPct(testsPassed, testsTotal),
			VerifiedSpecCount:   verifiedOK,
			OverallReadinessPct: roundPct(verifiedOK, len(downstreamSpecs)),
			HasStoryGap:         len(th.LinkedStories) == 0 && th.Status == "active",
			DownstreamReqs:      downstreamReqs,
			DownstreamSpecs:     downstreamSpecs,
		}
		out = append(out, StrategyThemeWithProgress{
			StrategyTheme: th,
			Progress:      prog,
		})
	}
	return out, nil
}
