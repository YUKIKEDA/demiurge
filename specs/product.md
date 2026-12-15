---
name: Demiurge
tagline: Mechanical Software Engineering & Quality Assurance Platform
version: 1.0.0
repo_url: https://github.com/YUKIKEDA/demiurge
purpose: >
  プロダクト方針・ユーザーストーリー (STORY)・要件 (REQ)・厳格な EARS 外部仕様 (SPEC)・アーキテクチャ決定記録 (ADR)・実装コード・実測テスト証跡を
  単一バイナリ上で機械的に接続・検証・可視化し、「仕様と実装の乖離」と「検証不能な曖昧仕様」をゼロにする
  商用レベルのソフトウェア開発・品質保証基盤。
personas:
  - role: "Product Owner / Tech Lead"
    goal: "プロダクトの目的と非目標を明文化し、ユーザーストーリーと全要件が厳格な仕様と実測テストで保証されているかを一目で把握する。"
  - role: "QA / Quality Assurance Engineer"
    goal: "全 SPEC の EARS 構文準拠・曖昧表現排除・実装箇所・テスト合否と実行時間(ms)を証拠付きで監査する。"
  - role: "Software Engineer"
    goal: "@relation アノテーションとローカル自動検証を通じて、仕様変更と実装・テストの整合性を即座に確認する。"
  - role: "AI Coding Agent Operator"
    goal: "厳格な EARS 仕様と ADR コンテキストを実装ランナーへ渡し、機械検証ゲートを通過する安全な変更を生成する。"
principles:
  - "Single-Binary & Zero-Container: Go + CGO-free SQLite + 埋め込み Svelte 5 により単一バイナリで完結稼働する。"
  - "Strict EARS First: すべての外部仕様は機械パース可能な正式 EARS 構文で記述し、曖昧語を機械的に拒否する。"
  - "Evidence Over Claims: 仕様の達成状態は自己申告ではなく、実コードのシンボル抜粋と go test -json の実測結果で証明する。"
  - "Outbound-Only Security: Webhook 公開不要の ETag Polling により閉域・社内環境でも安全に GitHub と同期する。"
  - "Self-Hosting Assurance: Demiurge 自身の仕様 (specs/) と実装・テストを Demiurge 自身が継続的に自己検証する。"
non_goals:
  - "汎用プロジェクト管理・カンバン・チケット管理ツール (Jira / Asana クローン) にはならない。"
  - "コンテナ基盤や外部クラウド DB の常設を前提とする重いエンタープライズ SaaS にはならない。"
  - "曖昧な自然言語ドキュメントを検証なしで蓄積するだけの Wiki / CRUD アプリにはならない。"
  - "開発者向けデバッグ操作（ダミーデータ投入や手動ユーザー偽装）を本番 UI の主導線に混在させない。"
  - "開発者個人単位の査定・ランキング・生産性監視ツールにはならない（価値デリバリーのプロセス段階・機能領域・マイルストーン単位の機械的監査に限定する）。"
---

## Product Mission
Demiurge は単なる仕様書 CRUD ツールではなく、**Product Goal → User Story (STORY) → 要件 (REQ) → 外部仕様 (SPEC) → 実装コード証跡 → 実測テスト保証** のハイブリッド 6 層を一貫した機械検証チェーンとして管理・可視化する品質保証基盤です。

## Why Demiurge Exists
- 仕様書が自然言語の箇条書きに留まると、実装者・テスター・AIエージェント間で解釈が割れ、回帰や抜け漏れが発生します。
- Demiurge は厳格な EARS (Easy Approach to Requirements Syntax) パーサー＆リンターと、ソースコード AST および `go test -json` に基づくライブ証跡エンジンを組み合わせることで、すべての仕様に対して「どの関数の何行目で実装され、どのテストが何ミリ秒で PASS したか」を常時提示します。
