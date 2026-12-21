// @relation(SPEC-011)
// @relation(SPEC-020)
/**
 * Demiurge Ubiquitous Language Dictionary (Frontend Single Source of Truth).
 * Must stay synchronized with specs/glossary.md.
 * Body prose uses 「仕様」; SPEC-xxx format is reserved strictly for item identifiers.
 */

export type NavTabId =
  | 'strategy'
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
  navStrategy: {
    label: '方針・戦略 KPI',
    help: 'プロダクト方針（specs/product.md）、戦略テーマ別の成功指標 KPI 進捗、および戦略カバレッジのギャップ診断を俯瞰する画面です。',
  },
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
    help: 'ユーザーストーリー・要件・仕様・設計判断(ADR)・タスクの検索、閲覧、編集、受け入れ条件の記述ルール検証を行う画面です。',
  },
  navMatrix: {
    label: '関連マトリクス',
    help: '要件・仕様・機能領域・Pull Request・構造検証・テスト検証・AI 照合の対応関係を多条件フィルタ付きで確認する画面です。',
  },
  navTasks: {
    label: 'タスク・リリース',
    help: 'GitHub Issues / Projects v2 のタスク操作と、Milestones によるリリース計画・品質準備率確認・リリース下書き生成を行う画面です。',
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
    help: 'コード内の @relation(SPEC-xxx) アノテーションから機械抽出された実装シンボル・ファイル位置・コード抜粋です。',
  },
  testEvidence: {
    label: 'テスト保証',
    help: 'コード内の @relation(SPEC-xxx) アノテーションに紐づく自動テストの関数名・合否・実行時間・コード抜粋です。',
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
    help: '現在の画面・選択中アイテムの文脈を引き継いで接続済み AI プロバイダ（GitHub Copilot SDK / Claude / Codex / Gemini・Antigravity）と対話し、仕様レビューや影響分析を行います。',
  },
  copilotSdkSetup: {
    label: 'AI プロバイダ / GitHub Copilot SDK',
    help: 'GitHub Copilot SDK・Claude・Codex・Gemini / Antigravity を含む AI プロバイダの設定・動的切替・疎通テストを行います。',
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
    help: 'すべての受け入れ条件が事前条件・対象・事後条件の構造化記述ルール（EARS 記法）を満たし、曖昧な表現を含まない割合です。',
  },
  acceptanceCriteria: {
    label: '受け入れ条件',
    help: '仕様が満たすべき振る舞いを、事前条件・対象・事後条件の3要素（EARS 構造化ルール）で機械検証可能に記述した条件一覧です。',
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
    help: '仕様に紐づく自動テストが直近の実行で合格した件数と実行時間(ms)を示します。',
  },
  scoreTrends: {
    label: '品質保証スコア推移',
    help: '画面からのテスト再実行または CI での demi -self-check 実行時に自動記録されるコミット単位の品質保証スコア時系列です。',
  },
  dependencyGraph: {
    label: '依存関係グラフ',
    help: 'ユーザーストーリー・要件・仕様・設計判断(ADR)間の有向非巡回グラフ（DAG）による派生・根拠リンクです。ノードをクリックして遷移できます。',
  },
  impactAnalysis: {
    label: '影響範囲分析',
    help: '選択中の項目を変更した際に影響が波及する下流の要件・仕様、@relation で紐づく実装コード・自動テスト、関連 GitHub Issue / PR を一括集計します。',
  },
  gitopsSync: {
    label: 'GitOps 同期',
    help: 'データベース上の最新アイテムとリポジトリ内 specs/*.md ファイルの差分を比較し、双方向の取り込み・書き出しおよび PR 作成を行います。',
  },
  evidencePack: {
    label: 'リリース品質証明書',
    help: 'プロダクト方針・全階層の仕様本文・記述ルール検証結果・@relation コード証跡・自動テスト結果を単一ファイル（HTML / Markdown / JSON）に凍結出力する監査パッケージです。',
  },
  sixLayerChain: {
    label: 'プロダクト方針 → ユーザーストーリー → 要件 → 仕様 → 実装証跡 → テスト保証',
    help: 'プロダクト方針からユーザーストーリー・要件・仕様・実装証跡・テスト保証までのハイブリッド6層追跡チェーンです。',
  },
} as const satisfies Record<string, GlossaryEntry>;

export const TAB_LABEL_BY_ID: Record<NavTabId, string> = {
  strategy: GLOSSARY.navStrategy.label,
  discovery: GLOSSARY.navDiscovery.label,
  assurance: GLOSSARY.navAssurance.label,
  specs: GLOSSARY.navSpecs.label,
  matrix: GLOSSARY.navMatrix.label,
  tasks: GLOSSARY.navTasks.label,
  intake: GLOSSARY.navIntake.label,
  stats: GLOSSARY.navStats.label,
};

export const TAB_HELP_BY_ID: Record<NavTabId, string> = {
  strategy: GLOSSARY.navStrategy.help,
  discovery: GLOSSARY.navDiscovery.help,
  assurance: GLOSSARY.navAssurance.help,
  specs: GLOSSARY.navSpecs.help,
  matrix: GLOSSARY.navMatrix.help,
  tasks: GLOSSARY.navTasks.help,
  intake: GLOSSARY.navIntake.help,
  stats: GLOSSARY.navStats.help,
};

/**
 * Sanitizes server filesystem paths into safe repository-relative `specs/...` labels
 * so host OS absolute paths (e.g. `D:\...` or `/var/...`) are never exposed in the UI.
 */
export function toRepoRelativeSpecPath(rawPath?: string | null, fallback = 'specs/'): string {
  const cleaned = (rawPath ?? '').trim().replace(/\\/g, '/');
  if (!cleaned || /(?:^|\/)\.\.(?:\/|$)/.test(cleaned)) return fallback;
  const markerMatch = /(?:^|\/)(specs(?:\/[A-Za-z0-9._/-]*)?)$/.exec(cleaned);
  if (markerMatch && markerMatch[1]) {
    return markerMatch[1];
  }
  if (/^[A-Za-z]:\//.test(cleaned) || cleaned.startsWith('/')) {
    return fallback;
  }
  const rel = cleaned.replace(/^\.\//, '');
  return rel || fallback;
}

/** Formats Discovery insight lifecycle status into canonical Japanese. */
export function insightStatusJa(status?: string | null): string {
  switch ((status ?? '').trim()) {
    case 'active':
      return '未対応';
    case 'addressed':
      return '対応済（STORY接続）';
    case 'archived':
      return 'アーカイブ済';
    default:
      return '未対応';
  }
}

/** Formats GitOps synchronization state into canonical Japanese. */
export function syncStateJa(state?: string | null): string {
  switch ((state ?? '').trim()) {
    case 'in_sync':
    case 'unchanged':
      return '同期済';
    case 'modified':
    case 'dirty':
      return '差分あり';
    case 'db_only':
    case 'added':
      return 'DBのみ';
    case 'file_only':
    case 'disk_only':
      return 'ファイルのみ';
    default:
      return '未確認';
  }
}

/** Formats diagnosis report trigger mode into canonical Japanese. */
export function triggerModeJa(mode?: string | null): string {
  switch ((mode ?? '').trim()) {
    case 'manual':
      return '手動実行';
    case 'scheduled':
    case 'auto':
      return '定期実行';
    default:
      return '自動';
  }
}

/** Formats diagnosis gap severity into canonical Japanese. */
export function severityJa(sev?: string | null): string {
  switch ((sev ?? '').trim().toLowerCase()) {
    case 'high':
      return '優先度: 高';
    case 'medium':
      return '優先度: 中';
    case 'low':
      return '優先度: 低';
    default:
      return '優先度: 中';
  }
}

/** Formats upstream strategy proposal action into canonical Japanese. */
export function strategyActionJa(action?: string | null): string {
  switch ((action ?? '').trim().toLowerCase()) {
    case 'create_theme':
    case 'new_theme':
    case 'create':
      return '新規テーマ提案';
    case 'update_theme':
    case 'update':
    case 'refine':
      return '既存テーマ更新';
    case 'keep':
    case 'align':
    case 'none':
      return '現行テーマ維持';
    default:
      return 'テーマ見直し';
  }
}

/** Formats upstream proposal queue status into canonical Japanese. */
export function proposalStatusJa(status?: string | null): string {
  switch ((status ?? '').trim()) {
    case 'approved':
      return '採択済';
    case 'deferred':
      return '見送り';
    case 'proposed':
    default:
      return '承認待ち';
  }
}

/** Formats JSON-encoded approved item key arrays (e.g. `["STORY-003"]`) into clean comma-separated keys. */
export function parseApprovedKeys(rawJson?: string | null): string {
  const trimmed = (rawJson ?? '').trim();
  if (!trimmed || trimmed === '[]') return '';
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (Array.isArray(parsed)) {
      return parsed
        .map((v) => String(v).trim())
        .filter(Boolean)
        .join(', ');
    }
  } catch {
    // Fallback to bracket stripping below
  }
  return trimmed
    .replace(/^\[|\]$/g, '')
    .replace(/"/g, '')
    .trim();
}

/** Formats traceability link types into canonical Japanese. */
export function linkTypeJa(linkType?: string | null): string {
  switch ((linkType ?? '').trim()) {
    case 'derives_from':
      return '派生元';
    case 'decided_by':
      return '設計判断';
    case 'relates_to':
      return '関連';
    case 'implements':
      return '実装';
    case 'verifies':
      return '検証';
    default:
      return '関連';
  }
}

/** Formats individual test execution status into canonical Japanese. */
export function testExecStatusJa(status?: string | null): string {
  switch ((status ?? '').trim().toLowerCase()) {
    case 'pass':
    case 'passed':
      return '合格';
    case 'fail':
    case 'failed':
      return '失敗';
    case 'skip':
    case 'skipped':
      return 'スキップ';
    case 'running':
      return '実行中';
    default:
      return '未実行';
  }
}

/** Formats runner job execution mode into canonical Japanese. */
export function jobModeJa(mode?: string | null): string {
  switch ((mode ?? '').trim()) {
    case 'local':
      return 'ローカル自動実装';
    case 'github':
      return 'GitHub エージェント委譲';
    default:
      return '自動実装';
  }
}

/** Formats runner job status into canonical Japanese. */
export function jobStatusJa(status?: string | null): string {
  switch ((status ?? '').trim()) {
    case 'queued':
      return '待機中';
    case 'running':
      return '実行中';
    case 'succeeded':
      return '完了';
    case 'failed':
      return '失敗';
    case 'canceled':
    case 'cancelled':
      return '中断';
    default:
      return '未実行';
  }
}

/** Formats release scope-out / deferred decision categories into canonical Japanese. */
export function deferredCategoryJa(category?: string | null): string {
  switch ((category ?? '').trim()) {
    case 'wont':
      return '対象外';
    case 'deferred':
    default:
      return '次回以降へ延期';
  }
}

/** Formats GitHub Issue state & close reason into canonical Japanese. */
export function issueStateJa(state?: string | null, stateReason?: string | null): string {
  if ((state ?? '').trim() === 'open') return '未完了';
  return (stateReason ?? '').trim() === 'not_planned' ? '対応しない' : '完了';
}

/** Formats GitHub Release publication state into canonical Japanese. */
export function releaseStateJa(draft?: boolean, prerelease?: boolean): string {
  if (draft) return '下書き';
  if (prerelease) return 'プレリリース';
  return '公開済';
}

/** Formats AI provider identifiers into user-friendly Japanese labels. */
export function aiProviderJa(provider?: string | null): string {
  const key = (provider ?? '').trim().toLowerCase();
  if (!key || key === '-') return '未設定';
  if (key === 'mock' || key.startsWith('mock-')) return 'オフライン検証 AI';
  if (
    key === 'copilot-sdk' ||
    key.startsWith('copilot-sdk') ||
    key.startsWith('github-copilot-sdk')
  )
    return 'GitHub Copilot SDK';
  if (key.startsWith('antigravity-cli') || key.startsWith('antigravity') || key.startsWith('agy'))
    return 'Antigravity CLI (Gemini)';
  if (key.startsWith('gemini-cli')) return 'Google Gemini CLI';
  if (key.startsWith('gemini')) return 'Google Gemini API';
  if (key.startsWith('claude-cli')) return 'Claude Code CLI';
  if (key.startsWith('anthropic') || key.startsWith('claude')) return 'Claude API (Anthropic)';
  if (key.startsWith('codex-cli')) return 'OpenAI Codex CLI';
  if (key.startsWith('openai')) return 'OpenAI / Codex API';
  if (key === 'http' || key.includes('http')) return 'OpenAI 互換 API';
  if (key === 'cli' || key.includes('cli')) return 'Copilot CLI';
  if (key === 'error') return '接続エラー';
  return provider ?? 'AI プロバイダ';
}

/** Formats personal AI connection mode into user-friendly Japanese labels. */
export function aiConnectionModeJa(mode?: string | null): string {
  switch ((mode ?? '').trim()) {
    case 'oauth':
      return 'GitHub SSO';
    case 'local-cli':
      return 'ローカル CLI';
    case 'pat':
      return '個人トークン';
    case 'api-key':
      return '個人 API キー';
    default:
      return '個人セッション';
  }
}
