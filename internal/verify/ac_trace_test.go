package verify

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"demiurge/internal/db"
)

func TestParseCommentRelationLine_SpecAndACAndMulti(t *testing.T) {
	cases := []struct {
		name string
		line string
		want []RelationRef
	}{
		{
			name: "legacy spec only",
			line: "// @relation(SPEC-001)",
			want: []RelationRef{{SpecKey: "SPEC-001", ACID: ""}},
		},
		{
			name: "ac level tag",
			line: "// @relation(SPEC-001#AC-2)",
			want: []RelationRef{{SpecKey: "SPEC-001", ACID: "AC-2"}},
		},
		{
			name: "comma separated multiple refs",
			line: "// @relation(SPEC-001#AC-1, SPEC-001#AC-3, SPEC-002)",
			want: []RelationRef{
				{SpecKey: "SPEC-001", ACID: "AC-1"},
				{SpecKey: "SPEC-001", ACID: "AC-3"},
				{SpecKey: "SPEC-002", ACID: ""},
			},
		},
		{
			name: "non comment ignored",
			line: `msg := "@relation(SPEC-001#AC-1)"`,
			want: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseCommentRelationLine(tc.line)
			if len(got) != len(tc.want) {
				t.Fatalf("len mismatch: got %+v, want %+v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("ref[%d]: got %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestComputeACCoverage_PartialFalseGreenVsFullAndLegacy(t *testing.T) {
	body := `## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** 正常リクエストを受信したとき
- **対象:** API サーバー
- **事後条件:** HTTP 200 を返す

### AC-2 (Unwanted behavior)
- **事前条件:** 認証トークンが不正なとき
- **対象:** API サーバー
- **事後条件:** HTTP 401 を返す`

	ears := ParseAndLintEARS("SPEC-100", body)
	if !ears.Valid || len(ears.Clauses) != 2 {
		t.Fatalf("expected 2 valid clauses, got %+v", ears)
	}

	// 1. False green scenario: AC-1 test passes, AC-2 has NO test tag -> PartialCoverage=true!
	partial := ComputeACCoverage(
		ears,
		[]CodeEvidence{{SpecKey: "SPEC-100", File: "a.go"}},
		[]CodeEvidence{{SpecKey: "SPEC-100", ACID: "AC-1", File: "a_test.go", Status: "pass"}},
	)
	if !partial.HasACLevelTags || !partial.PartialCoverage {
		t.Fatalf("expected PartialCoverage=true, got %+v", partial)
	}
	if partial.VerifiedTestAC != 1 || len(partial.UncoveredACIDs) != 1 || partial.UncoveredACIDs[0] != "AC-2" {
		t.Fatalf("expected AC-2 uncovered, got %+v", partial)
	}

	// 2. Full AC coverage: both AC-1 and AC-2 pass -> PartialCoverage=false!
	full := ComputeACCoverage(
		ears,
		[]CodeEvidence{{SpecKey: "SPEC-100", ACID: "AC-1"}, {SpecKey: "SPEC-100", ACID: "AC-2"}},
		[]CodeEvidence{
			{SpecKey: "SPEC-100", ACID: "AC-1", Status: "pass"},
			{SpecKey: "SPEC-100", ACID: "AC-2", Status: "pass"},
		},
	)
	if full.PartialCoverage || full.VerifiedTestAC != 2 || len(full.UncoveredACIDs) != 0 {
		t.Fatalf("expected full AC coverage, got %+v", full)
	}

	// 3. Legacy spec-level tag only: backward compatible, PartialCoverage=false
	legacy := ComputeACCoverage(
		ears,
		[]CodeEvidence{{SpecKey: "SPEC-100", File: "a.go"}},
		[]CodeEvidence{{SpecKey: "SPEC-100", File: "a_test.go", Status: "pass"}},
	)
	if legacy.HasACLevelTags || legacy.PartialCoverage || legacy.VerifiedTestAC != 2 {
		t.Fatalf("expected legacy backward compatibility, got %+v", legacy)
	}
}

func TestCheckLocalRepo_DetectsOrphanACTag(t *testing.T) {
	repoDir := t.TempDir()
	store, err := db.Open(filepath.Join(t.TempDir(), "ac.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	_, err = store.CreateItem(context.Background(), db.Item{
		Key:       "SPEC-001",
		ItemType:  "spec",
		Title:     "AC 孤立タグ検証",
		Component: "verify",
		Status:    "approved",
		CreatedBy: "test",
		BodyMD:    "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** 入力を受信したとき\n- **対象:** 検証器\n- **事後条件:** 結果を返す",
	})
	if err != nil {
		t.Fatal(err)
	}

	implCode := "package sample\n\n// @relation(SPEC-001#AC-1)\nfunc Check() {}\n"
	testCode := "package sample\n\nimport \"testing\"\n\n// @relation(SPEC-001#AC-99)\nfunc TestCheck(t *testing.T) {}\n"
	if writeErr := os.WriteFile(filepath.Join(repoDir, "check.go"), []byte(implCode), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if writeErr := os.WriteFile(filepath.Join(repoDir, "check_test.go"), []byte(testCode), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}

	rep, err := CheckLocalRepo(context.Background(), store, repoDir)
	if err != nil {
		t.Fatalf("CheckLocalRepo failed: %v", err)
	}
	if rep.AllPassed {
		t.Fatalf("expected AllPassed=false when orphan #AC-99 exists")
	}
	if len(rep.OrphanACTags) != 1 || rep.OrphanACTags[0] != "SPEC-001#AC-99 (check_test.go:5)" {
		t.Fatalf("unexpected OrphanACTags: %+v", rep.OrphanACTags)
	}
}
