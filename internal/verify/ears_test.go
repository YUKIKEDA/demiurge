package verify

import (
	"testing"
)

// @relation(SPEC-009)
func TestParseAndLintEARS_AllPatternsAndViolations(t *testing.T) {
	validBody := `## 受け入れ条件 (Strict EARS)
- **AC-1 (Ubiquitous):** THE Demiurge server SHALL serve HTTP API responses in UTF-8 JSON.
- **AC-2 (Event-driven):** WHEN a client submits a search query, THE Demiurge search engine SHALL return results within 200ms.
- **AC-3 (State-driven):** WHILE the database is in WAL mode, THE Demiurge store SHALL allow concurrent readers.
- **AC-4 (Unwanted behavior):** IF an invalid token is supplied, THEN THE Demiurge gateway SHALL return HTTP 401.
- **AC-5 (Optional feature):** WHERE GitHub integration is enabled, THE Demiurge poller SHALL sync pull requests using ETag headers.
`
	res := ParseAndLintEARS("SPEC-TEST", validBody)
	if !res.Valid || res.ErrorCount != 0 || res.WarningCount != 0 {
		t.Fatalf("expected clean EARS pass, got valid=%v errors=%d warnings=%d clauses=%+v", res.Valid, res.ErrorCount, res.WarningCount, res.Clauses)
	}
	if len(res.Clauses) != 5 {
		t.Fatalf("expected 5 clauses, got %d", len(res.Clauses))
	}
	wantPatterns := []EARSPattern{
		EARSUbiquitous,
		EARSEventDriven,
		EARSStateDriven,
		EARSUnwantedBehavior,
		EARSOptionalFeature,
	}
	for i, want := range wantPatterns {
		if res.Clauses[i].Pattern != want {
			t.Errorf("clause %d pattern = %s, want %s", i+1, res.Clauses[i].Pattern, want)
		}
		if res.Clauses[i].Modal != "SHALL" {
			t.Errorf("clause %d modal = %q, want SHALL", i+1, res.Clauses[i].Modal)
		}
	}

	// Violation cases: missing SHALL, weak modal, weasel words, duplicate ID, declared mismatch
	badBody := `## 受け入れ条件
- **AC-1 (Event-driven):** システムは適切に動作すること。
- **AC-2 (Event-driven):** WHEN a user clicks save, THE system SHALL quickly save data appropriately.
- **AC-3 (State-driven):** WHEN a trigger fires, THE system SHALL log the event.
- **AC-3 (Ubiquitous):** THE system SHALL retry should it fail.
`
	bad := ParseAndLintEARS("SPEC-BAD", badBody)
	if bad.Valid {
		t.Fatalf("expected bad EARS spec to fail lint")
	}
	codes := make(map[string]bool)
	for _, cl := range bad.Clauses {
		for _, iss := range cl.Issues {
			codes[iss.Code] = true
		}
	}
	for _, wantCode := range []string{"EARS002", "EARS003", "EARS004", "EARS005", "EARS006"} {
		if !codes[wantCode] {
			t.Errorf("expected lint code %s to be reported, got %v", wantCode, codes)
		}
	}

	// Empty spec body -> EARS001
	empty := ParseAndLintEARS("SPEC-EMPTY", "No acceptance criteria here.")
	if empty.Valid || len(empty.Clauses) != 1 || empty.Clauses[0].Issues[0].Code != "EARS001" {
		t.Fatalf("expected EARS001 for empty spec, got %+v", empty)
	}
}
