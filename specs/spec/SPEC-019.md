---
key: SPEC-019
item_type: spec
title: 商用アプリケーション基盤（ISO/IEC 25010 構造化ロギング・監査ログ・管理者RBAC・HTTP耐障害性・動的モデル取得）
status: approved
component: verify
links:
  - type: derives_from
    target: REQ-003
---

## 概要
ISO/IEC 25010 の保守性・セキュリティ・信頼性基準を満たす商用サーバー基盤として、`log/slog` による構造化ロギングと機密マスク、リクエスト単位の `X-Request-ID`・アクセスログ・Panic Recovery・セキュリティヘッダ・HTTPタイムアウト、無停止の監視リポジトリ増減とチーム共通AI変更を保護する管理者RBAC（`DEMI_ADMIN_TOKEN`＋監査ログ）、および接続済みプロバイダからの利用可能AIモデル動的取得APIを提供する。

## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** ロギング・HTTPミドルウェア基盤（`internal/logging`, `cmd/demi/middleware.go`, `cmd/demi/main.go`）
- **事後条件:** `DEMI_LOG_LEVEL` および `DEMI_LOG_FORMAT`（`json` / `text`）に従う `log/slog` 構造化ログを出力し、トークン・パスワード・シークレット属性を自動マスクし、全HTTPリクエストへ `X-Request-ID`・セキュリティヘッダ・アクセスログ・Panic Recovery（JSON 500応答）・`ReadHeaderTimeout` / `IdleTimeout` を適用する

### AC-2 (Unwanted behavior)
- **事前条件:** 管理者認証が成立していないクライアントから、サーバー全体の状態変更・破壊的操作・外部GitHub操作を行う管理API（`POST /api/github/repos`, `DELETE /api/github/repos/{id}`, `POST /api/ai/config`, `POST /api/runner/start`, `POST /api/github/mock`, `POST /api/demo/seed`, `DELETE /api/items/{key}`, `POST /api/github/releases`, `DELETE /api/github/milestones/{number}`, および GitHub ワークスペース変更系API）へリクエストが送信されたとき
- **対象:** 管理者認可ミドルウェア（`cmd/demi/admin_auth.go`）
- **事後条件:** `403 Forbidden` を返却して変更を拒否し、拒否イベントを構造化監査ログへ記録する

### AC-3 (Event-driven)
- **事前条件:** 管理者セッション（`POST /api/admin/login` による `HttpOnly` Cookie、またはループバック単体起動モード）が監視リポジトリの登録・削除またはチーム共通AI設定を更新したとき
- **対象:** 管理者APIおよび監査ログ基盤（`cmd/demi/admin_auth.go`, `cmd/demi/api.go`, `internal/db/db.go`）
- **事後条件:** サーバー再起動なしで即時反映し、操作者・操作種別・対象・結果・`request_id` を構造化監査ログへ記録する

### AC-4 (Event-driven)
- **事前条件:** クライアントが `GET /api/ai/models` を呼び出したとき
- **対象:** 動的モデル取得API（`cmd/demi/ai_auth.go`, `internal/ai`）
- **事後条件:** 未接続（`mock`）時は空一覧と `connected: false` を返却し、接続済みプロバイダ（Copilot SDK の `ListModels` または OpenAI 互換 `/models`）が有効な場合のみ実在する利用可能モデル一覧を動的取得して返却する
