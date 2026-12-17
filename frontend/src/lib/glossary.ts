// @relation(SPEC-011)
/**
 * Demiurge Ubiquitous Language Dictionary (Frontend Single Source of Truth).
 * Must stay synchronized with specs/glossary.md.
 * Body prose uses 「仕様」; SPEC-xxx format is reserved strictly for item identifiers.
 */

export type NavTabId =
  | 'discovery'
  | 'assurance'
  | 'specs'
  | 'matrix'
  | 'tasks'
  | 'intake'
  | 'stats';

export interface GlossaryEntry {
  /** Canonical Japanese UI label. */
  label: string;
  /** Concise help tooltip explanation shown via `?` icon. */
  help: string;
}

export const GLOSSARY = {
  navDiscovery: {
    label: '市場・顧客分析',
    help: '生の現場の声と AI 市場シグナルを構造化管理し、ユーザーストーリーの一次根拠をトレースする画面です。',
  },
  navAssurance: {
    label: '品質ダッシュボード',
    help: 'プロダクト方針・ユーザーストーリー・要件・仕様・実装証跡・テスト保証の6層を一望し、全体の品質保証状況を確認する画面です。',
  },
  navSpecs: {
    label: '仕様一覧',
    help: 'ユーザーストーリー・要件・仕様・設計判断(ADR)・タスクの検索、閲覧、編集、受け入れ条件の構文チェックを行う画面です。',
  },
  navMatrix: {
    label: '関連マトリクス',
    help: '要件・仕様・機能領域・Pull Request・構造検証・テスト検証・AI 照合の対応関係を多条件フィルタ付きで確認する画面です。',
  },
  navTasks: {
    label: 'タスク・リリース',
    help: 'GitHub Issues / Projects v2 のタスク操作と、Milestones によるリリース計画・品質準備率確認・Draft Release 生成を行う画面です。',
  },
  navIntake: {
    label: '要件・仕様作成',
    help: '要望や議事録を入力し、既存仕様との重複・矛盾を確認しながらAIとの対話で仕様ドラフトを作成する画面です。',
  },
  navStats: {
    label: 'カバレッジ分析',
    help: '機能領域ごとの仕様数と整合性検証の比率を可視化し、弱点領域を把握する画面です。',
  },
  productCharter: {
    label: 'プロダクト方針',
    help: 'specs/product.md に定義されたプロダクトの目的・対象ユーザー・設計原則・非目標です。',
  },
  userStory: {
    label: 'ユーザーストーリー',
    help: '対象ユーザー（ペルソナ）ごとの具体的な利用目的と操作フローを定義し、機能要件とプロダクト方針を橋渡しする層です。',
  },
  implEvidence: {
    label: '実装証跡',
    help: 'コード内の @relation コメントから抽出された実装シンボル・ファイル位置・コード抜粋です。',
  },
  testEvidence: {
    label: 'テスト保証',
    help: '仕様に紐づく自動テストの関数名・合否（PASS/FAIL）・実行時間・コード抜粋です。',
  },
  stageStructural: {
    label: '① 構造検証',
    help: '受け入れ条件の記述ルール準拠（EARS）と @relation による実装証跡の紐づけを検証します。',
  },
  stageBehavioral: {
    label: '② テスト検証',
    help: '仕様に紐づく自動テスト（go test -json）および GitHub CI の実行結果を検証します。',
  },
  stageSemantic: {
    label: '③ AI 照合',
    help: 'GitHub PR 連携または AI 検証により、受け入れ条件（AC）ごとのコード根拠と仕様未記載の変更を照合します。',
  },
  overallVerdict: {
    label: '総合判定',
    help: '① 構造検証・② テスト検証・③ AI 照合の結果を統合した仕様の最終判定です。',
  },
  aiChat: {
    label: 'AI アシスタント',
    help: '現在の画面・選択中アイテムの文脈を引き継いで GitHub Copilot SDK と対話し、仕様レビューや影響分析を行います。',
  },
  copilotSdkSetup: {
    label: 'GitHub Copilot SDK',
    help: '公式 GitHub Copilot Go SDK を含む AI プロバイダの設定・動的切替・疎通テストを行います。',
  },
  githubSetup: {
    label: 'GitHub 連携を設定',
    help: '現在の GitHub 接続状態と未設定理由を確認し、トークン設定手順および監視リポジトリ登録を行います。',
  },
  rerunTests: {
    label: 'テストを再実行',
    help: 'リポジトリのテスト(go test -json)を再実行し、各仕様に紐づくテスト保証の合否と実行時間(ms)を最新化します。',
  },
  ruleCompliance: {
    label: '記述ルール準拠',
    help: 'すべての受け入れ条件が事前条件・対象・事後条件の構造化記述ルールを満たし、曖昧な表現を含まない割合です。',
  },
  acceptanceCriteria: {
    label: '受け入れ条件',
    help: '仕様が満たすべき振る舞いを、事前条件・対象・事後条件の3要素で機械検証可能に記述した条件一覧です。',
  },
  assuranceScore: {
    label: '品質保証スコア',
    help: '記述ルール準拠・実装証跡・テスト保証の総合達成率を示す指標です。',
  },
  implCoverage: {
    label: '実装カバレッジ',
    help: 'コード内の @relation コメントから実装証跡が抽出されている仕様の割合です。',
  },
  testAssurance: {
    label: 'テスト保証',
    help: '仕様に紐づく自動テストが直近の実行で PASS した件数と実行時間(ms)を示します。',
  },
  sixLayerChain: {
    label: 'プロダクト方針 → ユーザーストーリー → 要件 → 仕様 → 実装証跡 → テスト保証',
    help: 'プロダクト方針からユーザーストーリー・要件・仕様・実装証跡・テスト保証までのハイブリッド6層追跡チェーンです。',
  },
} as const satisfies Record<string, GlossaryEntry>;

export const TAB_LABEL_BY_ID: Record<NavTabId, string> = {
  discovery: GLOSSARY.navDiscovery.label,
  assurance: GLOSSARY.navAssurance.label,
  specs: GLOSSARY.navSpecs.label,
  matrix: GLOSSARY.navMatrix.label,
  tasks: GLOSSARY.navTasks.label,
  intake: GLOSSARY.navIntake.label,
  stats: GLOSSARY.navStats.label,
};

export const TAB_HELP_BY_ID: Record<NavTabId, string> = {
  discovery: GLOSSARY.navDiscovery.help,
  assurance: GLOSSARY.navAssurance.help,
  specs: GLOSSARY.navSpecs.help,
  matrix: GLOSSARY.navMatrix.help,
  tasks: GLOSSARY.navTasks.help,
  intake: GLOSSARY.navIntake.help,
  stats: GLOSSARY.navStats.help,
};
