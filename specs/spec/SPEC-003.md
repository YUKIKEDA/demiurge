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

## 受け入れ条件 (EARS)

### AC-1 (Unwanted behavior)
- **事前条件:** AI応答のJSONパースに失敗したとき
- **対象:** AIクライアント
- **事後条件:** エラー内容をプロンプトへフィードバックして最大2回まで自動リトライする

### AC-2 (Event-driven)
- **事前条件:** AI応答がMarkdownコードフェンス（```json）で囲まれているとき
- **対象:** AIクライアント
- **事後条件:** JSON本体を抽出して対象構造体へデコードする
