---
key: SPEC-010
item_type: spec
title: ライブ証跡エンジンによる実装シンボル抽出と go test -json 実測保証
component: verify
priority: 1
status: approved
links:
  - target: REQ-005
    type: derives_from
---

## 受け入れ条件 (Strict EARS)
- **AC-1 (Event-driven):** WHEN the live evidence engine scans a repository for `@relation(SPEC-xxx)` annotations, THE Demiurge evidence engine SHALL extract the file path, 1-based line number, enclosing function or method symbol via Go AST, and a bounded code snippet.
- **AC-2 (Event-driven):** WHEN live Go tests are executed via `go test -json`, THE Demiurge evidence engine SHALL map each test function's PASS/FAIL/SKIP status and elapsed duration in milliseconds to the corresponding SPEC test evidence.
- **AC-3 (Event-driven):** WHEN `/api/assurance` is queried, THE Demiurge assurance API SHALL return the complete end-to-end chain linking Product Charter, REQs, EARS-linted SPECs, implementation evidence, and live test evidence.
