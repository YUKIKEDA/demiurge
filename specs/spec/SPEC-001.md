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
- **AC-1 (Event-driven):** WHEN a user searches with a query containing hyphenated symbols such as `SPEC-001`, THE Demiurge search engine SHALL return matching items without raising an FTS5 syntax error.
- **AC-2 (Event-driven):** WHEN a user searches with a Japanese substring, THE Demiurge search engine SHALL extract matching items using the FTS5 trigram tokenizer for 3 or more characters and a SQL LIKE fallback for 1 to 2 characters.
- **AC-3 (Event-driven):** WHEN a search query matches zero items, THE Demiurge search API SHALL return an empty JSON array `[]` instead of `null`.
