---
key: SPEC-016
item_type: spec
title: GitHub連携の未設定理由可視化とサイドバー設定モーダルへの一元化
component: verify
priority: 1
status: approved
links:
  - target: REQ-003
    type: derives_from
---

## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** ヘルスチェックAPI (`GET /api/health`)
- **事後条件:** `github_configured` に加えて `github_token_set`・`github_repo_count` および未設定時の具体的な理由文字列 `github_reason`（`GITHUB_TOKEN` 未検出または監視リポジトリ未登録等）を返却する

### AC-2 (State-driven)
- **事前条件:** GitHub連携が未設定（`github_configured` が `false`）である間
- **対象:** 左サイドバー下部のGitHub連携コントロールおよび関連マトリクス画面
- **事後条件:** 無効化された「GitHub 未設定」ボタンおよび関連マトリクス下部の重複リポジトリ登録フォームを表示せず、サイドバーの「GitHub 連携を設定」ボタンおよび関連マトリクスの1行案内バナーから単一の設定モーダルを開けるようにする

### AC-3 (Event-driven)
- **事前条件:** ユーザーがサイドバーまたは関連マトリクスの案内バナーから GitHub 連携設定モーダルを開いたとき
- **対象:** GitHub 連携設定モーダル (`GitHubSetupModal`)
- **事後条件:** 現在の接続状態と具体的な未設定理由、`.env` / `demi.yaml` / 環境変数 `GITHUB_TOKEN` の設定手順、および `/api/github/repos` と連動した監視リポジトリ登録・一覧フォームを表示し、登録後に接続状態を即時再取得する
