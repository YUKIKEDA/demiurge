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

## 受け入れ条件 (Strict EARS)
- **AC-1 (Ubiquitous):** THE Demiurge configuration loader SHALL merge settings in strict precedence order: CLI flags, process environment variables, `.env` file, `demi.yaml`, and built-in defaults.
- **AC-2 (State-driven):** WHILE a key defined in `.env` is already set in the process environment, THE Demiurge configuration loader SHALL preserve the existing process environment variable without overwriting it.
