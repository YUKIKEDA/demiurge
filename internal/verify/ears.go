package verify

import (
	"fmt"
	"regexp"
	"strings"
)

// EARSPattern represents one of the five official EARS (Easy Approach to Requirements Syntax) patterns.
type EARSPattern string

const (
	EARSUbiquitous       EARSPattern = "ubiquitous"
	EARSEventDriven      EARSPattern = "event_driven"
	EARSStateDriven      EARSPattern = "state_driven"
	EARSUnwantedBehavior EARSPattern = "unwanted_behavior"
	EARSOptionalFeature  EARSPattern = "optional_feature"
	EARSInvalid          EARSPattern = "invalid"
)

// EARSLintIssue represents a single EARS syntax or ambiguity violation.
type EARSLintIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning"
	Message  string `json:"message"`
}

// EARSClause represents a parsed and linted single acceptance criterion in EARS notation.
type EARSClause struct {
	ID           string          `json:"id"`
	DeclaredType string          `json:"declared_type,omitempty"`
	Pattern      EARSPattern     `json:"pattern"`
	Raw          string          `json:"raw"`
	Keyword      string          `json:"keyword,omitempty"`
	Condition    string          `json:"condition,omitempty"`
	ThenKeyword  string          `json:"then_keyword,omitempty"`
	System       string          `json:"system,omitempty"`
	Modal        string          `json:"modal,omitempty"`
	Response     string          `json:"response,omitempty"`
	Valid        bool            `json:"valid"`
	Issues       []EARSLintIssue `json:"issues"`
}

// EARSSpecLint holds the complete EARS parse and lint report for one SPEC.
type EARSSpecLint struct {
	SpecKey      string       `json:"spec_key"`
	Clauses      []EARSClause `json:"clauses"`
	Valid        bool         `json:"valid"`
	ErrorCount   int          `json:"error_count"`
	WarningCount int          `json:"warning_count"`
	Summary      string       `json:"summary"`
}

var (
	// Matches Markdown bullet lines like:
	// - **AC-1 (Event-driven):** WHEN ..., THE ... SHALL ...
	// - **AC-1:** THE ... SHALL ...
	// - AC-1 (Ubiquitous): THE ... SHALL ...
	reACLine = regexp.MustCompile(`^\s*(?:[-*+]\s+)?(?:\*\*)?(AC-\d+)(?:\s*\(([^)]+)\))?:?(?:\*\*)?:?\s*(.+)$`)

	// Official EARS grammar patterns (case-sensitive on keywords WHEN/WHILE/IF/THEN/WHERE/THE/SHALL for strictness).
	reEARSUnwanted   = regexp.MustCompile(`^IF\s+(.+?),\s+THEN\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSEvent      = regexp.MustCompile(`^WHEN\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSState      = regexp.MustCompile(`^WHILE\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSOptional   = regexp.MustCompile(`^WHERE\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSUbiquitous = regexp.MustCompile(`^THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)

	reCodeSpan  = regexp.MustCompile("`[^`]*`")
	reWeakModal = regexp.MustCompile(`(?i)\b(should|may|might|could|would|try to)\b`)
	reWeaselEN  = regexp.MustCompile(`(?i)\b(appropriate|appropriately|as needed|as applicable|etc\.?|fast|quickly|slowly|user-friendly|properly|reasonable|reasonably|adequate|adequately|sufficient|minimal|maximize|optimize|several|various)\b`)
)

var weaselWordsJA = []string{
	"適切に",
	"なるべく",
	"できるだけ",
	"高速に",
	"迅速に",
	"柔軟に",
	"よしなに",
	"など",
}

// @relation(SPEC-009)
// ParseAndLintEARS extracts all AC-n clauses from a SPEC Markdown body, parses them
// against strict EARS grammar, and lints for weak modals, ambiguity, and label mismatches.
func ParseAndLintEARS(specKey, bodyMD string) EARSSpecLint {
	report := EARSSpecLint{
		SpecKey: specKey,
		Clauses: make([]EARSClause, 0),
		Valid:   true,
	}

	seenIDs := make(map[string]struct{})
	lines := strings.Split(strings.ReplaceAll(bodyMD, "\r\n", "\n"), "\n")
	for _, line := range lines {
		m := reACLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		id := strings.ToUpper(strings.TrimSpace(m[1]))
		declared := strings.TrimSpace(m[2])
		statement := strings.TrimSpace(m[3])

		clause := parseSingleEARSClause(id, declared, statement)
		if _, dup := seenIDs[id]; dup {
			clause.Issues = append(clause.Issues, EARSLintIssue{
				Code:     "EARS006",
				Severity: "error",
				Message:  fmt.Sprintf("Duplicate acceptance criterion ID %s", id),
			})
			clause.Valid = false
		}
		seenIDs[id] = struct{}{}

		for _, iss := range clause.Issues {
			if iss.Severity == "error" {
				report.ErrorCount++
			} else {
				report.WarningCount++
			}
		}
		if !clause.Valid {
			report.Valid = false
		}
		report.Clauses = append(report.Clauses, clause)
	}

	if len(report.Clauses) == 0 {
		report.Valid = false
		report.ErrorCount++
		report.Clauses = append(report.Clauses, EARSClause{
			ID:      "AC-0",
			Pattern: EARSInvalid,
			Raw:     "",
			Valid:   false,
			Issues: []EARSLintIssue{
				{
					Code:     "EARS001",
					Severity: "error",
					Message:  "SPEC body must define at least one EARS acceptance criterion (AC-1, AC-2, ...)",
				},
			},
		})
	}

	switch {
	case report.ErrorCount == 0 && report.WarningCount == 0:
		report.Summary = fmt.Sprintf("PASS (%d EARS clauses verified)", len(report.Clauses))
	case report.ErrorCount == 0:
		report.Summary = fmt.Sprintf("PASS with %d warning(s) (%d clauses)", report.WarningCount, len(report.Clauses))
	default:
		report.Summary = fmt.Sprintf("FAIL (%d error(s), %d warning(s))", report.ErrorCount, report.WarningCount)
	}
	return report
}

func parseSingleEARSClause(id, declared, raw string) EARSClause {
	c := EARSClause{
		ID:           id,
		DeclaredType: declared,
		Pattern:      EARSInvalid,
		Raw:          raw,
		Valid:        true,
		Issues:       make([]EARSLintIssue, 0),
	}

	switch {
	case reEARSUnwanted.MatchString(raw):
		m := reEARSUnwanted.FindStringSubmatch(raw)
		c.Pattern = EARSUnwantedBehavior
		c.Keyword = "IF"
		c.Condition = strings.TrimSpace(m[1])
		c.ThenKeyword = "THEN"
		c.System = strings.TrimSpace(m[2])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[3])
	case reEARSEvent.MatchString(raw):
		m := reEARSEvent.FindStringSubmatch(raw)
		c.Pattern = EARSEventDriven
		c.Keyword = "WHEN"
		c.Condition = strings.TrimSpace(m[1])
		c.System = strings.TrimSpace(m[2])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[3])
	case reEARSState.MatchString(raw):
		m := reEARSState.FindStringSubmatch(raw)
		c.Pattern = EARSStateDriven
		c.Keyword = "WHILE"
		c.Condition = strings.TrimSpace(m[1])
		c.System = strings.TrimSpace(m[2])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[3])
	case reEARSOptional.MatchString(raw):
		m := reEARSOptional.FindStringSubmatch(raw)
		c.Pattern = EARSOptionalFeature
		c.Keyword = "WHERE"
		c.Condition = strings.TrimSpace(m[1])
		c.System = strings.TrimSpace(m[2])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[3])
	case reEARSUbiquitous.MatchString(raw):
		m := reEARSUbiquitous.FindStringSubmatch(raw)
		c.Pattern = EARSUbiquitous
		c.System = strings.TrimSpace(m[1])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[2])
	default:
		c.Valid = false
		if !strings.Contains(raw, "SHALL") {
			c.Issues = append(c.Issues, EARSLintIssue{
				Code:     "EARS003",
				Severity: "error",
				Message:  "Missing mandatory uppercase modal verb 'SHALL' (use 'THE <system> SHALL <response>.')",
			})
		}
		c.Issues = append(c.Issues, EARSLintIssue{
			Code:     "EARS002",
			Severity: "error",
			Message:  "Does not conform to strict EARS grammar (WHEN/WHILE/IF...THEN/WHERE ..., THE <system> SHALL <response>.)",
		})
	}

	// Strip inline code spans before scanning prose for weak modals or weasel words.
	prose := reCodeSpan.ReplaceAllString(raw, "")

	if wm := reWeakModal.FindString(prose); wm != "" {
		c.Valid = false
		c.Issues = append(c.Issues, EARSLintIssue{
			Code:     "EARS003",
			Severity: "error",
			Message:  fmt.Sprintf("Weak or ambiguous modal verb %q is forbidden; use strict 'SHALL'", wm),
		})
	}

	if w := findWeaselWord(prose); w != "" {
		c.Valid = false
		c.Issues = append(c.Issues, EARSLintIssue{
			Code:     "EARS004",
			Severity: "error",
			Message:  fmt.Sprintf("Ambiguous weasel wording %q detected; specify measurable criteria", w),
		})
	}

	if c.Pattern != EARSInvalid && declared != "" {
		if expected := normalizeDeclaredPattern(declared); expected != "" && expected != c.Pattern {
			c.Issues = append(c.Issues, EARSLintIssue{
				Code:     "EARS005",
				Severity: "warning",
				Message:  fmt.Sprintf("Declared pattern (%s) does not match parsed EARS syntax (%s)", declared, c.Pattern),
			})
		}
	}

	return c
}

func findWeaselWord(prose string) string {
	if m := reWeaselEN.FindString(prose); m != "" {
		return m
	}
	for _, w := range weaselWordsJA {
		if strings.Contains(prose, w) {
			return w
		}
	}
	return ""
}

func normalizeDeclaredPattern(label string) EARSPattern {
	norm := strings.ToLower(strings.TrimSpace(label))
	norm = strings.ReplaceAll(norm, "_", "-")
	norm = strings.ReplaceAll(norm, " ", "-")
	switch norm {
	case "ubiquitous":
		return EARSUbiquitous
	case "event-driven", "event":
		return EARSEventDriven
	case "state-driven", "state":
		return EARSStateDriven
	case "unwanted-behavior", "unwanted-behaviour", "unwanted":
		return EARSUnwantedBehavior
	case "optional-feature", "optional":
		return EARSOptionalFeature
	default:
		return ""
	}
}
