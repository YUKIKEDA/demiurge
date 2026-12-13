---
key: SPEC-009
item_type: spec
title: 厳格 EARS 構文パーサーおよび曖昧表現・構文違反リンター
component: verify
priority: 1
status: approved
links:
  - target: REQ-005
    type: derives_from
---

## 受け入れ条件 (Strict EARS)
- **AC-1 (Event-driven):** WHEN `ParseAndLintEARS` receives a SPEC Markdown body, THE Demiurge EARS parser SHALL parse all five official EARS patterns (Ubiquitous, Event-driven, State-driven, Unwanted behavior, and Optional feature) into structured syntax tokens.
- **AC-2 (Unwanted behavior):** IF an acceptance criterion omits `SHALL`, uses weak modal verbs (`should`, `may`, `might`, `could`), or fails strict EARS grammar, THEN THE Demiurge EARS linter SHALL mark the clause invalid with a machine-readable error code.
- **AC-3 (Unwanted behavior):** IF an acceptance criterion contains ambiguous weasel words such as `appropriate`, `quickly`, `etc.`, or `適切に`, THEN THE Demiurge EARS linter SHALL report an `EARS004` lint error.
- **AC-4 (Event-driven):** WHEN `demi -self-check` runs against local specifications, THE Demiurge self-check verifier SHALL fail with a non-zero exit code if any approved SPEC contains EARS lint errors.
