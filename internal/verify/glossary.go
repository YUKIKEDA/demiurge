package verify

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// GlossaryTerm defines a single canonical UI term in specs/glossary.md.
type GlossaryTerm struct {
	ID         string   `yaml:"id" json:"id"`
	Preferred  string   `yaml:"preferred" json:"preferred"`
	Deprecated []string `yaml:"deprecated" json:"deprecated"`
	Category   string   `yaml:"category" json:"category"`
	Help       string   `yaml:"help" json:"help"`
}

// Glossary represents the ubiquitous language dictionary loaded from specs/glossary.md.
type Glossary struct {
	Version          string         `yaml:"version" json:"version"`
	Locale           string         `yaml:"locale" json:"locale"`
	SpecKey          string         `yaml:"spec_key" json:"spec_key"`
	IdentifierRule   string         `yaml:"identifier_rule" json:"identifier_rule"`
	Terms            []GlossaryTerm `yaml:"terms" json:"terms"`
	ForbiddenUITerms []string       `yaml:"forbidden_ui_terms" json:"forbidden_ui_terms"`
	SourceFile       string         `yaml:"-" json:"source_file"`
	BodyMD           string         `yaml:"-" json:"body_md"`
}

// GlossaryViolation describes a forbidden or missing ubiquitous language term found in UI sources.
type GlossaryViolation struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Term    string `json:"term"`
	Message string `json:"message"`
}

// @relation(SPEC-011)
// LoadGlossary parses specs/glossary.md (YAML Frontmatter + Markdown body).
func LoadGlossary(specsDir string) (Glossary, error) {
	p := filepath.Join(specsDir, "glossary.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		return Glossary{}, fmt.Errorf("read %s: %w", p, err)
	}

	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return Glossary{}, fmt.Errorf("%s: missing YAML frontmatter", p)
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
		return Glossary{}, fmt.Errorf("%s: unterminated YAML frontmatter", p)
	}

	var g Glossary
	if err := yaml.Unmarshal([]byte(fmRaw), &g); err != nil {
		return Glossary{}, fmt.Errorf("parse %s: %w", p, err)
	}
	if len(g.Terms) == 0 {
		return Glossary{}, fmt.Errorf("%s: glossary requires at least one term", p)
	}
	g.SourceFile = filepath.ToSlash(p)
	g.BodyMD = body
	return g, nil
}

// @relation(SPEC-011)
// CheckGlossaryCompliance scans frontend UI sources against specs/glossary.md and reports
// any forbidden legacy terminology or missing canonical UI labels.
func CheckGlossaryCompliance(repoRoot, specsDir string) ([]GlossaryViolation, error) {
	glossary, err := LoadGlossary(specsDir)
	if err != nil {
		return nil, err
	}

	frontendSrc := filepath.Join(repoRoot, "frontend", "src")
	if _, statErr := os.Stat(frontendSrc); statErr != nil {
		if os.IsNotExist(statErr) {
			return nil, nil
		}
		return nil, statErr
	}

	forbidden := make([]string, 0, len(glossary.ForbiddenUITerms))
	seenForbidden := make(map[string]struct{})
	for _, t := range glossary.ForbiddenUITerms {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" {
			continue
		}
		if _, ok := seenForbidden[trimmed]; !ok {
			seenForbidden[trimmed] = struct{}{}
			forbidden = append(forbidden, trimmed)
		}
	}
	for _, term := range glossary.Terms {
		for _, dep := range term.Deprecated {
			trimmed := strings.TrimSpace(dep)
			if trimmed == "" {
				continue
			}
			if _, ok := seenForbidden[trimmed]; !ok {
				seenForbidden[trimmed] = struct{}{}
				forbidden = append(forbidden, trimmed)
			}
		}
	}
	sort.Strings(forbidden)

	var violations []GlossaryViolation
	err = filepath.WalkDir(frontendSrc, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		lower := strings.ToLower(d.Name())
		if !strings.HasSuffix(lower, ".svelte") && !strings.HasSuffix(lower, ".ts") {
			return nil
		}
		if strings.HasSuffix(lower, ".test.ts") || strings.HasSuffix(lower, ".spec.ts") {
			return nil
		}

		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		rel, _ := filepath.Rel(repoRoot, path)
		rel = filepath.ToSlash(rel)

		lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		inBlockComment := false
		for idx, line := range lines {
			trimmed := strings.TrimSpace(line)
			if inBlockComment {
				if strings.Contains(trimmed, "*/") {
					inBlockComment = false
				}
				continue
			}
			if strings.HasPrefix(trimmed, "/*") {
				if !strings.Contains(trimmed, "*/") {
					inBlockComment = true
				}
				continue
			}
			if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "<!--") || strings.HasPrefix(trimmed, "*") {
				continue
			}
			// Normalize HTML entities such as &amp; so "Product &amp; Assurance" is caught too.
			normalized := strings.ReplaceAll(line, "&amp;", "&")
			for _, bad := range forbidden {
				if strings.Contains(normalized, bad) {
					violations = append(violations, GlossaryViolation{
						File:    rel,
						Line:    idx + 1,
						Term:    bad,
						Message: fmt.Sprintf("禁止表記 %q が検出されました (%s:%d)", bad, rel, idx+1),
					})
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Verify frontend glossary dictionary defines every canonical preferred term from specs/glossary.md.
	tsGlossaryPath := filepath.Join(frontendSrc, "lib", "glossary.ts")
	tsRaw, readErr := os.ReadFile(tsGlossaryPath)
	if readErr != nil {
		violations = append(violations, GlossaryViolation{
			File:    "frontend/src/lib/glossary.ts",
			Line:    1,
			Term:    "glossary.ts",
			Message: "フロントエンド統一辞書 frontend/src/lib/glossary.ts が見つかりません",
		})
	} else {
		tsText := string(tsRaw)
		for _, term := range glossary.Terms {
			if !strings.Contains(tsText, term.Preferred) {
				violations = append(violations, GlossaryViolation{
					File:    "frontend/src/lib/glossary.ts",
					Line:    1,
					Term:    term.Preferred,
					Message: fmt.Sprintf("統一用語 %q が frontend/src/lib/glossary.ts に定義されていません", term.Preferred),
				})
			}
		}
	}

	sort.Slice(violations, func(i, j int) bool {
		if violations[i].File != violations[j].File {
			return violations[i].File < violations[j].File
		}
		if violations[i].Line != violations[j].Line {
			return violations[i].Line < violations[j].Line
		}
		return violations[i].Term < violations[j].Term
	})
	return violations, nil
}

// GlossaryTextIssue describes a forbidden or deprecated term found in arbitrary input text.
type GlossaryTextIssue struct {
	Line       int    `json:"line"`
	Term       string `json:"term"`
	Preferred  string `json:"preferred,omitempty"`
	Category   string `json:"category,omitempty"`
	Suggestion string `json:"suggestion"`
}

// GlossaryTextCheckResult is the structured output of CheckGlossaryText.
type GlossaryTextCheckResult struct {
	Valid          bool                `json:"valid"`
	GlossarySource string              `json:"glossary_source"`
	IssueCount     int                 `json:"issue_count"`
	Issues         []GlossaryTextIssue `json:"issues"`
}

// @relation(SPEC-011)
// CheckGlossaryText inspects arbitrary text against specs/glossary.md forbidden and deprecated terms.
func CheckGlossaryText(specsDir, text string) (GlossaryTextCheckResult, error) {
	glossary, err := LoadGlossary(specsDir)
	if err != nil {
		return GlossaryTextCheckResult{}, err
	}

	type termRule struct {
		term      string
		preferred string
		category  string
	}
	seen := make(map[string]struct{})
	rules := make([]termRule, 0, len(glossary.ForbiddenUITerms))
	for _, t := range glossary.Terms {
		for _, dep := range t.Deprecated {
			trimmed := strings.TrimSpace(dep)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; !ok {
				seen[trimmed] = struct{}{}
				rules = append(rules, termRule{
					term:      trimmed,
					preferred: t.Preferred,
					category:  t.Category,
				})
			}
		}
	}
	for _, f := range glossary.ForbiddenUITerms {
		trimmed := strings.TrimSpace(f)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			rules = append(rules, termRule{term: trimmed})
		}
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].term < rules[j].term })

	issues := make([]GlossaryTextIssue, 0)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for idx, line := range lines {
		for _, rule := range rules {
			if strings.Contains(line, rule.term) {
				suggestion := fmt.Sprintf("禁止・非推奨表記 %q を仕様辞書に沿った統一表現へ置換してください", rule.term)
				if rule.preferred != "" {
					suggestion = fmt.Sprintf("%q の代わりに正規表記 %q を使用してください", rule.term, rule.preferred)
				}
				issues = append(issues, GlossaryTextIssue{
					Line:       idx + 1,
					Term:       rule.term,
					Preferred:  rule.preferred,
					Category:   rule.category,
					Suggestion: suggestion,
				})
			}
		}
	}

	return GlossaryTextCheckResult{
		Valid:          len(issues) == 0,
		GlossarySource: glossary.SourceFile,
		IssueCount:     len(issues),
		Issues:         issues,
	}, nil
}
