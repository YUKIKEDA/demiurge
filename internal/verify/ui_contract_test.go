package verify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @relation(SPEC-012)
func TestBrowserHistoryNavigationContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	navPath := filepath.Join(repoRoot, "frontend", "src", "lib", "navigation.ts")
	navBytes, err := os.ReadFile(navPath)
	if err != nil {
		t.Fatalf("read navigation.ts: %v", err)
	}
	navSrc := string(navBytes)
	for _, token := range []string{"@relation(SPEC-012)", "URLSearchParams", "parseRouteFromSearch", "buildSearchFromRoute"} {
		if !strings.Contains(navSrc, token) {
			t.Errorf("navigation.ts missing required token %q", token)
		}
	}

	appPath := filepath.Join(repoRoot, "frontend", "src", "App.svelte")
	appBytes, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatalf("read App.svelte: %v", err)
	}
	appSrc := string(appBytes)
	for _, token := range []string{"pushState", "popstate", "history.back", "history.forward", "戻る", "進む"} {
		if !strings.Contains(appSrc, token) {
			t.Errorf("App.svelte missing browser-history navigation token %q", token)
		}
	}
}

// @relation(SPEC-013)
func TestGraphInspectorAndViewportContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	graphPath := filepath.Join(repoRoot, "frontend", "src", "components", "AssuranceGraph.svelte")
	graphBytes, err := os.ReadFile(graphPath)
	if err != nil {
		t.Fatalf("read AssuranceGraph.svelte: %v", err)
	}
	graphSrc := string(graphBytes)

	// Inspector header must NOT contain redundant close (x) icon button.
	if strings.Contains(graphSrc, `<Icon name="x"`) {
		t.Errorf("AssuranceGraph.svelte must not contain redundant close (x) icon button in inspector")
	}
	// HTML node layer must NOT use CSS transform: scale() in non-comment lines.
	for _, line := range strings.Split(graphSrc, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "<!--") || strings.HasPrefix(trimmed, "/*") {
			continue
		}
		if strings.Contains(trimmed, "transform: scale(") || strings.Contains(trimmed, "scale({") {
			t.Errorf("AssuranceGraph.svelte must not use CSS transform: scale() on HTML node layer: %s", trimmed)
		}
	}
	for _, token := range []string{
		"@relation(SPEC-013)",
		"panel-right-close",
		"panel-right-open",
		"onInspectorResizeDown",
		"shouldWheelZoom",
		"projectRectToScreen",
		"Escape",
	} {
		if !strings.Contains(graphSrc, token) {
			t.Errorf("AssuranceGraph.svelte missing required token %q", token)
		}
	}

	vpPath := filepath.Join(repoRoot, "frontend", "src", "lib", "graphViewport.ts")
	vpBytes, err := os.ReadFile(vpPath)
	if err != nil {
		t.Fatalf("read graphViewport.ts: %v", err)
	}
	if !strings.Contains(string(vpBytes), "@relation(SPEC-013)") {
		t.Errorf("graphViewport.ts missing @relation(SPEC-013)")
	}
}
