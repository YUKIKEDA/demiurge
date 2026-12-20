package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// @relation(SPEC-023#AC-1, SPEC-023#AC-2, SPEC-023#AC-3, SPEC-023#AC-4)

func TestAnthropicClient_CompleteStreamAndListModels(t *testing.T) {
	var seenAPIKey, seenVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAPIKey = r.Header.Get("x-api-key")
		seenVersion = r.Header.Get("anthropic-version")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[{"id":"claude-sonnet-4-5","display_name":"Claude Sonnet 4.5"},{"id":"claude-opus-4-5","display_name":"Claude Opus 4.5"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["stream"] == true {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"こんに\"}}\n\n")
				_, _ = io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"ちは\"}}\n\n")
				_, _ = io.WriteString(w, "data: {\"type\":\"message_stop\"}\n\n")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"OK from Claude"}]}`)
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cl := &AnthropicClient{
		Endpoint: srv.URL,
		Token:    "sk-ant-test-key",
		Model:    "claude-sonnet-4-5",
	}
	if cl.Name() != "anthropic:claude-sonnet-4-5" {
		t.Fatalf("unexpected Name: %s", cl.Name())
	}

	got, err := cl.Complete(context.Background(), "PHASE:CHAT", "ping")
	if err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	if got != "OK from Claude" {
		t.Fatalf("unexpected Complete result: %q", got)
	}
	if seenAPIKey != "sk-ant-test-key" || seenVersion != anthropicAPIVersion {
		t.Fatalf("unexpected headers: key=%q version=%q", seenAPIKey, seenVersion)
	}

	var deltas []string
	streamed, err := cl.CompleteStream(context.Background(), "PHASE:CHAT", "ping", func(d string) error {
		deltas = append(deltas, d)
		return nil
	})
	if err != nil {
		t.Fatalf("CompleteStream failed: %v", err)
	}
	if streamed != "こんにちは" || strings.Join(deltas, "") != "こんにちは" {
		t.Fatalf("unexpected stream result: full=%q deltas=%v", streamed, deltas)
	}

	models, err := cl.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}
	if len(models) != 2 || models[0].ID != "claude-opus-4-5" || models[1].ID != "claude-sonnet-4-5" {
		t.Fatalf("unexpected models: %+v", models)
	}
}

func TestGeminiClient_CompleteStreamListModelsAndHeaderAuth(t *testing.T) {
	var seenKey string
	var seenQuery string
	var seenMimeType any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenKey = r.Header.Get("x-goog-api-key")
		seenQuery = r.URL.RawQuery
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1beta/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"models":[
				{"name":"models/gemini-2.5-pro","displayName":"Gemini 2.5 Pro","supportedGenerationMethods":["generateContent"]},
				{"name":"models/text-embedding-004","displayName":"Embedding","supportedGenerationMethods":["embedContent"]}
			]}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, ":generateContent"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if gc, ok := body["generationConfig"].(map[string]any); ok {
				seenMimeType = gc["responseMimeType"]
			} else {
				seenMimeType = nil
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"internal thought","thought":true},{"text":"Gemini OK"}]}}]}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, ":streamGenerateContent"):
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"A\"}]}}]}\n\n")
			_, _ = io.WriteString(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"B\"}]}}]}\n\n")
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cl := &GeminiClient{
		BaseURL: srv.URL + "/v1beta",
		Token:   "AIza-test-secret",
		Model:   "models/gemini-2.5-pro",
	}
	if cl.Name() != "gemini:gemini-2.5-pro" {
		t.Fatalf("unexpected Name: %s", cl.Name())
	}

	got, err := cl.Complete(context.Background(), "PHASE:CHAT", "hello")
	if err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	if got != "Gemini OK" {
		t.Fatalf("unexpected Complete result: %q", got)
	}
	if seenKey != "AIza-test-secret" {
		t.Fatalf("expected x-goog-api-key header, got %q", seenKey)
	}
	if strings.Contains(seenQuery, "key=") || strings.Contains(seenQuery, "AIza") {
		t.Fatalf("secret leaked into URL query: %q", seenQuery)
	}
	if seenMimeType != nil {
		t.Fatalf("expected no responseMimeType for PHASE:CHAT, got %v", seenMimeType)
	}

	_, err = cl.Complete(context.Background(), "PHASE:TRIAGE", "hello")
	if err != nil {
		t.Fatalf("Complete structured failed: %v", err)
	}
	if seenMimeType != "application/json" {
		t.Fatalf("expected application/json responseMimeType for PHASE:TRIAGE, got %v", seenMimeType)
	}

	var deltas []string
	streamed, err := cl.CompleteStream(context.Background(), "PHASE:CHAT", "hello", func(d string) error {
		deltas = append(deltas, d)
		return nil
	})
	if err != nil {
		t.Fatalf("CompleteStream failed: %v", err)
	}
	if streamed != "AB" || strings.Join(deltas, "") != "AB" {
		t.Fatalf("unexpected streamed output: %q %v", streamed, deltas)
	}

	models, err := cl.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}
	if len(models) != 1 || models[0].ID != "gemini-2.5-pro" {
		t.Fatalf("expected only generateContent model, got %+v", models)
	}
	if seenQuery != "pageSize=200" {
		t.Fatalf("expected pageSize=200 on ListModels, got %q", seenQuery)
	}

	// Ensure model IDs with reserved URL characters are path-escaped and cannot inject query parameters.
	cl.SetModel("gemini-2.5-pro?key=injected")
	if _, err := cl.Complete(context.Background(), "PHASE:CHAT", "escape-check"); err != nil {
		t.Fatalf("Complete with escaped model failed: %v", err)
	}
	if seenQuery != "" {
		t.Fatalf("expected empty query on escaped model path, got %q", seenQuery)
	}
}

func TestOpenAIHTTPClient_OmitsTemperatureForReasoningModels(t *testing.T) {
	var seenTemp bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, seenTemp = body["temperature"]
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer srv.Close()

	cl := &CopilotHTTPClient{
		ProviderID: "openai",
		Endpoint:   srv.URL + "/v1/chat/completions",
		Token:      "sk-test",
	}
	if cl.Name() != "openai:gpt-5" {
		t.Fatalf("unexpected Name: %s", cl.Name())
	}
	if _, err := cl.Complete(context.Background(), "PHASE:CHAT", "hi"); err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	if seenTemp {
		t.Fatalf("expected temperature omitted for openai gpt-5")
	}

	cl.SetModel("o3-mini")
	if _, err := cl.Complete(context.Background(), "PHASE:CHAT", "hi"); err != nil {
		t.Fatalf("Complete o3-mini failed: %v", err)
	}
	if seenTemp {
		t.Fatalf("expected temperature omitted for openai o3-mini")
	}

	cl.SetModel("gpt-4o")
	if _, err := cl.Complete(context.Background(), "PHASE:CHAT", "hi"); err != nil {
		t.Fatalf("Complete gpt-4o failed: %v", err)
	}
	if !seenTemp {
		t.Fatalf("expected temperature included for openai gpt-4o")
	}
}

func TestAgentCLIClients_CompleteWorkdirAndAgyModels(t *testing.T) {
	t.Run("antigravity-cli inline, large prompt file fallback, workdir, and models", func(t *testing.T) {
		var lastDir string
		var lastArgs []string
		var sawLargeFile bool
		agy := &AntigravityCLIClient{
			AgentCLIClient: &AgentCLIClient{
				Kind:    "antigravity-cli",
				CLIPath: "agy-mock",
				Model:   "gemini-4-carbon-medium",
				Exec: func(_ context.Context, dir, _ string, _ string, args ...string) (string, string, error) {
					lastDir = dir
					lastArgs = append([]string(nil), args...)
					if len(args) == 1 && args[0] == "models" {
						return "gemini-4-carbon-medium\tGemini Carbon (Medium)\nclaude-sonnet-5-5-high\tClaude Sonnet 5.5 (High)\n", "Fetching available models...\n", nil
					}
					for i, a := range args {
						if a == "--add-dir" && i+1 < len(args) {
							if _, err := os.Stat(filepath.Join(args[i+1], "prompt.md")); err == nil {
								sawLargeFile = true
							}
						}
					}
					return "agy output", "", nil
				},
			},
		}

		models, err := agy.ListModels(context.Background())
		if err != nil {
			t.Fatalf("ListModels failed: %v", err)
		}
		if len(models) != 2 || models[0].ID != "gemini-4-carbon-medium" || models[1].Name != "Claude Sonnet 5.5 (High)" {
			t.Fatalf("unexpected agy models: %+v", models)
		}

		out, err := agy.Complete(context.Background(), "PHASE:CHAT", "short")
		if err != nil || out != "agy output" {
			t.Fatalf("Complete failed: out=%q err=%v", out, err)
		}
		if !containsArgPair(lastArgs, "--model", "gemini-4-carbon-medium") {
			t.Fatalf("expected --model flag, got %v", lastArgs)
		}

		largePrompt := strings.Repeat("x", agyInlinePromptLimit+100)
		if _, err := agy.Complete(context.Background(), "PHASE:CHAT", largePrompt); err != nil {
			t.Fatalf("Complete large failed: %v", err)
		}
		if !sawLargeFile {
			t.Fatalf("expected large agy prompt to use temp prompt.md via --add-dir, args=%v", lastArgs)
		}

		workDir := t.TempDir()
		if _, err := agy.RunAgentInWorkdir(context.Background(), workDir, "implement spec"); err != nil {
			t.Fatalf("RunAgentInWorkdir failed: %v", err)
		}
		if lastDir != workDir || !containsArg(lastArgs, "--dangerously-skip-permissions") {
			t.Fatalf("unexpected workdir run: dir=%q args=%v", lastDir, lastArgs)
		}
	})

	for _, tc := range []struct {
		kind      string
		wantFlag  string
		wantAgent string
	}{
		{kind: "claude-cli", wantFlag: "--system-prompt", wantAgent: "--dangerously-skip-permissions"},
		{kind: "codex-cli", wantFlag: "read-only", wantAgent: "--full-auto"},
		{kind: "gemini-cli", wantFlag: "-p", wantAgent: "--yolo"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			var lastArgs []string
			var lastStdin string
			cl := &AgentCLIClient{
				Kind:    tc.kind,
				CLIPath: tc.kind + "-mock",
				Exec: func(_ context.Context, _ string, stdin string, _ string, args ...string) (string, string, error) {
					lastStdin = stdin
					lastArgs = append([]string(nil), args...)
					for i, a := range args {
						if a == "-o" && i+1 < len(args) {
							_ = os.WriteFile(args[i+1], []byte("from-output-file"), 0o600)
						}
					}
					return "from-stdout", "", nil
				},
			}
			got, err := cl.Complete(context.Background(), "SYS", "USR")
			if err != nil {
				t.Fatalf("Complete failed: %v", err)
			}
			if !containsArg(lastArgs, tc.wantFlag) {
				t.Fatalf("expected flag %q in %v", tc.wantFlag, lastArgs)
			}
			if lastStdin == "" {
				t.Fatalf("expected non-empty stdin for %s", tc.kind)
			}
			if tc.kind == "codex-cli" && got != "from-output-file" {
				t.Fatalf("expected codex output file content, got %q", got)
			}

			if _, err := cl.RunAgentInWorkdir(context.Background(), t.TempDir(), "do work"); err != nil {
				t.Fatalf("RunAgentInWorkdir failed: %v", err)
			}
			if !containsArg(lastArgs, tc.wantAgent) {
				t.Fatalf("expected agent flag %q in %v", tc.wantAgent, lastArgs)
			}
		})
	}
}

func TestConfigBuildDescribeSanitizeAndConcurrentSetModel(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")

	// Missing API key errors cleanly
	for _, p := range []string{"anthropic", "openai", "gemini"} {
		if _, _, err := BuildClientFromConfig(ProviderConfig{Provider: p}, ""); err == nil {
			t.Fatalf("expected error when %s API key is missing", p)
		}
	}

	// Build & sanitize all aliases
	cl, desc, err := BuildClientFromConfig(ProviderConfig{Provider: "agy", Model: "gemini-4-carbon-medium"}, "")
	if err != nil {
		t.Fatalf("BuildClientFromConfig agy failed: %v", err)
	}
	if desc.Provider != "antigravity-cli" || !desc.Configured {
		t.Fatalf("unexpected desc: %+v", desc)
	}
	if _, ok := cl.(ModelLister); !ok {
		t.Fatalf("expected AntigravityCLIClient to implement ModelLister")
	}

	san := SanitizeForPersistence(ProviderConfig{Provider: "claude", Model: "claude-sonnet-4-5", Token: "secret-key"})
	if san.Provider != "anthropic" || san.Token != "" {
		t.Fatalf("unexpected sanitized config: %+v", san)
	}

	// Concurrent SetModel + Name under -race
	anth := &AnthropicClient{Token: "sk-ant-x", Model: "m1"}
	gem := &GeminiClient{Token: "g-x", Model: "m1"}
	oai := &CopilotHTTPClient{ProviderID: "openai", Token: "o-x", Model: "m1"}
	cli := &AgentCLIClient{Kind: "claude-cli", Model: "m1"}
	if emptySDK := (&CopilotSDKClient{}); emptySDK.Name() != "github-copilot-sdk" {
		t.Fatalf("expected github-copilot-sdk without trailing colon, got %q", emptySDK.Name())
	}
	sdk := &CopilotSDKClient{Model: "m1"}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			m := "model-a"
			if idx%2 == 1 {
				m = "model-b"
			}
			for _, s := range []ModelSetter{anth, gem, oai, cli, sdk} {
				s.SetModel(m)
			}
			for _, c := range []Client{anth, gem, oai, cli, sdk} {
				_ = c.Name()
			}
		}(i)
	}
	wg.Wait()
}

func containsArg(args []string, target string) bool {
	for _, a := range args {
		if a == target {
			return true
		}
	}
	return false
}

func containsArgPair(args []string, flag, val string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == val {
			return true
		}
	}
	return false
}
