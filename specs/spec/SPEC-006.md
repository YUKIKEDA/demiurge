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

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** PR整合性検証が開始されたとき
- **対象:** 検証パイプライン
- **事後条件:** PR本文の `Implements: SPEC-xxx` と差分ファイル内の `@relation(SPEC-xxx)` を走査し、実装側とテスト側の紐付け有無を構造検証結果として記録する

### AC-2 (Unwanted behavior)
- **事前条件:** Stage 2 のCIステータスが `failure` のとき
- **対象:** 検証パイプライン
- **事後条件:** AI意味的検証をスキップして即座に `inconsistent` 判定を保存する

### AC-3 (Event-driven)
- **事前条件:** Stage 2 がパスしたとき
- **対象:** 検証パイプライン
- **事後条件:** Copilot SDKによりACごとの根拠引用と仕様未記載変更の逆方向チェックを実施する
