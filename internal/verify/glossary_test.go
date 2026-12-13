package verify

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"demiurge/internal/db"
)

// @relation(SPEC-011)
func TestGlossaryCompliance(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	specsDir := filepath.Join(repoRoot, "specs")

	glossary, err := LoadGlossary(specsDir)
	if err != nil {
		t.Fatalf("LoadGlossary failed: %v", err)
	}
	if len(glossary.Terms) < 8 {
		t.Fatalf("expected at least 8 glossary terms, got %d", len(glossary.Terms))
	}

	violations, err := CheckGlossaryCompliance(repoRoot, specsDir)
	if err != nil {
		t.Fatalf("CheckGlossaryCompliance failed: %v", err)
	}
	if len(violations) > 0 {
		for _, v := range violations {
			t.Errorf("glossary violation: %s", v.Message)
		}
	}
}

// @relation(SPEC-011)
func TestGlossaryViolationDetectionAndBootstrapSkip(t *testing.T) {
	tmp := t.TempDir()
	specsDir := filepath.Join(tmp, "specs")
	reqDir := filepath.Join(specsDir, "req")
	feDir := filepath.Join(tmp, "frontend", "src", "components")
	libDir := filepath.Join(tmp, "frontend", "src", "lib")
	for _, d := range []string{reqDir, feDir, libDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Missing glossary.md must return an error.
	if _, err := LoadGlossary(specsDir); err == nil {
		t.Fatal("expected error when glossary.md is missing")
	}

	glossaryMD := `---
version: 1.0.0
locale: ja-JP
spec_key: SPEC-011
terms:
  - id: nav_assurance
    preferred: 品質ダッシュボード
    deprecated:
      - Product & Assurance
    category: navigation
    help: "品質状況を表示します。"
forbidden_ui_terms:
  - Product & Assurance
  - ライブ検証を実行
---
# Glossary
`
	if err := os.WriteFile(filepath.Join(specsDir, "glossary.md"), []byte(glossaryMD), 0o644); err != nil {
		t.Fatal(err)
	}
	reqMD := `---
key: REQ-001
item_type: req
title: サンプル要件
component: ui
priority: 1
status: approved
---
本文
`
	if err := os.WriteFile(filepath.Join(reqDir, "REQ-001.md"), []byte(reqMD), 0o644); err != nil {
		t.Fatal(err)
	}

	// BootstrapFromDir must skip glossary.md without error.
	store, err := db.Open(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	if _, bootErr := BootstrapFromDir(context.Background(), store, specsDir); bootErr != nil {
		t.Fatalf("BootstrapFromDir should skip glossary.md, got err: %v", bootErr)
	}

	// Inject forbidden term into a Svelte file and verify violation detection.
	badSvelte := `<h2>Product &amp; Assurance</h2><button>ライブ検証を実行</button>`
	if writeErr := os.WriteFile(filepath.Join(feDir, "Bad.svelte"), []byte(badSvelte), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	if writeErr := os.WriteFile(filepath.Join(libDir, "glossary.ts"), []byte(`export const L = "品質ダッシュボード";`), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}

	violations, err := CheckGlossaryCompliance(tmp, specsDir)
	if err != nil {
		t.Fatalf("CheckGlossaryCompliance returned unexpected error: %v", err)
	}
	if len(violations) < 2 {
		t.Fatalf("expected at least 2 violations for forbidden terms, got %d: %+v", len(violations), violations)
	}
}
