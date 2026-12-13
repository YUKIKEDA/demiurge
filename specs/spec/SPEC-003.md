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
- **AC-1 (Unwanted behavior):** IF decoding an AI response as JSON fails, THEN THE Demiurge AI client SHALL feed the parse error back into the prompt and retry up to 2 times.
- **AC-2 (Event-driven):** WHEN an AI response is wrapped in a Markdown code fence such as ````json`, THE Demiurge AI client SHALL extract the JSON payload and decode it into the target struct.
