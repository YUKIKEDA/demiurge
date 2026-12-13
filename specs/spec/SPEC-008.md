---
key: SPEC-008
item_type: spec
title: Product Charter 自動読込と起動時 ./specs 同期・初回静的検証
component: verify
priority: 1
status: approved
links:
  - target: REQ-005
    type: derives_from
  - target: ADR-001
    type: decided_by
---

## 受け入れ条件 (Strict EARS)
- **AC-1 (Event-driven):** WHEN the Demiurge server starts and a `./specs` directory exists, THE Demiurge bootstrapper SHALL automatically import all Markdown specifications and load `specs/product.md` without overwriting existing user data destructively.
- **AC-2 (Event-driven):** WHEN `BootstrapFromDir` scans a specs directory containing `product.md`, THE Demiurge bootstrapper SHALL skip `product.md` as a Product Charter document rather than failing item frontmatter parsing.
- **AC-3 (Event-driven):** WHEN startup auto-bootstrap completes, THE Demiurge assurance engine SHALL execute an initial static verification pass so the Product & Assurance landing view renders live health immediately.
