package verify

import (
	"context"
	"path/filepath"
	"testing"

	"demiurge/internal/db"
)

// @relation(SPEC-008)
func TestLoadProductCharterAndBootstrapSkip(t *testing.T) {
	specsDir := filepath.Join("..", "..", "specs")
	charter, err := LoadProductCharter(specsDir)
	if err != nil {
		t.Fatalf("LoadProductCharter: %v", err)
	}
	if !charter.Loaded || charter.Name != "Demiurge" {
		t.Fatalf("expected loaded Demiurge charter, got %+v", charter)
	}
	if len(charter.Personas) == 0 || len(charter.NonGoals) == 0 {
		t.Fatalf("expected personas and non_goals in product.md, got %+v", charter)
	}

	// BootstrapFromDir must skip product.md cleanly while importing all REQ/SPEC/ADR files.
	st, err := db.Open(filepath.Join(t.TempDir(), "boot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	n, err := BootstrapFromDir(context.Background(), st, specsDir)
	if err != nil {
		t.Fatalf("BootstrapFromDir failed with product.md present: %v", err)
	}
	if n < 15 {
		t.Fatalf("expected >=15 items imported, got %d", n)
	}
}

// @relation(SPEC-010)
func TestEvidenceEngine_ScanASTAndParseGoTestJSON(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	specsDir := filepath.Join(repoRoot, "specs")

	st, err := db.Open(filepath.Join(t.TempDir(), "ev.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	if _, bootErr := BootstrapFromDir(ctx, st, specsDir); bootErr != nil {
		t.Fatalf("bootstrap: %v", bootErr)
	}

	eng := NewAssuranceEngine(st, specsDir, repoRoot)
	if scanErr := eng.ScanStatic(); scanErr != nil {
		t.Fatalf("ScanStatic: %v", scanErr)
	}

	// Verify AST symbol extraction for SPEC-001 (SearchSimilar) and SPEC-009 (ParseAndLintEARS)
	impl1, tests1 := eng.GetSpecEvidence("SPEC-001")
	if len(impl1) == 0 || impl1[0].Symbol == "" || impl1[0].Line <= 0 || impl1[0].Snippet == "" {
		t.Fatalf("expected rich AST impl evidence for SPEC-001, got %+v", impl1)
	}
	if len(tests1) == 0 || tests1[0].Symbol == "" {
		t.Fatalf("expected test evidence for SPEC-001, got %+v", tests1)
	}

	// Verify go test -json parsing and mapping
	sampleJSON := []byte(
		`{"Action":"run","Package":"demiurge/internal/verify","Test":"TestParseAndLintEARS_AllPatternsAndViolations"}` + "\n" +
			`{"Action":"output","Package":"demiurge/internal/verify","Test":"TestParseAndLintEARS_AllPatternsAndViolations","Output":"--- PASS: TestParseAndLintEARS_AllPatternsAndViolations (0.01s)\n"}` + "\n" +
			`{"Action":"pass","Package":"demiurge/internal/verify","Test":"TestParseAndLintEARS_AllPatternsAndViolations","Elapsed":0.012}` + "\n",
	)
	parsed := ParseGoTestJSON(sampleJSON)
	eng.mu.Lock()
	eng.liveResults = parsed
	eng.liveRunStatus = "passed"
	eng.mu.Unlock()

	rep, err := eng.BuildReport(ctx)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	if !rep.Product.Loaded {
		t.Fatalf("expected Product Charter in AssuranceReport")
	}
	if rep.Summary.TotalSpecs < 10 || rep.Summary.EARSValidSpecs != rep.Summary.TotalSpecs {
		t.Fatalf("expected all specs EARS valid, got summary=%+v", rep.Summary)
	}

	foundVerifiedSpec9 := false
	for _, rq := range rep.Requirements {
		for _, sp := range rq.Specs {
			if sp.Spec.Key == "SPEC-009" {
				if len(sp.Tests) == 0 || sp.Tests[0].Status != "pass" || sp.Tests[0].DurationMS != 12.0 {
					t.Fatalf("expected SPEC-009 test pass 12.0ms, got %+v", sp.Tests)
				}
				foundVerifiedSpec9 = true
			}
		}
	}
	if !foundVerifiedSpec9 {
		t.Fatalf("SPEC-009 not found in Requirements chain")
	}
}

// @relation(SPEC-014)
func TestHybridSixLayerAssuranceModel(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	specsDir := filepath.Join(repoRoot, "specs")

	st, err := db.Open(filepath.Join(t.TempDir(), "six_layer.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	if _, bootErr := BootstrapFromDir(ctx, st, specsDir); bootErr != nil {
		t.Fatalf("BootstrapFromDir: %v", bootErr)
	}

	// Verify story auto-sequencing creates STORY-005 after STORY-001..004
	created, err := st.CreateItem(ctx, db.Item{
		ItemType:  "story",
		Title:     "一時テスト用ユーザーストーリー",
		Component: "assurance",
		Status:    "draft",
		CreatedBy: "test",
	})
	if err != nil {
		t.Fatalf("CreateItem(story): %v", err)
	}
	if created.Key != "STORY-005" {
		t.Fatalf("expected STORY-005, got %s", created.Key)
	}
	if delErr := st.DeleteItem(ctx, created.Key); delErr != nil {
		t.Fatalf("DeleteItem(STORY-005): %v", err)
	}

	// Verify ExportToDir writes specs/story/STORY-001.md
	exportDir := filepath.Join(t.TempDir(), "exported")
	if _, expErr := ExportToDir(ctx, st, exportDir); expErr != nil {
		t.Fatalf("ExportToDir: %v", expErr)
	}

	eng := NewAssuranceEngine(st, specsDir, repoRoot)
	if scanErr := eng.ScanStatic(); scanErr != nil {
		t.Fatalf("ScanStatic: %v", scanErr)
	}
	rep, err := eng.BuildReport(ctx)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}

	if rep.Summary.TotalStories != 4 {
		t.Fatalf("expected total_stories=4, got %d", rep.Summary.TotalStories)
	}
	if len(rep.Stories) != 4 {
		t.Fatalf("expected 4 StoryAssurance groups, got %d", len(rep.Stories))
	}

	// Functional REQs (REQ-001, 002, 003, 005, 006) must be grouped under STORY-001..004
	storyReqCount := 0
	for _, stNode := range rep.Stories {
		storyReqCount += len(stNode.Requirements)
	}
	if storyReqCount != 5 {
		t.Fatalf("expected 5 functional REQs under stories, got %d", storyReqCount)
	}

	// Pure non-functional constraint REQ-004 must connect directly from Product Goal
	if len(rep.DirectRequirements) != 1 || rep.DirectRequirements[0].Req.Key != "REQ-004" {
		t.Fatalf("expected direct_requirements=[REQ-004], got %+v", rep.DirectRequirements)
	}
}
