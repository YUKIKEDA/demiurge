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

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** GitHub APIが `304 Not Modified` を返したとき
- **対象:** GitHubポーラー
- **事後条件:** レート制限を消費せずPR一覧取得をスキップする

### AC-2 (State-driven)
- **事前条件:** オープンPRの `ci_status` が `pending` または `unknown` の状態
- **対象:** GitHubポーラー
- **事後条件:** `head_sha` が不変でもCIステータスを再確認し、`success` または `failure` へ遷移した時点で検証フックを再発火する
