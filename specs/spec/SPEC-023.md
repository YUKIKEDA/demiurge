---
key: SPEC-023
item_type: spec
title: マルチAIプロバイダ統合（Claude・Codex・Gemini・Antigravity CLI／REST API）およびWorktree自律実装対応
status: approved
component: ai
links:
  - type: derives_from
    target: REQ-002
---

## 概要
GitHub Copilot SDK に加え、Claude（Anthropic Messages API および Claude Code CLI）、Codex / OpenAI（OpenAI Chat Completions API および Codex CLI）、Gemini / Antigravity（Google Gemini REST API、Antigravity CLI `agy`、Gemini CLI `gemini`）を個人セッション・チーム共通 AI・ローカル Git Worktree 自律実装ランナーの全てで統一的に利用できる基盤を提供する。

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** `POST /api/ai/session/connect`、`POST /api/ai/config`、または `demi.yaml` 起動設定により AI プロバイダが指定されたとき
- **対象:** AI プロバイダレジストリおよびセッション認証 API（`internal/ai/providers.go`, `internal/ai/config.go`, `cmd/demi/ai_auth.go`）
- **事後条件:** `copilot-sdk`、`anthropic`、`claude-cli`、`openai`、`codex-cli`、`gemini`、`antigravity-cli`、`gemini-cli`、`http`、`cli`、`mock` の各アダプタを構築し、個人セッション接続では疎通確認に失敗した要求へ `demi_ai_session` Cookie を発行せずにエラーを返す

### AC-2 (Ubiquitous)
- **対象:** HTTP API アダプタ（`AnthropicClient`, `CopilotHTTPClient`, `GeminiClient`）および永続化サニタイザ（`internal/ai/config.go`）
- **事後条件:** `Client`、`StreamingClient`、`ModelLister` を実装し、認証情報を URL クエリ文字列と SQLite `app_settings` に含めずに HTTP ヘッダ（`x-api-key`、`Authorization: Bearer`、`x-goog-api-key`）で送信する

### AC-3 (Event-driven)
- **事前条件:** 接続済みプロバイダに対して `GET /api/ai/models` または `POST /api/ai/session/model` が呼び出されたとき
- **対象:** モデル一覧取得およびモデル切替 API（`internal/ai/models.go`, `internal/ai/agent_cli.go`, `internal/ai/session.go`, `cmd/demi/ai_auth.go`）
- **事後条件:** `ModelLister` を実装するプロバイダ（`copilot-sdk`、`anthropic`、`openai`、`gemini`、`antigravity-cli`、`http`）はアカウントで利用可能なモデル一覧を動的に返却し、`ModelSetter` を通じてスレッド安全にアクティブモデルを更新する

### AC-4 (Event-driven)
- **事前条件:** `POST /api/runner/start` または `POST /api/runner/start/stream` でローカル Git Worktree 実装ジョブが開始されたとき
- **対象:** 自律実装ランナー（`internal/runner/runner.go`, `internal/ai/agent_cli.go`, `cmd/demi/api.go`, `cmd/demi/sse_api.go`）
- **事後条件:** 要求元の個人セッションが実装する `AgentExecutor`（`copilot-sdk`、`claude-cli`、`codex-cli`、`antigravity-cli`、`gemini-cli`）を最優先で実行し、未接続時はチーム共通 `AgentExecutor` または `LocalAgentCmd` へフォールバックする
