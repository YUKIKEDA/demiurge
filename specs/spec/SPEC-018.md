---
key: SPEC-018
item_type: spec
title: 2層AI認証（個人GitHub Copilotセッション＋チーム共通AIフォールバック）および全画面常駐AIチャットパネル
status: approved
component: ai
links:
  - type: derives_from
    target: REQ-002
---

## 概要
開発者（GitHub Copilot ライセンス保有）と QC・マネジメント担当（Copilot 非保有）が混在するチーム運用およびローカル単体運用の双方に対応するため、AI 認証を「優先1: 個人セッション認証（GitHub OAuth / ローカル Copilot CLI / 個人 PAT の HttpOnly Cookie 分離）」と「優先2: チーム共通 AI（BYOK / サーバー既定プロバイダへの自動フォールバック）」の 2 層で構成する。あわせて全画面から開閉できるドック型 AI チャットパネルを提供する。

## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** AI セッション・認証 API（`GET /api/ai/session`, `POST /api/ai/session/connect`, `POST /api/ai/session/disconnect`, `GET /api/auth/github/login`, `GET /api/auth/github/callback`, `GET /api/ai/config`, `POST /api/ai/config`, `POST /api/ai/test`, `POST /api/ai/chat`）
- **事後条件:** リクエストごとに `HttpOnly` セッション Cookie（`demi_ai_session`）に紐づく個人認証（`UseLoggedInUser: false` で分離）を最優先で解決し、未接続ユーザー（QC・マネジメント等）はサーバー既定のチーム共通 AI プロバイダへ自動フォールバックさせ、ユーザー間のトークンやセッションを一切混在させない

### AC-2 (Event-driven)
- **事前条件:** ユーザーが設定モーダルの「GitHub Copilot SDK」タブを開いたとき
- **対象:** 統合設定モーダル（`GitHubSetupModal.svelte`）
- **事後条件:** 現在の利用スコープ（個人接続／チーム共通 AI／オフライン検証）と個人接続アクション（OAuth サインイン・ローカル CLI 検出・個人 PAT 接続／解除）を正面に表示し、サーバー全体のチーム共通 AI 設定および CLI パス・URL 等の管理者項目は初期折りたたみのアコーディオンへ隔離し、全入力欄（`input[type="password"]` 含む）をダークテーマで統一描画する

### AC-3 (Event-driven)
- **事前条件:** ユーザーが画面上部の「AI アシスタント」ボタンまたは `Ctrl+K` / `Cmd+K` ショートカットを実行したとき
- **対象:** グローバル AI チャットパネル（`AiChatPanel.svelte`）
- **事後条件:** どのタブを表示中でも画面右側に `100dvh` 内でドック表示され、現在表示中のタブ・選択中アイテム・最新の品質保証スコアおよび解決済み AI スコープ（個人／チーム共通）を文脈として `POST /api/ai/chat` で対話応答を返す
