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

// EARSLintIssue represents a single EARS structure or ambiguity violation.
type EARSLintIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning"
	Message  string `json:"message"`
}

// EARSClause represents a single machine-readable acceptance criterion structured into
// Precondition (事前条件), Target (対象), and Postcondition (事後条件).
type EARSClause struct {
	ID            string          `json:"id"`
	DeclaredType  string          `json:"declared_type,omitempty"`
	Pattern       EARSPattern     `json:"pattern"`
	Precondition  string          `json:"precondition,omitempty"`
	Target        string          `json:"target,omitempty"`
	Postcondition string          `json:"postcondition,omitempty"`
	Valid         bool            `json:"valid"`
	Issues        []EARSLintIssue `json:"issues"`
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
	// Structured block header:
	// ### AC-1 (Event-driven)
	// #### AC-1 (Unwanted behavior)
	reACBlockHeader = regexp.MustCompile(`^\s*#{2,4}\s+(AC-\d+)(?:\s*\(([^)]+)\))?\s*$`)

	// Structured field line (supports both same-line values and next-line values):
	// - **事前条件:** ...
	// - 事前条件: ...
	// 事前条件：...
	// 事前条件：
	reACFieldLine = regexp.MustCompile(`^\s*(?:[-*+]\s+)?(?:\*\*)?([^:*：]+?)(?:\*\*)?\s*[:：]\s*(?:\*\*)?\s*(.*?)\s*$`)

	// Fallback single-line AC (legacy bullet format)
	reLegacyACLine = regexp.MustCompile(`^\s*(?:[-*+]\s+)?(?:\*\*)?(AC-\d+)(?:\s*\(([^)]+)\))?:?(?:\*\*)?:?\s*(.+)$`)

	// Strict English single-line EARS (also parsed cleanly into Precondition / Target / Postcondition)
	reEARSUnwantedEN   = regexp.MustCompile(`^IF\s+(.+?),\s+THEN\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSEventEN      = regexp.MustCompile(`^WHEN\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSStateEN      = regexp.MustCompile(`^WHILE\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSOptionalEN   = regexp.MustCompile(`^WHERE\s+(.+?),\s+THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)
	reEARSUbiquitousEN = regexp.MustCompile(`^THE\s+(.+?)\s+SHALL\s+(.+?)\.?$`)

	reCodeSpan    = regexp.MustCompile("`[^`]*`")
	reWeakModalEN = regexp.MustCompile(`(?i)\b(should|may|might|could|would|try to)\b`)
	reWeaselEN    = regexp.MustCompile(`(?i)\b(appropriate|appropriately|as needed|as applicable|etc\.?|fast|quickly|slowly|user-friendly|properly|reasonable|reasonably|adequate|adequately|sufficient|minimal|maximize|optimize|several|various)\b`)
)

var weakModalsJA = []string{
	"ことが望ましい",
	"望ましい",
	"してもよい",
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
// ParseAndLintEARS parses structured EARS acceptance criteria (Precondition / Target / Postcondition)
// from a SPEC Markdown body and validates pattern rules, required fields, weak modals, and ambiguity.
func ParseAndLintEARS(specKey, bodyMD string) EARSSpecLint {
	report := EARSSpecLint{
		SpecKey: specKey,
		Clauses: make([]EARSClause, 0),
		Valid:   true,
	}

	lines := strings.Split(strings.ReplaceAll(bodyMD, "\r\n", "\n"), "\n")
	rawClauses := extractStructuredClauses(lines)
	if len(rawClauses) == 0 {
		rawClauses = extractLegacySingleLineClauses(lines)
	}

	seenIDs := make(map[string]struct{})
	for _, cl := range rawClauses {
		lintClause(&cl)
		if _, dup := seenIDs[cl.ID]; dup {
			cl.Issues = append(cl.Issues, EARSLintIssue{
				Code:     "EARS006",
				Severity: "error",
				Message:  fmt.Sprintf("受け入れ条件ID %s が重複しています", cl.ID),
			})
			cl.Valid = false
		}
		seenIDs[cl.ID] = struct{}{}

		for _, iss := range cl.Issues {
			if iss.Severity == "error" {
				report.ErrorCount++
			} else {
				report.WarningCount++
			}
		}
		if !cl.Valid {
			report.Valid = false
		}
		report.Clauses = append(report.Clauses, cl)
	}

	if len(report.Clauses) == 0 {
		report.Valid = false
		report.ErrorCount++
		report.Clauses = append(report.Clauses, EARSClause{
			ID:      "AC-0",
			Pattern: EARSInvalid,
			Valid:   false,
			Issues: []EARSLintIssue{
				{
					Code:     "EARS001",
					Severity: "error",
					Message:  "SPEC本文に構造化 EARS 受け入れ条件（### AC-1 (Event-driven) 等）が1件も定義されていません",
				},
			},
		})
	}

	switch {
	case report.ErrorCount == 0 && report.WarningCount == 0:
		report.Summary = fmt.Sprintf("PASS (%d件の条件を検証済)", len(report.Clauses))
	case report.ErrorCount == 0:
		report.Summary = fmt.Sprintf("PASS (警告 %d件 / %d条件)", report.WarningCount, len(report.Clauses))
	default:
		report.Summary = fmt.Sprintf("FAIL (エラー %d件, 警告 %d件)", report.ErrorCount, report.WarningCount)
	}
	return report
}

func extractStructuredClauses(lines []string) []EARSClause {
	clauses := make([]EARSClause, 0)
	var cur *EARSClause
	activeField := ""

	flush := func() {
		if cur != nil {
			clauses = append(clauses, *cur)
			cur = nil
			activeField = ""
		}
	}

	appendToField := func(field, val string) {
		val = strings.TrimSpace(val)
		if cur == nil || val == "" {
			return
		}
		switch field {
		case "precondition":
			cur.Precondition = appendField(cur.Precondition, val)
		case "target":
			cur.Target = appendField(cur.Target, val)
		case "postcondition":
			cur.Postcondition = appendField(cur.Postcondition, val)
		}
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if m := reACBlockHeader.FindStringSubmatch(line); m != nil {
			flush()
			declared := strings.TrimSpace(m[2])
			pat := normalizeDeclaredPattern(declared)
			if pat == "" {
				pat = EARSInvalid
			}
			cur = &EARSClause{
				ID:           strings.ToUpper(strings.TrimSpace(m[1])),
				DeclaredType: declared,
				Pattern:      pat,
				Valid:        true,
				Issues:       make([]EARSLintIssue, 0),
			}
			activeField = ""
			continue
		}

		// Stop current AC block if another non-AC heading starts.
		if strings.HasPrefix(line, "#") {
			flush()
			continue
		}

		if cur == nil {
			continue
		}
		if line == "" {
			continue
		}

		if fm := reACFieldLine.FindStringSubmatch(line); fm != nil {
			if key := normalizeFieldKey(fm[1]); key != "" {
				activeField = key
				appendToField(activeField, fm[2])
				continue
			}
		}

		// Support multi-line / next-line field values under the active field header.
		if activeField != "" {
			appendToField(activeField, line)
		}
	}
	flush()
	return clauses
}

func extractLegacySingleLineClauses(lines []string) []EARSClause {
	clauses := make([]EARSClause, 0)
	for _, rawLine := range lines {
		m := reLegacyACLine.FindStringSubmatch(strings.TrimSpace(rawLine))
		if m == nil {
			continue
		}
		id := strings.ToUpper(strings.TrimSpace(m[1]))
		declared := strings.TrimSpace(m[2])
		stmt := strings.TrimSpace(m[3])

		cl := EARSClause{
			ID:           id,
			DeclaredType: declared,
			Pattern:      EARSInvalid,
			Valid:        true,
			Issues:       make([]EARSLintIssue, 0),
		}

		switch {
		case reEARSUnwantedEN.MatchString(stmt):
			sm := reEARSUnwantedEN.FindStringSubmatch(stmt)
			cl.Pattern = EARSUnwantedBehavior
			cl.Precondition = strings.TrimSpace(sm[1])
			cl.Target = strings.TrimSpace(sm[2])
			cl.Postcondition = strings.TrimSpace(sm[3])
		case reEARSEventEN.MatchString(stmt):
			sm := reEARSEventEN.FindStringSubmatch(stmt)
			cl.Pattern = EARSEventDriven
			cl.Precondition = strings.TrimSpace(sm[1])
			cl.Target = strings.TrimSpace(sm[2])
			cl.Postcondition = strings.TrimSpace(sm[3])
		case reEARSStateEN.MatchString(stmt):
			sm := reEARSStateEN.FindStringSubmatch(stmt)
			cl.Pattern = EARSStateDriven
			cl.Precondition = strings.TrimSpace(sm[1])
			cl.Target = strings.TrimSpace(sm[2])
			cl.Postcondition = strings.TrimSpace(sm[3])
		case reEARSOptionalEN.MatchString(stmt):
			sm := reEARSOptionalEN.FindStringSubmatch(stmt)
			cl.Pattern = EARSOptionalFeature
			cl.Precondition = strings.TrimSpace(sm[1])
			cl.Target = strings.TrimSpace(sm[2])
			cl.Postcondition = strings.TrimSpace(sm[3])
		case reEARSUbiquitousEN.MatchString(stmt):
			sm := reEARSUbiquitousEN.FindStringSubmatch(stmt)
			cl.Pattern = EARSUbiquitous
			cl.Target = strings.TrimSpace(sm[1])
			cl.Postcondition = strings.TrimSpace(sm[2])
		default:
			cl.Postcondition = stmt
			cl.Valid = false
			cl.Issues = append(cl.Issues, EARSLintIssue{
				Code:     "EARS002",
				Severity: "error",
				Message:  "構造化EARSブロック（### AC-n (Pattern) + 事前条件 / 対象 / 事後条件）で記述してください",
			})
		}
		clauses = append(clauses, cl)
	}
	return clauses
}

func lintClause(c *EARSClause) {
	if c.Pattern == EARSInvalid {
		c.Valid = false
		if !hasIssueCode(c.Issues, "EARS002") {
			c.Issues = append(c.Issues, EARSLintIssue{
				Code:     "EARS002",
				Severity: "error",
				Message:  "EARSパターン（Ubiquitous / Event-driven / State-driven / Unwanted behavior / Optional feature）を指定してください",
			})
		}
	}

	if c.Pattern != EARSInvalid && c.Pattern != EARSUbiquitous && strings.TrimSpace(c.Precondition) == "" {
		c.Valid = false
		c.Issues = append(c.Issues, EARSLintIssue{
			Code:     "EARS003",
			Severity: "error",
			Message:  fmt.Sprintf("%s パターンでは「事前条件」の記述が必須です", c.Pattern),
		})
	}
	if strings.TrimSpace(c.Target) == "" {
		c.Valid = false
		c.Issues = append(c.Issues, EARSLintIssue{
			Code:     "EARS003",
			Severity: "error",
			Message:  "「対象」（振る舞いの主体コンポーネント・システム）の記述が必須です",
		})
	}
	if strings.TrimSpace(c.Postcondition) == "" {
		c.Valid = false
		c.Issues = append(c.Issues, EARSLintIssue{
			Code:     "EARS003",
			Severity: "error",
			Message:  "「事後条件」（期待される具体的な結果・振る舞い）の記述が必須です",
		})
	}

	combined := strings.Join([]string{c.Precondition, c.Target, c.Postcondition}, " ")
	prose := reCodeSpan.ReplaceAllString(combined, "")

	if wm := findWeakModal(prose); wm != "" {
		c.Valid = false
		c.Issues = append(c.Issues, EARSLintIssue{
			Code:     "EARS005",
			Severity: "error",
			Message:  fmt.Sprintf("曖昧な任意表現 %q は使用できません。断定的な検証可能仕様で記述してください", wm),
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
}

func normalizeFieldKey(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	switch k {
	case "事前条件", "条件", "前提条件", "トリガー", "状態", "異常条件", "precondition", "condition", "trigger", "when", "while", "if", "where":
		return "precondition"
	case "対象", "システム", "主体", "target", "system":
		return "target"
	case "事後条件", "期待結果", "振る舞い", "応答", "結果", "postcondition", "response", "shall", "expected":
		return "postcondition"
	default:
		return ""
	}
}

func appendField(prev, next string) string {
	if prev == "" {
		return next
	}
	return prev + "\n" + next
}

func hasIssueCode(issues []EARSLintIssue, code string) bool {
	for _, iss := range issues {
		if iss.Code == code {
			return true
		}
	}
	return false
}

func findWeakModal(prose string) string {
	if m := reWeakModalEN.FindString(prose); m != "" {
		return m
	}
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
