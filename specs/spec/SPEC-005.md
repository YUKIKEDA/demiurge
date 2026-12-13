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
- **AC-1 (Event-driven):** GitHub APIが `304 Not Modified` を返したとき、GitHubポーラーはレート制限を消費せずPR一覧取得をスキップすること。
- **AC-2 (State-driven):** オープンPRの `ci_status` が `pending` または `unknown` の状態では、GitHubポーラーは `head_sha` が不変でもCIステータスを再確認し、`success` または `failure` へ遷移した時点で検証フックを再発火すること。
