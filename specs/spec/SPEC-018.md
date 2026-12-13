---
key: SPEC-018
item_type: spec
title: GitHub Copilot SDK連携設定UI・動的切替APIおよび全画面常駐AIチャットパネル
component: ai
priority: 1
status: approved
links:
  - target: REQ-002
    type: derives_from
---

## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** AIプロバイダ管理API (`GET /api/ai/config`, `POST /api/ai/config`, `POST /api/ai/test`)
- **事後条件:** 現在のAIプロバイダ種別・モデル名・接続状態と未接続理由を返却し、UIから公式 GitHub Copilot SDK（`github-copilot-sdk`）・CLI・OpenAI互換HTTP・Mockの動的切替および疎通テストを可能にする

### AC-2 (Event-driven)
- **事前条件:** ユーザーがサイドバーまたはヘッダーから統合設定モーダル（GitHub連携 / GitHub Copilot SDK）を開いたとき
- **対象:** 統合設定モーダル (`GitHubSetupModal`)
- **事後条件:** 「GitHub 連携」タブでは手順をタブ切替でコンパクト化して監視リポジトリ登録フォームをスクロールなしで表示し、「GitHub Copilot SDK」タブではプロバイダ・モデル・CLIパス/URL・トークンの設定適用と接続テストをその場で実行できるようにする

### AC-3 (Event-driven)
- **事前条件:** ユーザーが任意のタブから右上の「AI アシスタント」ボタンまたは `Ctrl+K` / `Cmd+K` でAIチャットパネルを開きメッセージを送信したとき
- **対象:** 常駐AIチャットパネル (`AiChatPanel`) および `POST /api/ai/chat`
- **事後条件:** 現在のタブ・選択中アイテム・品質保証サマリーを文脈として自動注入し、現在有効なAIプロバイダ（GitHub Copilot SDK等）による応答を右ドックパネルへ表示する
