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

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** サーバー起動時に `./specs` ディレクトリが存在するとき
- **対象:** ブートストラッパー
- **事後条件:** 全Markdown仕様を自動同期し、`specs/product.md` を読み込む

### AC-2 (Event-driven)
- **事前条件:** `BootstrapFromDir` が `product.md` を含むディレクトリを走査したとき
- **対象:** ブートストラッパー
- **事後条件:** `product.md` をProduct Charterとして扱い、通常アイテムのFrontmatterパースエラーを起こさずスキップする

### AC-3 (Event-driven)
- **事前条件:** 起動時の自動同期が完了したとき
- **対象:** Assuranceエンジン
- **事後条件:** 初回静的検証を実行し、Product & Assurance画面が空にならず初期検証結果を表示する
