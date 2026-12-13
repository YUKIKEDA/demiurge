---
key: SPEC-002
item_type: spec
title: DAG循環リンクの禁止と安全な再帰トレース
component: db
priority: 1
status: approved
links:
  - target: REQ-001
    type: derives_from
---

## 受け入れ条件 (Strict EARS)
- **AC-1 (Unwanted behavior):** IF a caller requests a `derives_from` link that introduces a self-reference or directed cycle, THEN THE Demiurge graph store SHALL reject the operation and return `ErrCycleDetected`.
- **AC-2 (Event-driven):** WHEN `TraceDown` is invoked for a parent key, THE Demiurge graph store SHALL return descendant nodes with a maximum depth limit of 20 and a visited-node guard.
