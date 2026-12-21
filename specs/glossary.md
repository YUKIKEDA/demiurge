---
version: 1.2.0
locale: ja-JP
spec_key: SPEC-011
identifier_rule: "本文および画面ラベルでは「仕様」に統一し、SPEC-xxx 形式は識別子のみで使用する。"
terms:
  - id: nav_strategy
    preferred: 方針・戦略 KPI
    deprecated:
      - 戦略・KPI
    category: navigation
    help: "プロダクト方針、戦略テーマ別の成功指標 KPI 進捗、および戦略カバレッジのギャップ診断を俯瞰する画面です。"
  - id: nav_discovery
    preferred: 市場・顧客分析
    deprecated:
      - Discovery Hub
    category: navigation
    help: "生の現場の声と AI 市場シグナルを構造化管理し、ユーザーストーリーの一次根拠をトレースする画面です。"
  - id: nav_assurance
    preferred: 品質ダッシュボード
    deprecated:
      - Product & Assurance
    category: navigation
    help: "プロダクト方針・ユーザーストーリー・要件・仕様・実装・テストの6層を一望し、全体の品質保証状況を確認する画面です。"
  - id: nav_specs
    preferred: 仕様一覧
    deprecated:
      - Specs & EARS
    category: navigation
    help: "ユーザーストーリー・要件・仕様・設計判断(ADR)・タスクの検索、閲覧、編集、受け入れ条件の構文チェックを行う画面です。"
  - id: nav_matrix
    preferred: 関連マトリクス
    deprecated:
      - Traceability
    category: navigation
    help: "要件・仕様・Pull Request・コード紐づけ・テスト・AI照合の対応関係を多条件フィルタ付きで確認する画面です。"
  - id: nav_tasks
    preferred: タスク・リリース
    deprecated:
      - Tasks & Releases
    category: navigation
    help: "GitHub Issues / Projects v2 のタスク操作と、Milestones によるリリース計画・品質準備率確認・リリース下書き生成を行う画面です。"
  - id: nav_intake
    preferred: 要件・仕様作成
    deprecated:
      - Intake & AI Grill
      - AI Grill
    category: navigation
    help: "要望や議事録を入力し、既存仕様との重複・矛盾を確認しながらAIとの対話で仕様ドラフトを作成する画面です。"
  - id: nav_stats
    preferred: カバレッジ分析
    deprecated:
      - Analytics
    category: navigation
    help: "コンポーネントごとの仕様数と整合性検証の比率を可視化し、弱点領域を把握する画面です。"
  - id: product_charter
    preferred: プロダクト方針
    deprecated:
      - 憲章
      - Product Charter
    category: domain
    help: "specs/product.md に定義されたプロダクトの目的・対象ユーザー・設計原則・非目標です。"
  - id: user_story
    preferred: ユーザーストーリー
    deprecated:
      - User Journey Map
    category: domain
    help: "対象ユーザー（ペルソナ）ごとの具体的な利用目的と操作フローを定義し、機能要件とプロダクト方針を橋渡しする層です。"
  - id: ai_chat
    preferred: AI アシスタント
    deprecated:
      - Copilot Sidebar
    category: action
    help: "現在の画面・選択中アイテムの文脈を引き継いで GitHub Copilot SDK と対話し、仕様レビューや影響分析を行います。"
  - id: copilot_sdk_setup
    preferred: GitHub Copilot SDK
    deprecated:
      - AI Backend Config
    category: domain
    help: "公式 GitHub Copilot Go SDK を含む AI プロバイダの設定・動的切替・疎通テストを行います。"
  - id: github_setup
    preferred: GitHub 連携を設定
    deprecated:
      - GitHub 未設定
    category: action
    help: "現在の GitHub 接続状態と未設定理由を確認し、トークン設定手順および監視リポジトリ登録を行います。"
  - id: rerun_tests
    preferred: テストを再実行
    deprecated:
      - ライブ検証を実行
    category: action
    help: "リポジトリのテスト(go test -json)を再実行し、各仕様に紐づくテストの合否と実行時間(ms)を最新化します。"
  - id: rule_compliance
    preferred: 記述ルール準拠
    deprecated:
      - EARS 構文準拠
    category: metric
    help: "すべての受け入れ条件が事前条件・対象・事後条件の構造化記述ルールを満たし、曖昧な表現を含まない割合です。"
  - id: acceptance_criteria
    preferred: 受け入れ条件
    deprecated:
      - EARS 受け入れ条件
    category: domain
    help: "仕様が満たすべき振る舞いを、事前条件・対象・事後条件の3要素で機械検証可能に記述した条件一覧です。"
  - id: assurance_score
    preferred: 品質保証スコア
    deprecated:
      - Assurance Score
    category: metric
    help: "記述ルール準拠・実装紐づけ・テスト実測PASSの総合達成率を示す指標です。"
forbidden_ui_terms:
  - Product & Assurance
  - Specs & EARS
  - Traceability
  - Intake & AI Grill
  - Analytics
  - Product Charter
  - 憲章
  - ライブ検証を実行
  - EARS 構文準拠
  - EARS 受け入れ条件
  - AI Grill
  - GitHub 未設定
  - ローカル実行型
  - GitHub委譲型
  - DAG 依存グラフ
  - FTS5検索
  - LINT FAIL
  - NOT RUN
---

# Demiurge ユビキタス言語辞書

本ファイルは Demiurge の画面語彙・ドメイン用語の単一ソース（Single Source of Truth）です。
`SPEC-011` に基づき、フロントエンド UI（`frontend/src/`）への禁止表記の混入は `demi -self-check` および自動テストにより機械的に検出されます。

## 命名・表記ルール

1. **日本語統一ラベル**: ナビゲーション・見出し・KPI・操作ボタンには本辞書の `preferred` を使用する。
2. **識別子と本文の分離**: 本文やラベルでは「仕様」に統一し、`SPEC-001` のような表記はアイテム識別子のみで使用する。
3. **ヘルプツールチップ**: 専門概念や非自明な指標・操作ボタンには `?` ヘルプツールチップを併設し、役割を簡潔に説明する。
