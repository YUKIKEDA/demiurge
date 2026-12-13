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

// EARSClause represents a parsed and linted single acceptance criterion in EARS notation (Japanese or English).
type EARSClause struct {
	ID           string          `json:"id"`
	DeclaredType string          `json:"declared_type,omitempty"`
	Language     string          `json:"language"` // "ja" | "en"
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
	// - **AC-1 (Event-driven):** ...
	// - **AC-1:** ...
	reACLine = regexp.MustCompile(`^\s*(?:[-*+]\s+)?(?:\*\*)?(AC-\d+)(?:\s*\(([^)]+)\))?:?(?:\*\*)?:?\s*(.+)$`)

	// English strict EARS patterns
	reEARSUnwantedEN   = regexp.MustCompile(`^IF\s+(.+?),\s+THEN\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSEventEN      = regexp.MustCompile(`^WHEN\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSStateEN      = regexp.MustCompile(`^WHILE\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSOptionalEN   = regexp.MustCompile(`^WHERE\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSUbiquitousEN = regexp.MustCompile(`^THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)

	// Japanese strict EARS patterns (主語「〜は」+ 義務語尾「〜こと。」/「〜しなければならない。」)
	reEARSUnwantedJA   = regexp.MustCompile(`^もし(.+?)(場合|ならば)、([^、。]+?)は(.+?)(こと|しなければならない)。?$`)
	reEARSStateJA      = regexp.MustCompile(`^(.+?)(の状態では|の間)、([^、。]+?)は(.+?)(こと|しなければならない)。?$`)
	reEARSOptionalJA   = regexp.MustCompile(`^(.+?)(が有効な場合|を含む場合|が存在する場合|が設定されている場合)、([^、。]+?)は(.+?)(こと|しなければならない)。?$`)
	reEARSEventJA      = regexp.MustCompile(`^(.+?)(とき|時)、([^、。]+?)は(.+?)(こと|しなければならない)。?$`)
	reEARSUbiquitousJA = regexp.MustCompile(`^([^、。]+?)は、(.+?)(こと|しなければならない)。?$`)

	reCodeSpan    = regexp.MustCompile("`[^`]*`")
	reWeakModalEN = regexp.MustCompile(`(?i)\b(should|may|might|could|would|try to)\b`)
	reWeaselEN    = regexp.MustCompile(`(?i)\b(appropriate|appropriately|as needed|as applicable|etc\.?|fast|quickly|slowly|user-friendly|properly|reasonable|reasonably|adequate|adequately|sufficient|minimal|maximize|optimize|several|various)\b`)
	reHasJapanese = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)
)

var weakModalsJA = []string{
	"ことが望ましい",
	"してもよい",
	"できる。",
	"すべき",
	"努力する",
	"推奨する",
}

var weaselWordsJA = []string{
	"適切に",
	"なるべく",
	"できるだけ",
	"高速に",
	"迅速に",
	"柔軟に",
	"よしなに",
	"適宜",
	"必要に応じて",
	"など",
}

// @relation(SPEC-009)
// ParseAndLintEARS extracts all AC-n clauses from a SPEC Markdown body, parses them
// against strict Japanese or English EARS grammar, and lints for weak modals, ambiguity, and label mismatches.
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
				Message:  fmt.Sprintf("受け入れ条件ID %s が重複しています", id),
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
			ID:       "AC-0",
			Language: "ja",
			Pattern:  EARSInvalid,
			Raw:      "",
			Valid:    false,
			Issues: []EARSLintIssue{
				{
					Code:     "EARS001",
					Severity: "error",
					Message:  "SPEC本文に EARS 受け入れ条件 (AC-1, AC-2...) が1件も定義されていません",
				},
			},
		})
	}

	switch {
	case report.ErrorCount == 0 && report.WarningCount == 0:
		report.Summary = fmt.Sprintf("PASS (%d件のEARS条件を検証済)", len(report.Clauses))
	case report.ErrorCount == 0:
		report.Summary = fmt.Sprintf("PASS (警告 %d件 / %d条件)", report.WarningCount, len(report.Clauses))
	default:
		report.Summary = fmt.Sprintf("FAIL (エラー %d件, 警告 %d件)", report.ErrorCount, report.WarningCount)
	}
	return report
}

func parseSingleEARSClause(id, declared, raw string) EARSClause {
	isJA := reHasJapanese.MatchString(raw)
	lang := "en"
	if isJA {
		lang = "ja"
	}

	c := EARSClause{
		ID:           id,
		DeclaredType: declared,
		Language:     lang,
		Pattern:      EARSInvalid,
		Raw:          raw,
		Valid:        true,
		Issues:       make([]EARSLintIssue, 0),
	}

	if isJA {
		parseJapaneseEARS(&c, raw)
	} else {
		parseEnglishEARS(&c, raw)
	}

	// Strip inline code spans before scanning prose for weak modals or weasel words.
	prose := reCodeSpan.ReplaceAllString(raw, "")

	if isJA {
		if wm := findWeakModalJA(prose); wm != "" {
			c.Valid = false
			c.Issues = append(c.Issues, EARSLintIssue{
				Code:     "EARS003",
				Severity: "error",
				Message:  fmt.Sprintf("曖昧な義務表現 %q は使用できません（「〜すること。」または「〜しなければならない。」を使用してください）", wm),
			})
		}
	} else if wm := reWeakModalEN.FindString(prose); wm != "" {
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
			Message:  fmt.Sprintf("曖昧表現 %q が検出されました。検証可能な具体的基準に書き換えてください", w),
		})
	}

	if c.Pattern != EARSInvalid && declared != "" {
		if expected := normalizeDeclaredPattern(declared); expected != "" && expected != c.Pattern {
			c.Issues = append(c.Issues, EARSLintIssue{
				Code:     "EARS005",
				Severity: "warning",
				Message:  fmt.Sprintf("宣言ラベル (%s) と実際のEARS構文 (%s) が一致していません", declared, c.Pattern),
			})
		}
	}

	return c
}

func parseJapaneseEARS(c *EARSClause, raw string) {
	switch {
	case reEARSUnwantedJA.MatchString(raw):
		m := reEARSUnwantedJA.FindStringSubmatch(raw)
		c.Pattern = EARSUnwantedBehavior
		c.Keyword = "もし"
		c.Condition = strings.TrimSpace(m[1])
		c.ThenKeyword = m[2]
		c.System = strings.TrimSpace(m[3])
		c.Response = strings.TrimSpace(m[4])
		c.Modal = m[5]
	case reEARSStateJA.MatchString(raw):
		m := reEARSStateJA.FindStringSubmatch(raw)
		c.Pattern = EARSStateDriven
		c.Condition = strings.TrimSpace(m[1])
		c.Keyword = m[2]
		c.System = strings.TrimSpace(m[3])
		c.Response = strings.TrimSpace(m[4])
		c.Modal = m[5]
	case reEARSOptionalJA.MatchString(raw):
		m := reEARSOptionalJA.FindStringSubmatch(raw)
		c.Pattern = EARSOptionalFeature
		c.Condition = strings.TrimSpace(m[1])
		c.Keyword = m[2]
		c.System = strings.TrimSpace(m[3])
		c.Response = strings.TrimSpace(m[4])
		c.Modal = m[5]
	case reEARSEventJA.MatchString(raw):
		m := reEARSEventJA.FindStringSubmatch(raw)
		c.Pattern = EARSEventDriven
		c.Condition = strings.TrimSpace(m[1])
		c.Keyword = m[2]
		c.System = strings.TrimSpace(m[3])
		c.Response = strings.TrimSpace(m[4])
		c.Modal = m[5]
	case reEARSUbiquitousJA.MatchString(raw):
		m := reEARSUbiquitousJA.FindStringSubmatch(raw)
		c.Pattern = EARSUbiquitous
		c.System = strings.TrimSpace(m[1])
		c.Response = strings.TrimSpace(m[2])
		c.Modal = m[3]
	default:
		c.Valid = false
		if !strings.HasSuffix(raw, "こと。") && !strings.HasSuffix(raw, "こと") &&
			!strings.HasSuffix(raw, "しなければならない。") && !strings.HasSuffix(raw, "しなければならない") {
			c.Issues = append(c.Issues, EARSLintIssue{
				Code:     "EARS003",
				Severity: "error",
				Message:  "義務語尾（「〜すること。」または「〜しなければならない。」）が欠落しています",
			})
		}
		c.Issues = append(c.Issues, EARSLintIssue{
			Code:     "EARS002",
			Severity: "error",
			Message:  "日本語EARS構文に一致しません（例: 「〜したとき、<システム>は〜すること。」「もし〜場合、<システム>は〜すること。」「〜の状態では、<システム>は〜すること。」「<システム>は、〜すること。」）",
		})
	}
}

func parseEnglishEARS(c *EARSClause, raw string) {
	switch {
	case reEARSUnwantedEN.MatchString(raw):
		m := reEARSUnwantedEN.FindStringSubmatch(raw)
		c.Pattern = EARSUnwantedBehavior
		c.Keyword = "IF"
		c.Condition = strings.TrimSpace(m[1])
		c.ThenKeyword = "THEN"
		c.System = strings.TrimSpace(m[2])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[3])
	case reEARSEventEN.MatchString(raw):
		m := reEARSEventEN.FindStringSubmatch(raw)
		c.Pattern = EARSEventDriven
		c.Keyword = "WHEN"
		c.Condition = strings.TrimSpace(m[1])
		c.System = strings.TrimSpace(m[2])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[3])
	case reEARSStateEN.MatchString(raw):
		m := reEARSStateEN.FindStringSubmatch(raw)
		c.Pattern = EARSStateDriven
		c.Keyword = "WHILE"
		c.Condition = strings.TrimSpace(m[1])
		c.System = strings.TrimSpace(m[2])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[3])
	case reEARSOptionalEN.MatchString(raw):
		m := reEARSOptionalEN.FindStringSubmatch(raw)
		c.Pattern = EARSOptionalFeature
		c.Keyword = "WHERE"
		c.Condition = strings.TrimSpace(m[1])
		c.System = strings.TrimSpace(m[2])
		c.Modal = "SHALL"
		c.Response = strings.TrimSpace(m[3])
	case reEARSUbiquitousEN.MatchString(raw):
		m := reEARSUbiquitousEN.FindStringSubmatch(raw)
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
}

func findWeakModalJA(prose string) string {
	for _, w := range weakModalsJA {
		if strings.Contains(prose, w) {
			return w
		}
	}
	return ""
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
	case "ubiquitous", "普遍", "常時":
		return EARSUbiquitous
	case "event-driven", "event", "イベント駆動":
		return EARSEventDriven
	case "state-driven", "state", "状態駆動":
		return EARSStateDriven
	case "unwanted-behavior", "unwanted-behaviour", "unwanted", "異常系", "望ましくない挙動":
		return EARSUnwantedBehavior
	case "optional-feature", "optional", "オプション機能":
		return EARSOptionalFeature
	default:
		return ""
	}
}
