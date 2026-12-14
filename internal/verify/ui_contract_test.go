package verify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var githubSetupComponentFiles = []string{
	"frontend/src/components/GitHubSetupModal.svelte",
	"frontend/src/components/settings/AdminAuthSection.svelte",
	"frontend/src/components/settings/GitHubReposSection.svelte",
	"frontend/src/components/settings/AiCopilotSection.svelte",
}

func readJoinedFiles(t *testing.T, repoRoot string, relPaths ...string) string {
	t.Helper()
	var b strings.Builder
	for _, rel := range relPaths {
		data, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	return b.String()
}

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

// @relation(SPEC-014)
func TestSixLayerHybridGraphContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	layoutBytes, err := os.ReadFile(filepath.Join(repoRoot, "frontend", "src", "lib", "graphLayout.ts"))
	if err != nil {
		t.Fatalf("read graphLayout.ts: %v", err)
	}
	layoutSrc := string(layoutBytes)
	for _, token := range []string{"@relation(SPEC-014)", "User Story", "story:", "directReqsInput"} {
		if !strings.Contains(layoutSrc, token) {
			t.Errorf("graphLayout.ts missing required 6-layer token %q", token)
		}
	}
	if strings.Contains(layoutSrc, "GraphPerspective") {
		t.Errorf("graphLayout.ts should not retain removed GraphPerspective switcher")
	}

	graphBytes, err := os.ReadFile(filepath.Join(repoRoot, "frontend", "src", "components", "AssuranceGraph.svelte"))
	if err != nil {
		t.Fatalf("read AssuranceGraph.svelte: %v", err)
	}
	graphSrc := string(graphBytes)
	for _, token := range []string{"@relation(SPEC-014)", "storyByKey", "紐づく要件 (REQ)"} {
		if !strings.Contains(graphSrc, token) {
			t.Errorf("AssuranceGraph.svelte missing required 6-layer token %q", token)
		}
	}
	for _, removed := range []string{"ユーザー視点", "開発・検証視点", "perspectiveSwitch"} {
		if strings.Contains(graphSrc, removed) {
			t.Errorf("AssuranceGraph.svelte should not retain removed perspective UI %q", removed)
		}
	}
}

// @relation(SPEC-015)
func TestTraceMatrixFilterAndResponsiveContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	filterBytes, err := os.ReadFile(filepath.Join(repoRoot, "frontend", "src", "lib", "matrixFilter.ts"))
	if err != nil {
		t.Fatalf("read matrixFilter.ts: %v", err)
	}
	if !strings.Contains(string(filterBytes), "@relation(SPEC-015)") {
		t.Errorf("matrixFilter.ts missing @relation(SPEC-015)")
	}

	matrixBytes, err := os.ReadFile(filepath.Join(repoRoot, "frontend", "src", "components", "TraceMatrixTab.svelte"))
	if err != nil {
		t.Fatalf("read TraceMatrixTab.svelte: %v", err)
	}
	matrixSrc := string(matrixBytes)
	for _, token := range []string{
		"@relation(SPEC-015)",
		"matrix-filter-bar",
		"条件リセット",
		"sticky-col",
		"position: sticky",
		"@media (max-width: 860px)",
		"matrix-cards",
	} {
		if !strings.Contains(matrixSrc, token) {
			t.Errorf("TraceMatrixTab.svelte missing required token %q", token)
		}
	}
	if strings.Contains(matrixSrc, "ETag Polling対象") {
		t.Errorf("TraceMatrixTab.svelte must not retain duplicate GitHub repo setup form")
	}
	if !strings.Contains(matrixSrc, "onOpenGitHubSetup") {
		t.Errorf("TraceMatrixTab.svelte should link to unified GitHub setup modal via onOpenGitHubSetup")
	}
}

// @relation(SPEC-016)
func TestGitHubSetupModalAndSidebarContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	appBytes, err := os.ReadFile(filepath.Join(repoRoot, "frontend", "src", "App.svelte"))
	if err != nil {
		t.Fatalf("read App.svelte: %v", err)
	}
	appSrc := string(appBytes)
	if strings.Contains(appSrc, "GitHub 未設定") {
		t.Errorf("App.svelte must not contain legacy disabled label 'GitHub 未設定'")
	}
	for _, token := range []string{"@relation(SPEC-016)", "GitHubSetupModal", "githubSetup"} {
		if !strings.Contains(appSrc, token) {
			t.Errorf("App.svelte missing required GitHub setup token %q", token)
		}
	}

	modalSrc := readJoinedFiles(t, repoRoot, githubSetupComponentFiles...)
	for _, token := range []string{"@relation(SPEC-016)", "/api/github/repos", "/api/admin/status", "adminStatus.can_manage", "personal-method-tabs", "/api/ai/models"} {
		if !strings.Contains(modalSrc, token) {
			t.Errorf("GitHubSetupModal module missing required token %q", token)
		}
	}
	if strings.Contains(modalSrc, "$env:GITHUB_TOKEN") {
		t.Errorf("GitHubSetupModal module must not expose server env-var tutorials to regular users")
	}
}

// @relation(SPEC-017)
func TestFullAppShellLayoutContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	appBytes, err := os.ReadFile(filepath.Join(repoRoot, "frontend", "src", "App.svelte"))
	if err != nil {
		t.Fatalf("read App.svelte: %v", err)
	}
	appSrc := string(appBytes)
	if !strings.Contains(appSrc, "@relation(SPEC-017)") {
		t.Errorf("App.svelte missing @relation(SPEC-017)")
	}
	if strings.Contains(appSrc, "class:scrollable") {
		t.Errorf("App.svelte must not use class:scrollable on .tab-stage; all 5 tabs must manage internal scroll")
	}

	checks := []struct {
		relPath string
		tokens  []string
	}{
		{"frontend/src/components/SpecsRunnerTab.svelte", []string{"@relation(SPEC-017)", "specs-shell", "jobs-drawer"}},
		{"frontend/src/components/TraceMatrixTab.svelte", []string{"@relation(SPEC-017)", "matrix-shell", "min-width: 0", "overflow: auto"}},
		{"frontend/src/components/IntakeGrillTab.svelte", []string{"@relation(SPEC-017)", "intake-shell", "pane-scroll"}},
		{"frontend/src/components/StatsTreemapTab.svelte", []string{"@relation(SPEC-017)", "stats-shell", "pane-scroll"}},
		{"frontend/src/components/AssuranceGraph.svelte", []string{"graph-legend"}},
	}
	for _, c := range checks {
		b, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(c.relPath)))
		if err != nil {
			t.Fatalf("read %s: %v", c.relPath, err)
		}
		src := string(b)
		for _, tok := range c.tokens {
			if !strings.Contains(src, tok) {
				t.Errorf("%s missing required SPEC-017 token %q", c.relPath, tok)
			}
		}
	}
}

// @relation(SPEC-018)
func TestCopilotSDKAndAIChatContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	appBytes, err := os.ReadFile(filepath.Join(repoRoot, "frontend", "src", "App.svelte"))
	if err != nil {
		t.Fatalf("read App.svelte: %v", err)
	}
	appSrc := string(appBytes)
	for _, tok := range []string{"@relation(SPEC-018)", "AiChatPanel", "ai-chat-toggle-btn", "sidebar-copilot-btn"} {
		if !strings.Contains(appSrc, tok) {
			t.Errorf("App.svelte missing required SPEC-018 token %q", tok)
		}
	}

	modalSrc := readJoinedFiles(t, repoRoot, githubSetupComponentFiles...)
	for _, tok := range []string{"@relation(SPEC-018)", "/api/ai/config", "/api/ai/test", "copilot-sdk"} {
		if !strings.Contains(modalSrc, tok) {
			t.Errorf("GitHubSetupModal module missing required SPEC-018 token %q", tok)
		}
	}

	chatBytes, err := os.ReadFile(filepath.Join(repoRoot, "frontend", "src", "components", "AiChatPanel.svelte"))
	if err != nil {
		t.Fatalf("read AiChatPanel.svelte: %v", err)
	}
	chatSrc := string(chatBytes)
	for _, tok := range []string{"@relation(SPEC-018)", "/api/ai/chat", "ai-dock"} {
		if !strings.Contains(chatSrc, tok) {
			t.Errorf("AiChatPanel.svelte missing required SPEC-018 token %q", tok)
		}
	}
}

// @relation(SPEC-020)
func TestISO25010UsabilityContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	checks := []struct {
		relPaths []string
		tokens   []string
	}{
		{[]string{"frontend/src/app.css"}, []string{"color-scheme: dark", "::-webkit-scrollbar", ".col-resizer"}},
		{[]string{"frontend/src/components/AssuranceGraph.svelte"}, []string{"@relation(SPEC-020)", "zoomByStep(0.05)", "clampedDelta"}},
		{[]string{"frontend/src/components/TraceMatrixTab.svelte"}, []string{"@relation(SPEC-020)", "startColResize", "col-resizer-spec"}},
		{[]string{"frontend/src/components/ProductAssuranceTab.svelte"}, []string{"@relation(SPEC-020)", "filteredStories", "story-group-"}},
		{[]string{"frontend/src/components/SpecsRunnerTab.svelte"}, []string{"@relation(SPEC-020)", "specs-hierarchy-tree", "tree-story-"}},
		{githubSetupComponentFiles, []string{"@relation(SPEC-020)", "personal-method-tabs", "dynamic-model-section", "DELETE"}},
	}
	for _, c := range checks {
		src := readJoinedFiles(t, repoRoot, c.relPaths...)
		for _, tok := range c.tokens {
			if !strings.Contains(src, tok) {
				t.Errorf("%s missing required SPEC-020 token %q", strings.Join(c.relPaths, ", "), tok)
			}
		}
	}
}
