---
key: SPEC-021
item_type: spec
title: GitHub Issues・Projects v2 タスク管理連携（閲覧・作成・更新・クローズ・Projectステータス操作）
status: approved
component: ops
links:
  - type: derives_from
    target: REQ-003
---

## 概要
タスク管理の正本を GitHub Issues / Projects v2 に委ねつつ、Demiurge 上から仕様（`SPEC` / `STORY`）および統一された「機能領域」と紐づいたタスクの閲覧・絞り込み・作成・更新・クローズ・再オープン、ならびに Projects v2 のアイテム追加・ステータス変更・プロジェクトからの除外を一貫して操作できるAPIおよびUIを提供する。

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** GitHub 連携済み環境で `/api/github/issues` 系エンドポイント（一覧・作成・更新・クローズ）が呼び出されたとき
- **対象:** GitHub ワークスペース API（`internal/github/workspace.go`, `cmd/demi/github_workspace_api.go`）
- **事後条件:** GitHub REST API を通じて Issue の取得・作成・更新・クローズ（`completed` / `not_planned`）・再オープンを実行し、タイトル・本文・ラベルから `SPEC`/`STORY`/`REQ` キーを自動抽出して Demiurge 仕様および機能領域と結合したJSONを返す

### AC-2 (Unwanted)
- **事前条件:** GitHub トークンに Projects v2（GraphQL `project` スコープ）の権限が不足している、または Projects v2 が未設定のとき
- **対象:** Projects v2 GraphQL クライアント（`internal/github/workspace.go`, `cmd/demi/github_workspace_api.go`）
- **事後条件:** リクエスト全体を失敗させず `projects_available: false` と不足権限の具体的な日本語理由を返し、REST ベースの Issues・Milestones・Releases 操作は継続利用できる

### AC-3 (Ubiquitous)
- **対象:** タスク・リリース画面（`frontend/src/components/TasksReleasesTab.svelte`）
- **事後条件:** 機能領域・マイルストーン・状態・キーワードによる Issue 絞り込み、仕様（`SPEC`/`STORY`）紐づけ付きの新規作成・編集・クローズ/再オープン、および Projects v2 のステータス変更・アイテム追加/除外を 100dvh 固定シェル内で提供する
