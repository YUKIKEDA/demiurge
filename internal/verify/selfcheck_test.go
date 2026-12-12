package verify

import (
	"context"
	"path/filepath"
	"testing"

	"demiurge/internal/db"
)

func TestMarkdownSpecsRoundTrip(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "rt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	// 実リポジトリの specs/ ディレクトリを取り込んで検証
	specsDir := filepath.Join("..", "..", "specs")
	n, err := BootstrapFromDir(ctx, st, specsDir)
	if err != nil {
		t.Fatalf("BootstrapFromDir: %v", err)
	}
	if n < 10 {
		t.Fatalf("expected >=10 bootstrapped items, got %d", n)
	}

	// 別ディレクトリへ ExportToDir し、再取り込みできることを検証
	exportDir := filepath.Join(t.TempDir(), "exported")
	expCount, err := ExportToDir(ctx, st, exportDir)
	if err != nil {
		t.Fatalf("ExportToDir: %v", err)
	}
	if expCount != n {
		t.Fatalf("exported %d != imported %d", expCount, n)
	}

	st2, err := db.Open(filepath.Join(t.TempDir(), "rt2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st2.Close() }()
	n2, err := BootstrapFromDir(ctx, st2, exportDir)
	if err != nil || n2 != n {
		t.Fatalf("re-bootstrap failed: n2=%d err=%v", n2, err)
	}
}
