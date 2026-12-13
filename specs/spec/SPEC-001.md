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

## 受け入れ条件 (Strict EARS)
- **AC-1 (Event-driven):** ハイフン記号を含むキー（例: `SPEC-001`）で検索したとき、検索エンジンはFTS5構文エラーを起こさず該当アイテムを返却すること。
- **AC-2 (Event-driven):** 日本語の部分文字列で検索したとき、検索エンジンは3文字以上では `trigram` トークナイザ、2文字以下では `LIKE` フォールバックにより該当アイテムを抽出すること。
- **AC-3 (Event-driven):** 検索結果が0件のとき、検索APIは `null` ではなく空のJSON配列 `[]` を返却すること。
