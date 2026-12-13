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
- **AC-1 (Event-driven):** ライブ証跡エンジンがリポジトリ内の `@relation(SPEC-xxx)` コメントを走査したとき、証跡エンジンはファイルパス・1始まりの行番号・Go ASTによる関数またはメソッド名・コード抜粋を抽出すること。
- **AC-2 (Event-driven):** `go test -json` によるライブテストが実行されたとき、証跡エンジンは各テスト関数のPASS/FAIL/SKIP結果と実行時間(ms)を対応するSPECのテスト証跡へ紐付けること。
- **AC-3 (Event-driven):** `/api/assurance` が呼び出されたとき、Assurance APIはProduct Charter・REQ・EARS検証済みSPEC・実装証跡・ライブテスト証跡を一貫チェーンとして返却すること。
