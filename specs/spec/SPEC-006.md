---
key: SPEC-006
item_type: spec
title: 3段階整合性検証パイプライン（構造・CI即時NG・意味的検証）
component: verify
priority: 1
status: approved
links:
  - target: REQ-003
    type: derives_from
---

## 受け入れ条件 (Strict EARS)
- **AC-1 (Event-driven):** WHEN a pull request verification starts, THE Demiurge verification pipeline SHALL scan `Implements: SPEC-xxx` references and `@relation(SPEC-xxx)` code annotations to record implementation and test file coverage.
- **AC-2 (Unwanted behavior):** IF Stage 2 CI status is `failure`, THEN THE Demiurge verification pipeline SHALL skip Stage 3 AI semantic verification and immediately persist an `inconsistent` verdict.
- **AC-3 (Event-driven):** WHEN Stage 2 CI status passes, THE Demiurge verification pipeline SHALL invoke the AI semantic verifier to produce per-AC evidence citations and reverse-check undocumented changes.
