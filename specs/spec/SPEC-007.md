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

## 受け入れ条件 (EARS記法)
- **AC-1 (Event-driven):** 設定読み込み時、システムは CLIフラグ ＞ 環境変数 ＞ `.env` ＞ `demi.yaml` ＞ デフォルト の優先順位で設定値をマージすること。
- **AC-2 (Event-driven):** `.env` に記載されたキーがプロセス環境変数に既に存在するとき、システムは既存の環境変数を上書きしないこと。
