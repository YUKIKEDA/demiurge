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
- **AC-1 (Event-driven):** PR整合性検証を開始したとき、検証パイプラインはPR本文の `Implements: SPEC-xxx` と差分ファイル内の `@relation(SPEC-xxx)` を走査し、実装側とテスト側の紐付け有無を構造検証結果として記録すること。
- **AC-2 (Unwanted behavior):** もしStage 2のCIステータスが `failure` の場合、検証パイプラインはAI意味的検証をスキップして即座に `inconsistent` 判定を保存すること。
- **AC-3 (Event-driven):** Stage 2がパスしたとき、検証パイプラインはCopilot SDKによりACごとの根拠引用と仕様未記載変更の逆方向チェックを実施すること。
