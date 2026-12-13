---
key: SPEC-004
item_type: spec
title: 一時IDドラフトの承認時トランザクション採番
component: ai
priority: 1
status: approved
links:
  - target: REQ-002
    type: derives_from
---

## 受け入れ条件 (Strict EARS)
- **AC-1 (Event-driven):** WHEN a draft containing temporary IDs such as `T1` and `T2` is approved, THE Demiurge Grill engine SHALL allocate sequential formal keys (`REQ-xxx`, `SPEC-xxx`) and resolve all links inside a single SQLite transaction.
