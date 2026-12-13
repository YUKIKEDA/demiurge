---
key: STORY-002
item_type: story
title: 日本語全文検索とDAGトレースで既存仕様を素早く特定し、安全な変更影響範囲を把握する
component: db
priority: 1
status: approved
---

## ペルソナ
Software Engineer

## ユーザーストーリー
Software Engineer として、日本語キーワードや記号で既存仕様を漏れなく検索し、循環のない依存グラフ（DAG）で上位要件や関連ADRを辿ることで、仕様変更の影響範囲を正確に把握しながら安全に実装・テストを行いたい。

## 利用フロー
1. `仕様一覧` の検索バーから日本語キーワードや `SPEC-xxx` キーで関連仕様を検索する。
2. 詳細画面の DAG 依存グラフと `@relation` 証跡を確認し、影響する要件・設計判断・テスト箇所を特定する。
3. 実装後にローカルで `demi -self-check` と `go test -json` を実行し、整合性を確認する。
