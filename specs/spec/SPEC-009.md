---
key: SPEC-009
item_type: spec
title: 厳格 EARS 構文パーサーおよび曖昧表現・構文違反リンター
component: verify
priority: 1
status: approved
links:
  - target: REQ-005
    type: derives_from
---

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** `ParseAndLintEARS` にSPECのMarkdown本文が渡されたとき
- **対象:** EARSパーサー
- **事後条件:** 公式5パターン（Ubiquitous・Event-driven・State-driven・Unwanted behavior・Optional feature）の事前条件・対象・事後条件を構造化データへ分解する

### AC-2 (Unwanted behavior)
- **事前条件:** パターン指定の不正または必須フィールド（事前条件・対象・事後条件）の欠落があるとき
- **対象:** EARSリンター
- **事後条件:** 機械可読なエラーコード（`EARS002` / `EARS003`）付きで違反と判定する

### AC-3 (Unwanted behavior)
- **事前条件:** 受け入れ条件に曖昧表現（例: `適切に`, `なるべく`, `quickly`, `etc.`）が含まれているとき
- **対象:** EARSリンター
- **事後条件:** `EARS004` エラーを報告する

### AC-4 (Event-driven)
- **事前条件:** `demi -self-check` がローカル仕様に対して実行されたとき
- **対象:** 自己検証器
- **事後条件:** 承認済みSPECに1件でもEARS Lintエラーがあれば終了コード1で失敗終了する
