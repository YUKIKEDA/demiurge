package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"demiurge/internal/db"
)

func setupTestMCPServer(t *testing.T) (*Server, string, string) {
	t.Helper()
	repoRoot := t.TempDir()
	specsDir := filepath.Join(repoRoot, "specs")
	if err := os.MkdirAll(specsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	productMD := `---
name: DemiurgeTest
version: "0.4.0"
purpose: "テスト用プロダクト方針"
principles:
  - "Single-Binary"
---
# Product
`
	glossaryMD := `---
version: "1.0"
locale: "ja"
spec_key: "SPEC-011"
identifier_rule: "ASCII"
terms:
  - id: "implCode"
    preferred: "実装コード"
    deprecated: ["実装ファイル"]
    category: "evidence"
    help: "対象仕様に紐づく実装コード"
forbidden_ui_terms:
  - "GitHub 未設定"
---
# Glossary
`
	if err := os.WriteFile(filepath.Join(specsDir, "product.md"), []byte(productMD), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(specsDir, "glossary.md"), []byte(glossaryMD), 0o600); err != nil {
		t.Fatal(err)
	}

	// Sample implementation + test files annotated with @relation(SPEC-001)
	if err := os.MkdirAll(filepath.Join(repoRoot, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	implSrc := "package pkg\n\n// @relation(SPEC-001)\nfunc ValidateInput() bool { return true }\n"
	testSrc := "package pkg\n\nimport \"testing\"\n\n// @relation(SPEC-001)\nfunc TestValidateInput(t *testing.T) {}\n"
	if err := os.WriteFile(filepath.Join(repoRoot, "pkg", "validator.go"), []byte(implSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "pkg", "validator_test.go"), []byte(testSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(t.TempDir(), "mcp.db")
	rwStore, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}

	ctx := context.Background()
	story, err := rwStore.CreateItem(ctx, db.Item{
		Key: "STORY-001", ItemType: "story", Title: "入力検証の安全運用", Component: "verify", Status: "approved", CreatedBy: "test",
		BodyMD: "開発者が安全に入力を検証できる。",
	})
	if err != nil {
		t.Fatal(err)
	}
	reqItem, err := rwStore.CreateItem(ctx, db.Item{
		Key: "REQ-001", ItemType: "req", Title: "入力検証要件", Component: "verify", Status: "approved", CreatedBy: "test",
		BodyMD: "すべての入力を検証すること。",
	})
	if err != nil {
		t.Fatal(err)
	}
	specItem, err := rwStore.CreateItem(ctx, db.Item{
		Key: "SPEC-001", ItemType: "spec", Title: "厳格な入力検証仕様", Component: "verify", Status: "approved", CreatedBy: "test",
		BodyMD: "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** 不正な入力を受け取ったとき\n- **対象:** 入力バリデーター\n- **事後条件:** HTTP 400 を返却する",
	})
	if err != nil {
		t.Fatal(err)
	}
	if linkErr := rwStore.CreateLink(ctx, reqItem.ID, story.ID, "derives_from", "test"); linkErr != nil {
		t.Fatal(linkErr)
	}
	if linkErr := rwStore.CreateLink(ctx, specItem.ID, reqItem.ID, "derives_from", "test"); linkErr != nil {
		t.Fatal(linkErr)
	}
	_ = rwStore.Close()

	// Re-open strictly read-only to prove MCP tools never mutate SQLite.
	roStore, err := db.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatalf("db.OpenReadOnly: %v", err)
	}
	t.Cleanup(func() { _ = roStore.Close() })

	srv := NewServer(roStore, nil, specsDir, repoRoot)
	return srv, dbPath, repoRoot
}

// @relation(SPEC-008)
func TestServeStdio_InitializeAndToolsList(t *testing.T) {
	srv, _, _ := setupTestMCPServer(t)

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON-RPC responses (notification ignored), got %d:\n%s", len(lines), out.String())
	}

	var initResp struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name     string `json:"name"`
				ReadOnly bool   `json:"read_only"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatalf("unmarshal initResp: %v", err)
	}
	if initResp.Result.ServerInfo.Name != "demiurge" || !initResp.Result.ServerInfo.ReadOnly {
		t.Fatalf("unexpected serverInfo: %+v", initResp.Result.ServerInfo)
	}

	var listResp struct {
		Result struct {
			Tools []toolDefinition `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatalf("unmarshal listResp: %v", err)
	}
	wantTools := map[string]bool{
		"get_spec_context":    false,
		"search_specs":        false,
		"lint_ears":           false,
		"check_glossary":      false,
		"find_impacted_specs": false,
		"run_self_check":      false,
	}
	for _, tl := range listResp.Result.Tools {
		if _, ok := wantTools[tl.Name]; ok {
			wantTools[tl.Name] = true
		}
		if !tl.Annotations.ReadOnlyHint {
			t.Fatalf("expected tool %s to be marked readOnlyHint=true", tl.Name)
		}
	}
	for name, seen := range wantTools {
		if !seen {
			t.Fatalf("missing expected MCP tool: %s", name)
		}
	}
}

// @relation(SPEC-010)
func TestMCPTools_AllSixReadOnlyTools(t *testing.T) {
	srv, dbPath, _ := setupTestMCPServer(t)

	infoBefore, err := os.Stat(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      name,
				"arguments": args,
			},
		})
		resp := srv.HandleJSON(context.Background(), payload)
		if resp == nil || resp.Error != nil {
			t.Fatalf("tool %s rpc error: %+v", name, resp)
		}
		res, ok := resp.Result.(toolCallResult)
		if !ok || res.IsError {
			t.Fatalf("tool %s failed: %+v", name, resp.Result)
		}
		b, _ := json.Marshal(res.StructuredContent)
		var out map[string]any
		if unmarshalErr := json.Unmarshal(b, &out); unmarshalErr != nil {
			t.Fatalf("tool %s structuredContent unmarshal: %v", name, unmarshalErr)
		}
		return out
	}

	// 1. get_spec_context
	ctxRes := call("get_spec_context", map[string]any{"key": "SPEC-001"})
	if ctxRes["item"] == nil || ctxRes["ears"] == nil {
		t.Fatalf("get_spec_context missing item or ears: %+v", ctxRes)
	}
	if impls, ok := ctxRes["implementations"].([]any); !ok || len(impls) != 1 {
		t.Fatalf("expected 1 implementation evidence, got: %+v", ctxRes["implementations"])
	}

	// 2. search_specs
	searchRes := call("search_specs", map[string]any{"query": "入力検証"})
	if int(searchRes["count"].(float64)) == 0 {
		t.Fatalf("expected search_specs hits, got: %+v", searchRes)
	}

	// 3. lint_ears
	lintRes := call("lint_ears", map[string]any{
		"spec_key": "SPEC-999",
		"body_md":  "## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **事前条件:** リクエストを受信したとき\n- **対象:** サーバー\n- **事後条件:** HTTP 200 を返す",
	})
	if lintRes["valid"] != true {
		t.Fatalf("expected valid EARS lint, got: %+v", lintRes)
	}

	// 4. check_glossary
	glossRes := call("check_glossary", map[string]any{
		"text": "この画面には 実装ファイル と GitHub 未設定 が含まれます",
	})
	if glossRes["valid"] != false || int(glossRes["issue_count"].(float64)) < 2 {
		t.Fatalf("expected glossary violations, got: %+v", glossRes)
	}

	// 5. find_impacted_specs (by file path)
	impactRes := call("find_impacted_specs", map[string]any{
		"file_or_key": "pkg/validator.go",
	})
	if impactRes["mode"] != "file" || int(impactRes["impacted_count"].(float64)) < 3 {
		t.Fatalf("expected SPEC-001 -> REQ-001 -> STORY-001 impact chain, got: %+v", impactRes)
	}

	// 6. run_self_check
	scRes := call("run_self_check", map[string]any{})
	if scRes["all_passed"] != true {
		t.Fatalf("expected self-check to pass, got: %+v", scRes)
	}

	// Verify DB file was not modified by any read-only MCP tool call
	infoAfter, err := os.Stat(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if !infoBefore.ModTime().Equal(infoAfter.ModTime()) || infoBefore.Size() != infoAfter.Size() {
		t.Fatalf("expected DB file to remain untouched in read-only MCP mode")
	}
}

func TestServeHTTP_StreamableEndpoint(t *testing.T) {
	srv, _, _ := setupTestMCPServer(t)
	body := bytes.NewBufferString(`{"jsonrpc":"2.0","id":7,"method":"ping"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/mcp", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"id":7`) {
		t.Fatalf("unexpected HTTP MCP response: %s", rec.Body.String())
	}
}
