package verify

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"demiurge/internal/db"
)

type discoveryFrontmatter struct {
	Key            string   `yaml:"key"`
	Title          string   `yaml:"title"`
	SourceType     string   `yaml:"source_type"`
	InsightKind    string   `yaml:"insight_kind"`
	TargetPersona  string   `yaml:"target_persona"`
	EvidenceSource string   `yaml:"evidence_source"`
	CompetitorName string   `yaml:"competitor_name,omitempty"`
	Severity       int      `yaml:"severity"`
	Status         string   `yaml:"status"`
	LinkedStories  []string `yaml:"linked_stories,omitempty"`
}

// DiscoverySyncDiffItem represents a single GitOps sync comparison entry between DB and specs/discovery/*.md.
type DiscoverySyncDiffItem struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	File      string `json:"file"`
	SyncState string `json:"sync_state"` // in_sync | only_in_db | only_in_git | modified
	Details   string `json:"details,omitempty"`
}

// DiscoverySyncDiffReport summarizes bidirectional GitOps status for specs/discovery/*.md.
type DiscoverySyncDiffReport struct {
	DiscoveryDir string                  `json:"discovery_dir"`
	Items        []DiscoverySyncDiffItem `json:"items"`
	InSyncCount  int                     `json:"in_sync_count"`
	DirtyCount   int                     `json:"dirty_count"`
}

// ParseDiscoveryMarkdown parses a YAML Frontmatter + Markdown file under specs/discovery/.
func ParseDiscoveryMarkdown(raw []byte) (db.DiscoveryInsight, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return db.DiscoveryInsight{}, fmt.Errorf("missing YAML frontmatter")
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
		return db.DiscoveryInsight{}, fmt.Errorf("unterminated YAML frontmatter")
	}

	var fm discoveryFrontmatter
	if err := yaml.Unmarshal([]byte(fmRaw), &fm); err != nil {
		return db.DiscoveryInsight{}, fmt.Errorf("yaml unmarshal: %w", err)
	}
	key := strings.ToUpper(strings.TrimSpace(fm.Key))
	if key == "" {
		return db.DiscoveryInsight{}, fmt.Errorf("frontmatter key is required")
	}
	if strings.TrimSpace(fm.TargetPersona) == "" {
		return db.DiscoveryInsight{}, fmt.Errorf("%s: target_persona is required", key)
	}
	if strings.TrimSpace(fm.EvidenceSource) == "" {
		return db.DiscoveryInsight{}, fmt.Errorf("%s: evidence_source is required", key)
	}
	return db.DiscoveryInsight{
		Key:            key,
		Title:          strings.TrimSpace(fm.Title),
		SourceType:     strings.TrimSpace(fm.SourceType),
		InsightKind:    strings.TrimSpace(fm.InsightKind),
		TargetPersona:  strings.TrimSpace(fm.TargetPersona),
		EvidenceSource: strings.TrimSpace(fm.EvidenceSource),
		CompetitorName: strings.TrimSpace(fm.CompetitorName),
		Severity:       fm.Severity,
		Status:         strings.TrimSpace(fm.Status),
		SummaryMD:      body,
		LinkedStories:  fm.LinkedStories,
	}, nil
}

// FormatDiscoveryMarkdown serializes a DiscoveryInsight into YAML Frontmatter + Markdown.
func FormatDiscoveryMarkdown(in db.DiscoveryInsight) (string, error) {
	fm := discoveryFrontmatter{
		Key:            in.Key,
		Title:          in.Title,
		SourceType:     in.SourceType,
		InsightKind:    in.InsightKind,
		TargetPersona:  in.TargetPersona,
		EvidenceSource: in.EvidenceSource,
		CompetitorName: in.CompetitorName,
		Severity:       in.Severity,
		Status:         in.Status,
		LinkedStories:  in.LinkedStories,
	}
	fmBytes, err := yaml.Marshal(fm)
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(in.SummaryMD)
	if body == "" {
		return fmt.Sprintf("---\n%s---\n", string(fmBytes)), nil
	}
	return fmt.Sprintf("---\n%s---\n\n%s\n", string(fmBytes), body), nil
}

// SyncDiscoveryFromDir imports specs/discovery/*.md idempotently into SQLite and links existing STORY items.
func SyncDiscoveryFromDir(ctx context.Context, store *db.Store, specsDir string) (int, error) {
	if store == nil || strings.TrimSpace(specsDir) == "" {
		return 0, nil
	}
	discDir := filepath.Join(specsDir, "discovery")
	entries, err := os.ReadDir(discDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	imported := 0
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".md") {
			continue
		}
		fullPath := filepath.Join(discDir, ent.Name())
		raw, readErr := os.ReadFile(fullPath)
		if readErr != nil {
			return imported, readErr
		}
		ins, parseErr := ParseDiscoveryMarkdown(raw)
		if parseErr != nil {
			return imported, fmt.Errorf("%s: %w", fullPath, parseErr)
		}
		ins.CreatedBy = "git_sync"
		if _, getErr := store.GetDiscoveryInsightByKey(ctx, ins.Key); getErr == nil {
			if _, updErr := store.UpdateDiscoveryInsight(ctx, ins); updErr != nil {
				return imported, updErr
			}
		} else {
			if _, crtErr := store.CreateDiscoveryInsight(ctx, ins); crtErr != nil {
				return imported, crtErr
			}
			imported++
		}
		for _, sk := range ins.LinkedStories {
			_ = store.LinkInsightStory(ctx, ins.Key, sk, "git_sync")
		}
	}
	return imported, nil
}

// ExportDiscoveryToDir writes all discovery insights from SQLite to specs/discovery/{KEY}.md.
func ExportDiscoveryToDir(ctx context.Context, store *db.Store, specsDir string) (int, error) {
	if store == nil || strings.TrimSpace(specsDir) == "" {
		return 0, nil
	}
	items, err := store.ListDiscoveryInsights(ctx, "all", "")
	if err != nil {
		return 0, err
	}
	discDir := filepath.Join(specsDir, "discovery")
	if err := os.MkdirAll(discDir, 0o755); err != nil {
		return 0, err
	}
	count := 0
	for _, it := range items {
		md, fmtErr := FormatDiscoveryMarkdown(it)
		if fmtErr != nil {
			return count, fmtErr
		}
		outPath := filepath.Join(discDir, it.Key+".md")
		if writeErr := os.WriteFile(outPath, []byte(md), 0o600); writeErr != nil {
			return count, writeErr
		}
		count++
	}
	return count, nil
}

// DiffDiscoveryWithDir compares SQLite discovery insights against specs/discovery/*.md.
func DiffDiscoveryWithDir(ctx context.Context, store *db.Store, specsDir string) (DiscoverySyncDiffReport, error) {
	discDir := filepath.Join(specsDir, "discovery")
	rep := DiscoverySyncDiffReport{
		DiscoveryDir: filepath.ToSlash(discDir),
		Items:        []DiscoverySyncDiffItem{},
	}

	dbItems, err := store.ListDiscoveryInsights(ctx, "all", "")
	if err != nil {
		return rep, err
	}
	dbMap := make(map[string]db.DiscoveryInsight, len(dbItems))
	for _, it := range dbItems {
		dbMap[it.Key] = it
	}

	gitMap := make(map[string]db.DiscoveryInsight)
	gitFiles := make(map[string]string)
	if entries, readErr := os.ReadDir(discDir); readErr == nil {
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".md") {
				continue
			}
			fullPath := filepath.Join(discDir, ent.Name())
			raw, err := os.ReadFile(fullPath)
			if err != nil {
				continue
			}
			parsed, err := ParseDiscoveryMarkdown(raw)
			if err != nil {
				continue
			}
			gitMap[parsed.Key] = parsed
			gitFiles[parsed.Key] = filepath.ToSlash(filepath.Join("specs", "discovery", ent.Name()))
		}
	}

	keySet := make(map[string]struct{})
	for k := range dbMap {
		keySet[k] = struct{}{}
	}
	for k := range gitMap {
		keySet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		dbIt, inDB := dbMap[k]
		gitIt, inGit := gitMap[k]
		fileRel := gitFiles[k]
		if fileRel == "" {
			fileRel = fmt.Sprintf("specs/discovery/%s.md", k)
		}
		switch {
		case inDB && !inGit:
			rep.Items = append(rep.Items, DiscoverySyncDiffItem{
				Key: k, Title: dbIt.Title, File: fileRel, SyncState: "only_in_db",
				Details: "SQLite にのみ存在します（GitOps エクスポート対象）",
			})
			rep.DirtyCount++
		case !inDB && inGit:
			rep.Items = append(rep.Items, DiscoverySyncDiffItem{
				Key: k, Title: gitIt.Title, File: fileRel, SyncState: "only_in_git",
				Details: "specs/discovery にのみ存在します（インポート対象）",
			})
			rep.DirtyCount++
		default:
			if discoveryContentEqual(dbIt, gitIt) {
				rep.Items = append(rep.Items, DiscoverySyncDiffItem{
					Key: k, Title: dbIt.Title, File: fileRel, SyncState: "in_sync",
				})
				rep.InSyncCount++
			} else {
				rep.Items = append(rep.Items, DiscoverySyncDiffItem{
					Key: k, Title: dbIt.Title, File: fileRel, SyncState: "modified",
					Details: "SQLite と specs/discovery Markdown の内容が異なります",
				})
				rep.DirtyCount++
			}
		}
	}
	return rep, nil
}

func discoveryContentEqual(a, b db.DiscoveryInsight) bool {
	if a.Title != b.Title ||
		a.SourceType != b.SourceType ||
		a.InsightKind != b.InsightKind ||
		a.TargetPersona != b.TargetPersona ||
		a.EvidenceSource != b.EvidenceSource ||
		a.CompetitorName != b.CompetitorName ||
		a.Severity != b.Severity ||
		a.Status != b.Status ||
		strings.TrimSpace(a.SummaryMD) != strings.TrimSpace(b.SummaryMD) {
		return false
	}
	if len(a.LinkedStories) != len(b.LinkedStories) {
		return false
	}
	for i := range a.LinkedStories {
		if a.LinkedStories[i] != b.LinkedStories[i] {
			return false
		}
	}
	return true
}
