package verify

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"demiurge/internal/db"
)

type stubOnboardAIClient struct {
	response string
}

func (s *stubOnboardAIClient) Complete(_ context.Context, _, _ string) (string, error) {
	return s.response, nil
}
func (s *stubOnboardAIClient) Name() string { return "stub-ai" }

// @relation(SPEC-003)
// @relation(SPEC-004)
// @relation(SPEC-008)
// @relation(SPEC-009)
// @relation(SPEC-010)
func TestRunReverseOnboarding_DeterministicAndReadOnlyGuardrails(t *testing.T) {
	repo := t.TempDir()
	billingDir := filepath.Join(repo, "internal", "billing")
	specsDir := filepath.Join(repo, "specs")
	if err := os.MkdirAll(billingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(specsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	readmeOrig := "# Sample Billing Service\n\nHandles invoice calculation and export.\n"
	implOrig := "package billing\n\n// CalculateInvoice computes total amount.\nfunc CalculateInvoice(subtotal int) int {\n\treturn subtotal\n}\n"
	testOrig := "package billing\n\nimport \"testing\"\n\nfunc TestCalculateInvoice(t *testing.T) {\n\tif CalculateInvoice(100) != 100 {\n\t\tt.Fatal(\"mismatch\")\n\t}\n}\n"
	specOrig := "---\nkey: SPEC-999\n---\nexisting approved spec\n"

	files := map[string]string{
		filepath.Join(repo, "README.md"):             readmeOrig,
		filepath.Join(billingDir, "invoice.go"):      implOrig,
		filepath.Join(billingDir, "invoice_test.go"): testOrig,
		filepath.Join(specsDir, "SPEC-999.md"):       specOrig,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	rep, err := RunReverseOnboarding(context.Background(), nil, repo)
	if err != nil {
		t.Fatalf("RunReverseOnboarding failed: %v", err)
	}
	if rep.Mode != "deterministic" {
		t.Fatalf("expected deterministic mode, got %q", rep.Mode)
	}
	if len(rep.Stories) == 0 || len(rep.Requirements) == 0 || len(rep.Specs) == 0 {
		t.Fatalf("expected STORY/REQ/SPEC drafts, got stories=%d reqs=%d specs=%d", len(rep.Stories), len(rep.Requirements), len(rep.Specs))
	}
	for _, s := range rep.Stories {
		if s.Status != "draft" {
			t.Fatalf("story must be draft, got %q", s.Status)
		}
	}
	for _, r := range rep.Requirements {
		if r.Status != "draft" {
			t.Fatalf("req must be draft, got %q", r.Status)
		}
	}
	for _, sp := range rep.Specs {
		if sp.Status != "draft" {
			t.Fatalf("spec must be draft, got %q", sp.Status)
		}
		if len(sp.EARS.Clauses) == 0 || !sp.EARS.Valid {
			t.Fatalf("deterministic spec %s expected valid EARS, got valid=%v summary=%q", sp.TempKey, sp.EARS.Valid, sp.EARS.Summary)
		}
	}
	if len(rep.Relations) < 2 {
		t.Fatalf("expected impl + test @relation proposals, got %d", len(rep.Relations))
	}
	if !strings.Contains(rep.RelationPatchPreview, "+// @relation(DRAFT-SPEC-001)") {
		t.Fatalf("expected unified patch preview with @relation, got:\n%s", rep.RelationPatchPreview)
	}

	md := FormatOnboardReportMarkdown(rep)
	if !strings.Contains(md, "DRAFT-SPEC-001") || !strings.Contains(md, "CalculateInvoice") {
		t.Fatalf("markdown preview missing expected entries")
	}

	// Verify strict read-only guardrail: no existing source or specs file was modified!
	for path, want := range files {
		got, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("read %s: %v", path, readErr)
		}
		if string(got) != want {
			t.Fatalf("file %s was unexpectedly modified", path)
		}
	}
}

// @relation(SPEC-003)
// @relation(SPEC-009)
func TestRunReverseOnboarding_FlagsAmbiguousAISpecWithEARS(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("package main\nfunc RunApp() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	aiClient := &stubOnboardAIClient{
		response: `{
			"stories": [{"temp_key":"DRAFT-STORY-001","item_type":"story","title":"アプリ実行","component":"core","body_md":"実行したい"}],
			"requirements": [{"temp_key":"DRAFT-REQ-001","item_type":"req","title":"起動要件","component":"core","body_md":"起動する","parent_keys":["DRAFT-STORY-001"]}],
			"specs": [{
				"temp_key": "DRAFT-SPEC-001",
				"item_type": "spec",
				"title": "曖昧なAI提案仕様",
				"component": "core",
				"parent_keys": ["DRAFT-REQ-001"],
				"body_md": "### AC-1 (Event-driven)\n- **事前条件**: ユーザーが起動したとき\n- **対象**: アプリ\n- **事後条件**: 適切に処理する"
			}],
			"relations": [{"spec_key":"DRAFT-SPEC-001","file":"app.go","line":2,"symbol":"RunApp","is_test":false}]
		}`,
	}

	rep, err := RunReverseOnboarding(context.Background(), aiClient, repo)
	if err != nil {
		t.Fatalf("RunReverseOnboarding with AI stub failed: %v", err)
	}
	if rep.Mode != "ai" {
		t.Fatalf("expected ai mode, got %q", rep.Mode)
	}
	if len(rep.Specs) != 1 {
		t.Fatalf("expected 1 spec, got %d", len(rep.Specs))
	}
	sp := rep.Specs[0]
	if sp.Status != "draft" {
		t.Fatalf("expected draft status, got %q", sp.Status)
	}
	if sp.EARS.Valid || rep.Summary.AllEARSValid {
		t.Fatalf("expected ambiguous AI spec ('適切に') to fail EARS lint, got valid=%v summary=%q", sp.EARS.Valid, sp.EARS.Summary)
	}
	if rep.Summary.EARSInvalidSpecs != 1 {
		t.Fatalf("expected EARSInvalidSpecs=1, got %d", rep.Summary.EARSInvalidSpecs)
	}
}

// @relation(SPEC-004)
func TestSaveOnboardDraftsToStore_DraftOnlyNoAutoApprove(t *testing.T) {
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	repo := t.TempDir()
	if err = os.WriteFile(filepath.Join(repo, "svc.go"), []byte("package svc\nfunc DoWork() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rep, err := RunReverseOnboarding(ctx, nil, repo)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := SaveOnboardDraftsToStore(ctx, st, rep, "reviewer")
	if err != nil {
		t.Fatalf("SaveOnboardDraftsToStore failed: %v", err)
	}
	if len(saved) < 3 {
		t.Fatalf("expected at least 3 draft items saved, got %d", len(saved))
	}
	for _, it := range saved {
		if it.Status != "draft" {
			t.Fatalf("item %s must be saved as draft, got %q", it.Key, it.Status)
		}
		if !strings.HasPrefix(it.Key, "DRAFT-") {
			t.Fatalf("item %s must keep temporary DRAFT- key until human approval", it.Key)
		}
	}
}
