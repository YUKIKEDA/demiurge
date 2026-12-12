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

## 受け入れ条件 (EARS記法)
- **AC-1 (Unwanted behavior):** AI応答のJSONパースに失敗したとき、システムはエラー内容をプロンプトへフィードバックして最大2回まで自動リトライすること。
- **AC-2 (Event-driven):** AI応答がMarkdownコードフェンス（```json）で囲まれているとき、システムはJSON本体を抽出して正常にデコードすること。
