---
key: SPEC-022
item_type: spec
title: GitHub Milestones リリース計画・品質準備率可視化および Draft Release 生成
status: approved
component: ops
links:
  - type: derives_from
    target: REQ-003
---

## 概要
計画線先行（期日固定・Time-boxed）と機能先行（期日未設定・Scope-boxed）の両運用に対応したリリース計画を GitHub Milestones で管理し、各マイルストーン配下の Issue 消化率と Demiurge 仕様検証 PASS 率を並べて品質準備状況を可視化するとともに、検証済仕様と完了 Issue からリリースノートを自動生成して GitHub Draft Release を作成できる機能を提供する。

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** `/api/github/milestones` 系エンドポイント（一覧・作成・更新・削除）が呼び出されたとき
- **対象:** GitHub Milestones API（`internal/github/workspace.go`, `cmd/demi/github_workspace_api.go`）
- **事後条件:** 期日あり（計画線先行）および期日なし（機能先行）の双方のマイルストーンを作成・更新・クローズ・削除でき、各マイルストーンに `planning_mode`（`time_boxed` / `scope_boxed`）を付与して返す

### AC-2 (Ubiquitous)
- **対象:** リリース準備率集計ロジック（`cmd/demi/github_workspace_api.go`）およびリリース計画画面（`frontend/src/components/TasksReleasesTab.svelte`）
- **事後条件:** 各マイルストーンに紐づく Issue から関連 `SPEC`・`STORY` を自動集約し、Issue 消化率と仕様検証 PASS 率の2指標を並べて可視化する

### AC-3 (Event-driven)
- **事前条件:** `/api/github/releases/notes-preview` または `/api/github/releases` が呼び出されたとき
- **対象:** リリースノート生成・Draft Release API（`internal/github/workspace.go`, `cmd/demi/github_workspace_api.go`）
- **事後条件:** 指定マイルストーンの検証済 `STORY`/`SPEC` と完了 Issue から構造化 Markdown リリースノート下書きを生成し、既定で `draft: true` の GitHub Release を安全に作成する
