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
- **AC-1 (Event-driven):** `ParseAndLintEARS` にSPECのMarkdown本文が渡されたとき、EARSパーサーは公式5パターン（Ubiquitous・Event-driven・State-driven・Unwanted behavior・Optional feature）を構造化トークンへ分解すること。
- **AC-2 (Unwanted behavior):** もし受け入れ条件に義務語尾（`こと。` / `しなければならない。` / `SHALL`）が欠落または弱表現が使われている場合、EARSリンターは機械可読なエラーコード付きで違反と判定すること。
- **AC-3 (Unwanted behavior):** もし受け入れ条件に曖昧語（例: `適切に`, `なるべく`, `quickly`, `etc.`）が含まれている場合、EARSリンターは `EARS004` エラーを報告すること。
- **AC-4 (Event-driven):** `demi -self-check` がローカル仕様に対して実行されたとき、自己検証器は承認済みSPECに1件でもEARS Lintエラーがあれば終了コード1で失敗終了すること。
