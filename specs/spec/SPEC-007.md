---
key: SPEC-007
item_type: spec
title: demi.yaml / .env / 環境変数の優先順位付き設定読み込み
component: ops
priority: 2
status: approved
links:
  - target: REQ-004
    type: derives_from
  - target: ADR-001
    type: decided_by
---

## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** 設定ローダー
- **事後条件:** CLIフラグ ＞ 環境変数 ＞ `.env` ＞ `demi.yaml` ＞ デフォルトの優先順位で設定値をマージする

### AC-2 (State-driven)
- **事前条件:** `.env` に記載されたキーがプロセス環境変数に既に存在する状態
- **対象:** 設定ローダー
- **事後条件:** 既存の環境変数を上書きせずに保持する
