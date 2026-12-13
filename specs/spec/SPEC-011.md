---
key: SPEC-011
item_type: spec
title: ユビキタス言語辞書の単一定義・日本語統一ラベル・ヘルプツールチップと禁止表記の機械検証
component: ui
priority: 1
status: approved
links:
  - target: REQ-006
    type: derives_from
---

## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** フロントエンド UI 辞書と画面コンポーネント
- **事後条件:** `specs/glossary.md` で定義された日本語統一ラベル（品質ダッシュボード・仕様一覧・関連マトリクス・仕様作成（AI対話）・カバレッジ分析・プロダクト方針・テストを再実行・記述ルール準拠・受け入れ条件）を表示し、非自明な操作および指標に `?` ヘルプツールチップを提供する

### AC-2 (Event-driven)
- **事前条件:** `demi -self-check` またはユビキタス言語検証ロジックがリポジトリを走査したとき
- **対象:** ユビキタス言語検証エンジン
- **事後条件:** `specs/glossary.md` の禁止表記リストに一致する文言がフロントエンド UI ソースに混入している場合にファイルパス・行番号・該当表記を報告して検証を失敗させる

### AC-3 (Unwanted behavior)
- **事前条件:** `specs/glossary.md` が欠落または YAML Frontmatter の構文が不正である場合
- **対象:** ユビキタス言語検証エンジン
- **事後条件:** 構文エラーを返却して検証を失敗させ、`BootstrapFromDir` による通常アイテム取り込み対象からは `glossary.md` を除外する
