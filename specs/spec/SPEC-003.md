---
key: SPEC-003
item_type: spec
title: JSON構造化出力の強制とパース失敗時の自動リトライ
component: ai
priority: 1
status: approved
links:
  - target: REQ-002
    type: derives_from
---

## 受け入れ条件 (Strict EARS)
- **AC-1 (Unwanted behavior):** もしAI応答のJSONパースに失敗した場合、AIクライアントはエラー内容をプロンプトへフィードバックして最大2回まで自動リトライすること。
- **AC-2 (Event-driven):** AI応答がMarkdownコードフェンス（```json）で囲まれているとき、AIクライアントはJSON本体を抽出して対象構造体へデコードすること。
