package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Client はAIモデル呼び出しの抽象インターフェース（Copilot SDK / CLI / Mockを差し替え可能）
type Client interface {
	Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error)
	Name() string
}

// @relation(SPEC-003)
// CompleteJSON はAIにJSON構造化出力を強制し、パース失敗時はエラー内容を返して最大maxRetries回リトライする
func CompleteJSON[T any](ctx context.Context, client Client, systemPrompt, userPrompt string, maxRetries int) (T, error) {
	var zero T
	if maxRetries < 0 {
		maxRetries = 0
	}

	prompt := userPrompt
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		raw, err := client.Complete(ctx, systemPrompt, prompt)
		if err != nil {
			return zero, fmt.Errorf("ai complete (attempt %d): %w", attempt+1, err)
		}

		cleaned := extractJSON(raw)
		var out T
		if err := json.Unmarshal([]byte(cleaned), &out); err != nil {
			lastErr = err
			prompt = fmt.Sprintf(
				"%s\n\n[JSON PARSE ERROR on previous response]\nError: %v\nPrevious output:\n%s\n\nReturn ONLY a single valid JSON object matching the required schema with no markdown fences or commentary.",
				userPrompt, err, truncate(raw, 800),
			)
			continue
		}
		return out, nil
	}
	return zero, fmt.Errorf("structured JSON output failed after %d retries: %w", maxRetries, lastErr)
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end != -1 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexAny(s, "{[")
	if start > 0 {
		s = s[start:]
	}
	end := strings.LastIndexAny(s, "}]")
	if end != -1 && end < len(s)-1 {
		s = s[:end+1]
	}
	return strings.TrimSpace(s)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// NewDefaultClient は環境変数に応じて公式 CopilotSDKClient / HTTP / CLI / MockClient を返す
func NewDefaultClient() Client {
	if os.Getenv("COPILOT_SDK") == "1" || os.Getenv("COPILOT_CLI_PATH") != "" || os.Getenv("COPILOT_CLI_URL") != "" {
		return NewCopilotSDKClientFromEnv()
	}
	if cmd := os.Getenv("COPILOT_CLI_CMD"); cmd != "" {
		return &CLIClient{Command: cmd}
	}
	if apiURL := os.Getenv("COPILOT_API_URL"); apiURL != "" {
		token := os.Getenv("COPILOT_API_KEY")
		if token == "" {
			token = os.Getenv("GITHUB_TOKEN")
		}
		model := os.Getenv("COPILOT_MODEL")
		if model == "" {
			model = "gpt-4o"
		}
		return &CopilotHTTPClient{
			Endpoint: apiURL,
			Token:    token,
			Model:    model,
			HTTP:     &http.Client{Timeout: 60 * time.Second},
		}
	}
	return &MockClient{}
}

// CopilotHTTPClient はGitHub Copilot SDK / OpenAI互換Chat Completionsエンドポイントへ接続する
type CopilotHTTPClient struct {
	ProviderID string // optional canonical provider id ("openai" or empty for "http")
	Endpoint   string
	Token      string
	Model      string
	HTTP       *http.Client

	mu sync.RWMutex
}

func (c *CopilotHTTPClient) getModel() string {
	c.mu.RLock()
	m := strings.TrimSpace(c.Model)
	c.mu.RUnlock()
	if m == "" {
		if NormalizeProvider(c.ProviderID) == "openai" {
			return "gpt-5"
		}
		return "gpt-4o"
	}
	return m
}

// SetModel updates the active HTTP model in a thread-safe manner.
func (c *CopilotHTTPClient) SetModel(model string) {
	m := strings.TrimSpace(model)
	if m == "" {
		return
	}
	c.mu.Lock()
	c.Model = m
	c.mu.Unlock()
}

func (c *CopilotHTTPClient) supportsTemperature(model string) bool {
	if NormalizeProvider(c.ProviderID) != "openai" {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(model))
	for _, prefix := range []string{"o1", "o3", "o4", "gpt-5", "codex"} {
		if strings.HasPrefix(lower, prefix) {
			return false
		}
	}
	return true
}

func (c *CopilotHTTPClient) Name() string {
	model := c.getModel()
	if NormalizeProvider(c.ProviderID) == "openai" {
		return "openai:" + model
	}
	return "copilot-http:" + model
}

func (c *CopilotHTTPClient) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	model := c.getModel()
	payload := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	if c.supportsTemperature(model) {
		payload["temperature"] = 0.2
	}
	if !strings.Contains(systemPrompt, "PHASE:CHAT") && strings.TrimSpace(systemPrompt) != "ping" {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("copilot endpoint %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty choices from copilot endpoint")
	}
	return parsed.Choices[0].Message.Content, nil
}

// CLIClient はローカルのCopilot SDK/CLIラッパーコマンドへ標準入力でJSONプロンプトを渡すアダプタ
type CLIClient struct {
	Command string
}

func (c *CLIClient) Name() string { return "copilot-cli" }

func (c *CLIClient) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	parts := strings.Fields(c.Command)
	if len(parts) == 0 {
		return "", fmt.Errorf("empty COPILOT_CLI_CMD")
	}
	cmd := exec.CommandContext(ctx, parts[0], parts[1:]...)
	in, _ := json.Marshal(map[string]string{
		"system": systemPrompt,
		"user":   userPrompt,
	})
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("copilot cli failed: %w (%s)", err, truncate(string(out), 300))
	}
	return string(out), nil
}

// MockClient はオフライン・開発検証用の決定論的AIモック（Triage / Grill / Draft / Semantic Verify対応）
type MockClient struct{}

func (m *MockClient) Name() string { return "mock-copilot-sdk" }

func (m *MockClient) Complete(_ context.Context, systemPrompt, userPrompt string) (string, error) {
	switch {
	case strings.Contains(systemPrompt, "PHASE:CHAT"):
		topic := extractFirstLine(userPrompt, 80)
		return fmt.Sprintf(
			"### 現在のコンテキストに基づく分析（オフライン検証モード）\n\n"+
				"ご質問「%s」を受け付けました。\n\n"+
				"- **確認ポイント**: 対象アイテムの受け入れ条件（EARS 3要素: 事前条件・対象・事後条件）と `@relation` による実装・テスト紐づけの整合を確認してください。\n"+
				"- **次のアクション**: 右上の「設定」または左下プロバイダ表示を開くと、GitHub Copilot / Claude / Codex / Gemini などの AI プロバイダへ切り替えて実モデル推論を実行できます。",
			topic,
		), nil

	case strings.Contains(systemPrompt, "PHASE:TRIAGE"):
		title := extractFirstLine(userPrompt, 36)
		resp := TriageOutput{
			SuggestedType: "story",
			Component:     inferComponent(userPrompt),
			Summary:       fmt.Sprintf("入力内容「%s」を分析しました。まずユーザー価値軸（User Story）を確定し、それに紐づく要件(REQ)・外部仕様(SPEC)へ展開します。", title),
			Conflicts:     []ConflictHint{},
			Questions: []GrillQuestion{
				{
					ID:          "Q1",
					Category:    "価値軸 / User Story",
					Question:    "この要望で誰のどんな価値（User Story）を実現しますか？",
					Options:     []string{"新規 User Story を起票し、価値軸→要件→仕様の3層で一貫登録する", "既存 User Story の配下に要件・仕様を追加する", "既存仕様の異常系・権限境界のみを拡張する"},
					Recommended: "新規 User Story を起票し、価値軸→要件→仕様の3層で一貫登録する",
				},
				{
					ID:          "Q2",
					Category:    "異常系・エラー処理",
					Question:    "タイムアウトや処理失敗時のリトライ上限・終了動作はどのように定義しますか？",
					Options:     []string{"最大3回リトライし、失敗時はエラー終了（終了コード1）", "リトライせず即座にフォールバック値を使用", "指数バックオフで最大5回リトライして警告ログ出力"},
					Recommended: "最大3回リトライし、失敗時はエラー終了（終了コード1）",
				},
				{
					ID:          "Q3",
					Category:    "権限・セキュリティ",
					Question:    "この設定や操作の変更権限はどのロールに限定しますか？",
					Options:     []string{"管理者ロールのみ変更可能（一般ユーザーは閲覧のみ）", "全ログインユーザーが変更可能", "ローカル設定ファイル経由のみ許可"},
					Recommended: "管理者ロールのみ変更可能（一般ユーザーは閲覧のみ）",
				},
			},
		}
		b, _ := json.Marshal(resp)
		return string(b), nil

	case strings.Contains(systemPrompt, "PHASE:GRILL"):
		// 2往復目以降はドラフト生成可能にする
		turnReady := strings.Contains(userPrompt, "TURN_COUNT: 2") || strings.Contains(userPrompt, "TURN_COUNT: 3") || strings.Contains(userPrompt, "FORCE_FINISH: true")
		resp := GrillTurnOutput{
			Summary:      "回答内容を反映しました。",
			ReadyToDraft: turnReady,
			Questions:    []GrillQuestion{},
		}
		if !turnReady {
			resp.Questions = []GrillQuestion{
				{
					ID:          "Q3",
					Category:    "境界値・性能要件",
					Question:    "1回あたりのタイムアウト閾値とログ出力レベルはいかがしますか？",
					Options:     []string{"タイムアウト5秒、失敗時にWARN/ERRORログ出力", "タイムアウト30秒、デバッグログのみ", "設定ファイルで可変（デフォルト5秒）"},
					Recommended: "タイムアウト5秒、失敗時にWARN/ERRORログ出力",
				},
			}
		} else {
			resp.Summary = "必要な仕様条件が揃いました。EARS記法の仕様ドラフトを生成できます。"
		}
		b, _ := json.Marshal(resp)
		return string(b), nil

	case strings.Contains(systemPrompt, "PHASE:UPSTREAM"):
		comp := inferComponent(userPrompt)
		topic := extractFirstLine(userPrompt, 42)
		for _, line := range strings.Split(userPrompt, "\n") {
			if strings.HasPrefix(line, "SOURCE_TEXT:") {
				continue
			}
			t := strings.TrimSpace(line)
			if t != "" && !strings.HasPrefix(t, "SOURCE_") && !strings.HasPrefix(t, "PRODUCT_") && !strings.HasPrefix(t, "EXISTING_") && !strings.HasPrefix(t, "SIMILAR_") && !strings.HasPrefix(t, "-") {
				topic = t
				if len([]rune(topic)) > 36 {
					topic = string([]rune(topic)[:36])
				}
				break
			}
		}
		if topic == "" {
			topic = "上流価値診断からの改善提案"
		}
		resp := UpstreamCascadeOutput{
			Summary: fmt.Sprintf("「%s」を起点に、戦略見直し案・STORY・REQ・厳格 EARS SPEC ドラフトを生成しました。", topic),
			StrategyProposal: StrategyReviewProposal{
				Action:            "update",
				ThemeKey:          "THEME-CORE",
				Title:             topic + " に関する価値提供強化",
				Rationale:         "現場の声・価値診断ギャップに基づき、検証可能な受け入れ条件と段階的保証を強化する。",
				SuggestedPriority: 2,
				NonGoalConflicts:  []NonGoalConflict{},
			},
			Items: []UpstreamDraftItem{
				{
					TempID:    "T1",
					ItemType:  "story",
					Title:     topic + " を迷わず達成できる",
					Component: comp,
					Priority:  2,
					BodyMD:    fmt.Sprintf("## ユーザーストーリー\n- **対象ユーザー:** プロダクトオーナー / 開発者\n- **達成したいこと:** %s\n- **提供価値:** 現場の課題と戦略テーマを直結させ、検証可能な品質保証へ繋げる", topic),
				},
				{
					TempID:    "T2",
					ItemType:  "req",
					Title:     topic + " の業務要件",
					Component: comp,
					Priority:  2,
					BodyMD:    fmt.Sprintf("## 業務要件\n%s に対して、根拠・受け入れ条件・権限境界を明確化する。", topic),
				},
				{
					TempID:    "T3",
					ItemType:  "spec",
					Title:     topic + "（厳格 EARS 仕様）",
					Component: comp,
					Priority:  2,
					BodyMD: "## 受け入れ条件 (EARS)\n\n" +
						"### AC-1 (Event-driven)\n- **事前条件:** ユーザーが対象ワークフローを実行したとき\n- **対象:** 品質保証エンジン\n- **事後条件:** 検証結果を構造化 JSON で返却し履歴へ記録する\n\n" +
						"### AC-2 (Unwanted behavior)\n- **事前条件:** 入力データに構文違反または必須項目不足があるとき\n- **対象:** 品質保証エンジン\n- **事後条件:** HTTP 400 と具体的な違反箇所を返却して登録を拒否する",
				},
			},
			Links: []DraftLink{
				{FromTempID: "T2", ToRef: "T1", LinkType: "derives_from"},
				{FromTempID: "T3", ToRef: "T2", LinkType: "derives_from"},
			},
			GitHubIssues: []GitHubIssueProposal{
				{
					Title:        "[Upstream] " + topic,
					Body:         "上流価値診断・現場の声パイプラインにより起票された実装タスク案です。",
					Labels:       []string{"enhancement", comp},
					LinkedTempID: "T3",
				},
			},
		}
		b, _ := json.Marshal(resp)
		return string(b), nil

	case strings.Contains(systemPrompt, "PHASE:MARKET_SIGNAL"):
		wlTarget := ""
		wlName := "競合ウォッチ"
		for _, line := range strings.Split(userPrompt, "\n") {
			if strings.HasPrefix(line, "TARGET:") {
				wlTarget = strings.TrimSpace(strings.TrimPrefix(line, "TARGET:"))
			} else if strings.HasPrefix(line, "WATCHLIST_NAME:") {
				wlName = strings.TrimSpace(strings.TrimPrefix(line, "WATCHLIST_NAME:"))
			}
		}
		srcURL := "https://github.com/YUKIKEDA/demiurge"
		if strings.HasPrefix(wlTarget, "http://") || strings.HasPrefix(wlTarget, "https://") {
			srcURL = wlTarget
		} else if strings.Contains(wlTarget, "/") && !strings.Contains(wlTarget, " ") {
			srcURL = "https://github.com/" + wlTarget
		}
		resp := MarketSignalExtractionOutput{
			Signals: []ExtractedMarketSignal{
				{
					Title:     fmt.Sprintf("%s: EARS自動検証・CLI証跡エクスポートの動向", wlName),
					Summary:   fmt.Sprintf("監視対象「%s」に関連して、AI支援仕様レビューと構造化証跡エクスポートの需要が高まっています。", wlTarget),
					SourceURL: srcURL,
				},
			},
		}
		b, _ := json.Marshal(resp)
		return string(b), nil

	case strings.Contains(systemPrompt, "PHASE:VALUE_DIAGNOSIS"):
		resp := ValueDiagnosisOutput{
			Summary: "一次情報（現場の声）と市場シグナル・現行仕様を突き合わせた結果、コアの機械検証は強固である一方、証跡の外部共有と異常系カバレッジに改善余地があります。",
			Strengths: []string{
				"単一バイナリでの厳格 EARS 検証と @relation 実測テスト証跡の自動紐づけ",
				"Outbound-Only ETag Polling による閉域環境対応",
			},
			Gaps: []DiagnosisGap{
				{
					ID:                "GAP-1",
					Title:             "監査向け証跡レポートのワンクリック出力",
					Description:       "現場の声・市場動向の双方で、検証結果を外部共有可能な形式で出力するニーズが高い。",
					Severity:          "high",
					EvidenceRefs:      []string{"customer_voice", "market_signal"},
					RecommendedAction: "上流ドラフト生成パイプラインへ送り、STORY・REQ・厳格 EARS SPEC として起票する",
					SuggestedPrompt:   "検証結果と受け入れ条件の証跡を監査向けにエクスポートできる機能を追加したい",
				},
				{
					ID:                "GAP-2",
					Title:             "オフライン検証時の設定エラー検知強化",
					Description:       "閉域環境での設定ミスを早期検知する診断ガイドが不足している。",
					Severity:          "medium",
					EvidenceRefs:      []string{"CURRENT_PRODUCT_STATE"},
					RecommendedAction: "設定検証用の SPEC ドラフトを作成し、テスト保証を紐づける",
					SuggestedPrompt:   "オフライン検証時に設定不備を事前検知して具体的な修正箇所を提示したい",
				},
			},
			ObsolescenceRisks: []string{
				"他ツールの AI 仕様レビュー自動化に対抗するため、厳格 EARS と実測テスト証跡の差別化維持が必要",
			},
			NonGoalBoundaries: []string{
				"汎用カンバン・チケット管理ツール化（Jira クローン）は non_goals により対象外を維持",
			},
		}
		b, _ := json.Marshal(resp)
		return string(b), nil

	case strings.Contains(systemPrompt, "PHASE:DRAFT"):
		comp := inferComponent(userPrompt)
		compLabel := featureLabelJa(comp)
		topic := extractCleanTopic(userPrompt, 34)
		if topic == "" {
			topic = "対象機能の制御仕様"
		}
		resp := DraftOutput{
			Items: []DraftItem{
				{
					TempID:    "T1",
					ItemType:  "story",
					Title:     topic + "を安全かつ確実に運用できる",
					Component: comp,
					Priority:  2,
					BodyMD:    fmt.Sprintf("## ユーザーストーリー\n- **対象ユーザー:** 開発者・運用管理者\n- **達成したいこと:** %s\n- **提供価値:** 異常系や権限境界の曖昧さを排除し、安心して運用できる品質を担保する", topic),
				},
				{
					TempID:    "T2",
					ItemType:  "req",
					Title:     topic + "の業務要件",
					Component: comp,
					Priority:  2,
					BodyMD:    fmt.Sprintf("## 背景・目的\n%s\n\n## 対象範囲\n- 機能領域: %s\n- 異常系のリトライ・権限境界を明確化する", topic, compLabel),
				},
				{
					TempID:    "T3",
					ItemType:  "spec",
					Title:     topic + "（外部仕様・AC）",
					Component: comp,
					Priority:  2,
					BodyMD: "## 受け入れ条件 (EARS)\n\n" +
						"### AC-1 (Event-driven)\n- **事前条件:** 対象処理を開始したとき\n- **対象:** 設定サービス\n- **事後条件:** 設定されたパラメータを検証して適用する\n\n" +
						"### AC-2 (Unwanted behavior)\n- **事前条件:** 処理が5秒でタイムアウトしたとき\n- **対象:** 設定サービス\n- **事後条件:** 最大3回リトライし、すべて失敗した時点でエラーログを出力して終了コード1で終了する\n\n" +
						"### AC-3 (State-driven)\n- **事前条件:** 管理者以外のユーザーが変更操作を要求している状態\n- **対象:** 設定サービス\n- **事後条件:** HTTP 403で拒否する",
				},
				{
					TempID:    "T4",
					ItemType:  "adr",
					Title:     "リトライ方針とエラー終了コードの決定",
					Component: comp,
					Priority:  3,
					BodyMD:    "## 決定事項\n固定3回リトライ＋終了コード1を採用する。\n\n## 理由\n一時的なI/O遅延を吸収しつつ、設定破損時にサイレントフォールバックさせないため。",
				},
			},
			Links: []DraftLink{
				{FromTempID: "T2", ToRef: "T1", LinkType: "derives_from"},
				{FromTempID: "T3", ToRef: "T2", LinkType: "derives_from"},
				{FromTempID: "T3", ToRef: "T4", LinkType: "decided_by"},
			},
		}
		b, _ := json.Marshal(resp)
		return string(b), nil

	case strings.Contains(systemPrompt, "PHASE:SEMANTIC_VERIFY"):
		verdict := "consistent"
		summary := "PR差分と受け入れ条件(AC)の整合を確認しました。"
		acResults := []SemanticACCheck{
			{ACID: "AC-1", Status: "pass", File: "internal/config/loader.go", Line: 24, TestFunc: "TestLoadConfig_Success", Reason: "正常系の読み込み・適用処理とテストを確認"},
			{ACID: "AC-2", Status: "pass", File: "internal/config/loader.go", Line: 48, TestFunc: "TestLoadConfig_RetryTimeout", Reason: "3回リトライおよびタイムアウト時のエラー返却を確認"},
		}
		undoc := []string{}
		if strings.Contains(userPrompt, "os.Exit(2)") || strings.Contains(userPrompt, "exit code 2") {
			verdict = "inconsistent"
			summary = "AC-2の終了コード仕様（1）と実装（2）に不整合があります。"
			acResults[1].Status = "fail"
			acResults[1].Reason = "仕様では終了コード1だが、PR差分では os.Exit(2) が呼ばれている"
		}
		if strings.Contains(userPrompt, "DEBUG_BYPASS") {
			if verdict == "consistent" {
				verdict = "warning"
				summary = "仕様未記載の変更が検出されました。"
			}
			undoc = append(undoc, "環境変数 DEBUG_BYPASS による認証スキップが仕様書に記載されていません")
		}
		resp := SemanticVerifyOutput{
			Verdict:             verdict,
			Summary:             summary,
			ACChecks:            acResults,
			UndocumentedChanges: undoc,
		}
		b, _ := json.Marshal(resp)
		return string(b), nil
	}

	return `{"status":"ok"}`, nil
}

func extractFirstLine(s string, maxRunes int) string {
	idx := strings.Index(s, "RAW_INPUT:")
	if idx != -1 {
		s = strings.TrimSpace(s[idx+len("RAW_INPUT:"):])
	}
	if nl := strings.IndexByte(s, '\n'); nl != -1 {
		s = s[:nl]
	}
	runes := []rune(strings.TrimSpace(s))
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	if len(runes) == 0 {
		return "新規要望"
	}
	return string(runes)
}

func extractCleanTopic(s string, maxRunes int) string {
	idx := strings.Index(s, "RAW_INPUT:")
	if idx != -1 {
		s = strings.TrimSpace(s[idx+len("RAW_INPUT:"):])
	}
	if nl := strings.IndexByte(s, '\n'); nl != -1 {
		s = s[:nl]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "新規要望"
	}
	if cut := strings.IndexAny(s, "。、"); cut > 0 {
		if utf8Len := len([]rune(s[:cut])); utf8Len >= 6 && utf8Len <= maxRunes {
			return strings.TrimSpace(s[:cut])
		}
	}
	runes := []rune(s)
	if len(runes) > maxRunes {
		return strings.TrimRight(string(runes[:maxRunes]), "、。・ ")
	}
	return s
}

func featureLabelJa(comp string) string {
	switch strings.ToLower(strings.TrimSpace(comp)) {
	case "verify", "assurance", "github", "github-sync":
		return "品質検証・保証"
	case "ui", "web-ui":
		return "UI・操作性"
	case "ai":
		return "AI支援・対話"
	case "db", "specs":
		return "仕様管理・検索"
	case "ops", "config", "auth", "core", "runner":
		return "運用・設定基盤"
	default:
		return comp
	}
}

func inferComponent(s string) string {
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "設定") || strings.Contains(lower, "config") ||
		strings.Contains(lower, "認証") || strings.Contains(lower, "権限") || strings.Contains(lower, "auth") ||
		strings.Contains(lower, "運用"):
		return "ops"
	case strings.Contains(lower, "github") || strings.Contains(lower, "pr") || strings.Contains(lower, "ci") ||
		strings.Contains(lower, "検証") || strings.Contains(lower, "テスト"):
		return "verify"
	case strings.Contains(lower, "ui") || strings.Contains(lower, "画面"):
		return "ui"
	case strings.Contains(lower, "検索") || strings.Contains(lower, "仕様管理") || strings.Contains(lower, "db"):
		return "db"
	case strings.Contains(lower, "ai") || strings.Contains(lower, "対話"):
		return "ai"
	default:
		return "ops"
	}
}
