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

## 受け入れ条件 (EARS)

### AC-1 (Unwanted behavior)
- **事前条件:** 自己参照または循環を発生させる `derives_from` リンク作成が要求されたとき
- **対象:** グラフストア
- **事後条件:** `ErrCycleDetected` を返してリンク作成を拒否する

### AC-2 (Event-driven)
- **事前条件:** 親キーに対して `TraceDown` が呼び出されたとき
- **対象:** グラフストア
- **事後条件:** 深さ上限（20）と訪問済みガード付きで配下ノードを返却する
