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
- **AC-1 (Event-driven):** 一時ID（`T1`, `T2`）付きドラフトが承認されたとき、Grillエンジンは単一SQLiteトランザクション内で `REQ-001` や `SPEC-001` の正式キーを連番採番し、全リンクを解決して保存すること。
