---
key: SPEC-005
item_type: spec
title: ETag Polling と pending CI 状態遷移時の再検証発火
component: verify
priority: 1
status: approved
links:
  - target: REQ-003
    type: derives_from
---

## 受け入れ条件 (Strict EARS)
- **AC-1 (Event-driven):** WHEN the GitHub API responds with HTTP `304 Not Modified`, THE Demiurge GitHub poller SHALL skip pull request list processing without consuming rate-limit quota.
- **AC-2 (State-driven):** WHILE an open pull request has `ci_status` set to `pending` or `unknown`, THE Demiurge GitHub poller SHALL re-check commit CI status even when `head_sha` is unchanged and trigger verification hooks upon transition to `success` or `failure`.
