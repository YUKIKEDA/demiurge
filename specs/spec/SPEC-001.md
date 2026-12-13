---
key: SPEC-001
item_type: spec
title: FTS5(trigram)による日本語・記号込み検索と空配列返却
component: db
priority: 1
status: approved
links:
  - target: REQ-001
    type: derives_from
---

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** ハイフン記号を含むキー（例: `SPEC-001`）で検索が実行されたとき
- **対象:** 検索エンジン
- **事後条件:** FTS5構文エラーを起こさず該当アイテムを返却する

### AC-2 (Event-driven)
- **事前条件:** 日本語の部分文字列で検索が実行されたとき
- **対象:** 検索エンジン
- **事後条件:** 3文字以上は `trigram` トークナイザ、2文字以下は `LIKE` フォールバックにより該当アイテムを抽出する

### AC-3 (Event-driven)
- **事前条件:** 検索結果が0件のとき
- **対象:** 検索API
- **事後条件:** `null` ではなく空のJSON配列 `[]` を返却する
