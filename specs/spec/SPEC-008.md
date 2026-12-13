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
- **AC-1 (Event-driven):** サーバー起動時に `./specs` ディレクトリが存在するとき、ブートストラッパーは全Markdown仕様を自動同期し `specs/product.md` を読み込むこと。
- **AC-2 (Event-driven):** `BootstrapFromDir` が `product.md` を含むディレクトリを走査したとき、ブートストラッパーは `product.md` をProduct Charterとして扱い通常アイテムのFrontmatterパースエラーを起こさずスキップすること。
- **AC-3 (Event-driven):** 起動時の自動同期が完了したとき、Assuranceエンジンは初回静的検証を実行し、Product & Assurance画面が空にならず初期検証結果を表示すること。
