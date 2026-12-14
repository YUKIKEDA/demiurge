package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"demiurge/internal/db"
	"demiurge/internal/verify"
)

const (
	// ProtocolVersion is the MCP JSON-RPC protocol revision advertised by this server.
	ProtocolVersion = "2024-11-05"
	// ServerName identifies the embedded Demiurge MCP server.
	ServerName = "demiurge"
	// ServerVersion is the embedded MCP server version.
	ServerVersion = "0.4.0"
)

// Server exposes Demiurge specs, traceability, and read-only verification tools via MCP (JSON-RPC 2.0).
// @relation(SPEC-008)
// @relation(SPEC-010)
type Server struct {
	Store     *db.Store
	Assurance *verify.AssuranceEngine
	SpecsDir  string
	RepoRoot  string
	ReadOnly  bool
}

// NewServer constructs a read-only MCP server backed by Demiurge's store and verification engine.
func NewServer(store *db.Store, assurance *verify.AssuranceEngine, specsDir, repoRoot string) *Server {
	if assurance == nil && store != nil {
		assurance = verify.NewAssuranceEngine(store, specsDir, repoRoot)
		_ = assurance.ScanStatic()
	}
	return &Server{
		Store:     store,
		Assurance: assurance,
		SpecsDir:  specsDir,
		RepoRoot:  repoRoot,
		ReadOnly:  true,
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	IdempotentHint  bool `json:"idempotentHint"`
}

type toolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations toolAnnotations `json:"annotations"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolCallResult struct {
	Content           []textContent `json:"content"`
	StructuredContent any           `json:"structuredContent,omitempty"`
	IsError           bool          `json:"isError,omitempty"`
}

// ServeStdio runs a line-delimited JSON-RPC 2.0 MCP server over stdin/stdout until EOF or ctx cancellation.
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)

	for sc.Scan() {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		resp := s.HandleJSON(ctx, []byte(line))
		if resp == nil {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

// ServeHTTP exposes a Streamable HTTP JSON-RPC 2.0 endpoint (POST) for MCP clients.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "failed to read request body"},
		})
		return
	}
	resp := s.HandleJSON(r.Context(), body)
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(resp)
}

// HandleJSON parses a single JSON-RPC 2.0 request and returns a response (or nil for notifications).
func (s *Server) HandleJSON(ctx context.Context, raw []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: fmt.Sprintf("parse error: %v", err)},
		}
	}
	if req.JSONRPC == "" {
		req.JSONRPC = "2.0"
	}
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"

	switch req.Method {
	case "initialize":
		proto := ProtocolVersion
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &initParams) == nil && initParams.ProtocolVersion != "" {
			proto = initParams.ProtocolVersion
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": proto,
				"capabilities": map[string]any{
					"tools":     map[string]any{"listChanged": false},
					"resources": map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":      ServerName,
					"version":   ServerVersion,
					"read_only": s.ReadOnly,
				},
			},
		}

	case "notifications/initialized", "notifications/cancelled":
		return nil

	case "ping":
		if isNotification {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": s.listTools()},
		}

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: fmt.Sprintf("invalid params: %v", err)},
			}
		}
		res, err := s.callTool(ctx, params.Name, params.Arguments)
		if err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: toolCallResult{
					Content: []textContent{{Type: "text", Text: err.Error()}},
					IsError: true,
				},
			}
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res}

	case "resources/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"resources": []map[string]any{
					{
						"uri":         "demiurge://charter",
						"name":        "Product Charter (specs/product.md)",
						"description": "Product vision, personas, design principles, and non-goals",
						"mimeType":    "application/json",
					},
					{
						"uri":         "demiurge://glossary",
						"name":        "Ubiquitous Language Glossary (specs/glossary.md)",
						"description": "Canonical Japanese UI terms and forbidden legacy terms",
						"mimeType":    "application/json",
					},
				},
			},
		}

	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: fmt.Sprintf("invalid params: %v", err)},
			}
		}
		res, err := s.readResource(params.URI)
		if err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: err.Error()},
			}
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res}

	default:
		if isNotification {
			return nil
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

func (s *Server) listTools() []toolDefinition {
	ro := toolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true}
	return []toolDefinition{
		{
			Name:        "get_spec_context",
			Description: "指定キー（STORY/REQ/SPEC/ADR/TASK）の本文・上下流リンク・EARS構文検証・実装/テスト証跡を取得する（Read-Only）",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key": map[string]any{"type": "string", "description": "対象キー (例: SPEC-009, REQ-001, STORY-001)"},
				},
				"required": []string{"key"},
			},
			Annotations: ro,
		},
		{
			Name:        "search_specs",
			Description: "SQLite FTS5 trigram で仕様・要件・ストーリー・ADRを全文検索する（Read-Only）",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "検索クエリ（日本語・記号対応）"},
					"limit": map[string]any{"type": "integer", "description": "最大取得件数（デフォルト: 10、最大: 50）"},
				},
				"required": []string{"query"},
			},
			Annotations: ro,
		},
		{
			Name:        "lint_ears",
			Description: "厳格 EARS 構文パーサーで受け入れ条件（事前条件・対象・事後条件）と曖昧表現を機械検証する（Read-Only）",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"spec_key": map[string]any{"type": "string", "description": "仕様キー (例: SPEC-009)"},
					"body_md":  map[string]any{"type": "string", "description": "検証対象の Markdown 本文"},
				},
				"required": []string{"spec_key", "body_md"},
			},
			Annotations: ro,
		},
		{
			Name:        "check_glossary",
			Description: "任意テキストをユビキタス言語辞書（specs/glossary.md）と照合し、禁止・非推奨表記と推奨表記を返す（Read-Only）",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "検査対象のテキスト（UI文言やドキュメント本文）"},
				},
				"required": []string{"text"},
			},
			Annotations: ro,
		},
		{
			Name:        "find_impacted_specs",
			Description: "変更ファイルパスまたはアイテムキーから影響を受ける STORY / REQ / SPEC / ADR および関連コード証跡を抽出する（Read-Only）",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file_or_key": map[string]any{"type": "string", "description": "変更ファイルパス (例: internal/verify/ears.go) またはアイテムキー (例: SPEC-009)"},
				},
				"required": []string{"file_or_key"},
			},
			Annotations: ro,
		},
		{
			Name:        "run_self_check",
			Description: "ワークスペース全体の @relation 構造整合・厳格 EARS 構文・ユビキタス言語辞書の一括検証を実行する（Read-Only）",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
			Annotations: ro,
		},
	}
}

func makeStructuredResult(payload any) (toolCallResult, error) {
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return toolCallResult{}, err
	}
	return toolCallResult{
		Content:           []textContent{{Type: "text", Text: string(b)}},
		StructuredContent: payload,
	}, nil
}

func (s *Server) callTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, error) {
	switch name {
	case "get_spec_context":
		return s.toolGetSpecContext(ctx, rawArgs)
	case "search_specs":
		return s.toolSearchSpecs(ctx, rawArgs)
	case "lint_ears":
		return s.toolLintEARS(rawArgs)
	case "check_glossary":
		return s.toolCheckGlossary(rawArgs)
	case "find_impacted_specs":
		return s.toolFindImpactedSpecs(ctx, rawArgs)
	case "run_self_check":
		return s.toolRunSelfCheck(ctx)
	default:
		return toolCallResult{}, fmt.Errorf("unknown tool: %s", name)
	}
}

// @relation(SPEC-008)
func (s *Server) toolGetSpecContext(ctx context.Context, rawArgs json.RawMessage) (toolCallResult, error) {
	if s.Store == nil {
		return toolCallResult{}, errors.New("store not initialized")
	}
	var args struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolCallResult{}, fmt.Errorf("invalid arguments: %w", err)
	}
	key := strings.ToUpper(strings.TrimSpace(args.Key))
	if key == "" {
		return toolCallResult{}, errors.New("key is required")
	}

	item, err := s.Store.GetItemByKey(ctx, key)
	if err != nil {
		return toolCallResult{}, fmt.Errorf("item %s not found: %w", key, err)
	}
	links, _ := s.Store.ListLinksForItem(ctx, item.ID)

	upstream := make([]db.Item, 0)
	adrs := make([]db.Item, 0)
	seenUp := make(map[string]struct{})
	for _, l := range links {
		if l.SourceID != item.ID {
			continue
		}
		target, getErr := s.Store.GetItemByID(ctx, l.TargetID)
		if getErr != nil {
			continue
		}
		if _, dup := seenUp[target.Key]; dup {
			continue
		}
		seenUp[target.Key] = struct{}{}
		if target.ItemType == "adr" || l.LinkType == "decided_by" {
			adrs = append(adrs, target)
		} else {
			upstream = append(upstream, target)
			// Also resolve parent STORY if target is a REQ.
			if target.ItemType == "req" {
				parentLinks, _ := s.Store.ListLinksForItem(ctx, target.ID)
				for _, pl := range parentLinks {
					if pl.SourceID == target.ID && pl.LinkType == "derives_from" {
						if story, stErr := s.Store.GetItemByID(ctx, pl.TargetID); stErr == nil {
							if _, sDup := seenUp[story.Key]; !sDup {
								seenUp[story.Key] = struct{}{}
								upstream = append(upstream, story)
							}
						}
					}
				}
			}
		}
	}

	downstream, _ := s.Store.TraceDown(ctx, item.Key)
	filteredDown := make([]db.Item, 0, len(downstream))
	for _, d := range downstream {
		if d.Key != item.Key {
			filteredDown = append(filteredDown, d)
		}
	}

	resp := map[string]any{
		"item":       item,
		"links":      links,
		"upstream":   upstream,
		"downstream": filteredDown,
		"adrs":       adrs,
	}
	if item.ItemType == "spec" {
		resp["ears"] = verify.ParseAndLintEARS(item.Key, item.BodyMD)
		if s.Assurance != nil {
			impls, tests := s.Assurance.GetSpecEvidence(item.Key)
			resp["implementations"] = impls
			resp["tests"] = tests
		}
	}
	if s.SpecsDir != "" {
		if charter, chErr := verify.LoadProductCharter(s.SpecsDir); chErr == nil && charter.Loaded {
			resp["product_charter"] = map[string]any{
				"name":       charter.Name,
				"tagline":    charter.Tagline,
				"purpose":    charter.Purpose,
				"principles": charter.Principles,
			}
		}
	}
	return makeStructuredResult(resp)
}

// @relation(SPEC-001)
func (s *Server) toolSearchSpecs(ctx context.Context, rawArgs json.RawMessage) (toolCallResult, error) {
	if s.Store == nil {
		return toolCallResult{}, errors.New("store not initialized")
	}
	var args struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolCallResult{}, fmt.Errorf("invalid arguments: %w", err)
	}
	q := strings.TrimSpace(args.Query)
	if q == "" {
		return toolCallResult{}, errors.New("query is required")
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	items, err := s.Store.SearchSimilar(ctx, q, limit)
	if err != nil {
		return toolCallResult{}, err
	}
	type hit struct {
		Key       string `json:"key"`
		ItemType  string `json:"item_type"`
		Title     string `json:"title"`
		Status    string `json:"status"`
		Component string `json:"component"`
		Excerpt   string `json:"excerpt"`
	}
	hits := make([]hit, 0, len(items))
	for _, it := range items {
		excerpt := strings.TrimSpace(it.BodyMD)
		runes := []rune(excerpt)
		if len(runes) > 200 {
			excerpt = string(runes[:200]) + "..."
		}
		hits = append(hits, hit{
			Key:       it.Key,
			ItemType:  it.ItemType,
			Title:     it.Title,
			Status:    it.Status,
			Component: it.Component,
			Excerpt:   excerpt,
		})
	}
	return makeStructuredResult(map[string]any{
		"query": q,
		"count": len(hits),
		"items": hits,
	})
}

// @relation(SPEC-009)
func (s *Server) toolLintEARS(rawArgs json.RawMessage) (toolCallResult, error) {
	var args struct {
		SpecKey string `json:"spec_key"`
		BodyMD  string `json:"body_md"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolCallResult{}, fmt.Errorf("invalid arguments: %w", err)
	}
	specKey := strings.TrimSpace(args.SpecKey)
	if specKey == "" {
		specKey = "SPEC-DRAFT"
	}
	res := verify.ParseAndLintEARS(specKey, args.BodyMD)
	return makeStructuredResult(res)
}

// @relation(SPEC-011)
func (s *Server) toolCheckGlossary(rawArgs json.RawMessage) (toolCallResult, error) {
	var args struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolCallResult{}, fmt.Errorf("invalid arguments: %w", err)
	}
	specsDir := s.SpecsDir
	if specsDir == "" {
		specsDir = filepath.Join(s.RepoRoot, "specs")
	}
	res, err := verify.CheckGlossaryText(specsDir, args.Text)
	if err != nil {
		return toolCallResult{}, err
	}
	return makeStructuredResult(res)
}

// @relation(SPEC-010)
func (s *Server) toolFindImpactedSpecs(ctx context.Context, rawArgs json.RawMessage) (toolCallResult, error) {
	if s.Store == nil {
		return toolCallResult{}, errors.New("store not initialized")
	}
	var args struct {
		FileOrKey string `json:"file_or_key"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolCallResult{}, fmt.Errorf("invalid arguments: %w", err)
	}
	target := strings.TrimSpace(args.FileOrKey)
	if target == "" {
		return toolCallResult{}, errors.New("file_or_key is required")
	}

	implByKey, testByKey, scanErr := verify.ScanRepoEvidence(s.RepoRoot)
	if scanErr != nil {
		implByKey = map[string][]verify.CodeEvidence{}
		testByKey = map[string][]verify.CodeEvidence{}
	}

	directKeys := make(map[string]struct{})
	mode := "file"

	// Check if input matches an existing item key first.
	upperTarget := strings.ToUpper(target)
	if item, getErr := s.Store.GetItemByKey(ctx, upperTarget); getErr == nil {
		mode = "key"
		directKeys[item.Key] = struct{}{}
	} else {
		normPath := filepath.ToSlash(strings.TrimPrefix(target, "./"))
		matchEv := func(ev verify.CodeEvidence) bool {
			evPath := filepath.ToSlash(strings.TrimPrefix(ev.File, "./"))
			return evPath == normPath ||
				strings.HasSuffix(evPath, "/"+normPath) ||
				strings.HasPrefix(evPath, strings.TrimSuffix(normPath, "/")+"/")
		}
		for k, list := range implByKey {
			for _, ev := range list {
				if matchEv(ev) {
					directKeys[k] = struct{}{}
					break
				}
			}
		}
		for k, list := range testByKey {
			for _, ev := range list {
				if matchEv(ev) {
					directKeys[k] = struct{}{}
					break
				}
			}
		}
	}

	impactedItems := make(map[string]db.Item)
	impactedFiles := make(map[string]struct{})
	impactedTests := make(map[string]struct{})

	// Expand upstream & downstream from all directly impacted keys.
	queue := make([]string, 0, len(directKeys))
	for k := range directKeys {
		queue = append(queue, k)
	}
	visited := make(map[string]struct{})
	for len(queue) > 0 {
		curKey := queue[0]
		queue = queue[1:]
		if _, seen := visited[curKey]; seen {
			continue
		}
		visited[curKey] = struct{}{}

		it, err := s.Store.GetItemByKey(ctx, curKey)
		if err != nil {
			continue
		}
		impactedItems[it.Key] = it

		for _, ev := range implByKey[it.Key] {
			impactedFiles[ev.File] = struct{}{}
		}
		for _, ev := range testByKey[it.Key] {
			impactedTests[ev.File] = struct{}{}
		}

		// Upstream links
		links, _ := s.Store.ListLinksForItem(ctx, it.ID)
		for _, l := range links {
			if l.SourceID == it.ID {
				if dst, dstErr := s.Store.GetItemByID(ctx, l.TargetID); dstErr == nil {
					if _, seen := visited[dst.Key]; !seen {
						queue = append(queue, dst.Key)
					}
				}
			}
		}
		// Downstream items
		downs, _ := s.Store.TraceDown(ctx, it.Key)
		for _, d := range downs {
			if _, seen := visited[d.Key]; !seen {
				queue = append(queue, d.Key)
			}
		}
	}

	directList := sortedKeys(directKeys)
	impactedList := make([]map[string]any, 0, len(impactedItems))
	itemKeys := make([]string, 0, len(impactedItems))
	for k := range impactedItems {
		itemKeys = append(itemKeys, k)
	}
	sort.Strings(itemKeys)
	for _, k := range itemKeys {
		it := impactedItems[k]
		impactedList = append(impactedList, map[string]any{
			"key":       it.Key,
			"item_type": it.ItemType,
			"title":     it.Title,
			"status":    it.Status,
			"component": it.Component,
		})
	}

	return makeStructuredResult(map[string]any{
		"query":          target,
		"mode":           mode,
		"direct_keys":    directList,
		"impacted_count": len(impactedList),
		"impacted_items": impactedList,
		"impl_files":     sortedKeys(impactedFiles),
		"test_files":     sortedKeys(impactedTests),
	})
}

// @relation(SPEC-010)
func (s *Server) toolRunSelfCheck(ctx context.Context) (toolCallResult, error) {
	if s.Store == nil {
		return toolCallResult{}, errors.New("store not initialized")
	}
	rep, err := verify.CheckLocalRepo(ctx, s.Store, s.RepoRoot)
	if err != nil {
		return toolCallResult{}, err
	}
	return makeStructuredResult(rep)
}

func (s *Server) readResource(uri string) (map[string]any, error) {
	specsDir := s.SpecsDir
	if specsDir == "" {
		specsDir = filepath.Join(s.RepoRoot, "specs")
	}
	switch uri {
	case "demiurge://charter":
		charter, err := verify.LoadProductCharter(specsDir)
		if err != nil {
			return nil, err
		}
		b, err := json.MarshalIndent(charter, "", "  ")
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      uri,
				"mimeType": "application/json",
				"text":     string(b),
			}},
		}, nil

	case "demiurge://glossary":
		glossary, err := verify.LoadGlossary(specsDir)
		if err != nil {
			return nil, err
		}
		b, err := json.MarshalIndent(glossary, "", "  ")
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      uri,
				"mimeType": "application/json",
				"text":     string(b),
			}},
		}, nil

	default:
		return nil, fmt.Errorf("unknown resource uri: %s", uri)
	}
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
