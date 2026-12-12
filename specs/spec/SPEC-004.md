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

## 受け入れ条件 (EARS記法)
- **AC-1 (Event-driven):** 一時ID（`T1`, `T2`等）付きドラフトが承認されたとき、システムは単一SQLiteトランザクション内で `REQ-001`・`SPEC-001` 等の正式キーを連番採番し、リンクを解決して保存すること。
