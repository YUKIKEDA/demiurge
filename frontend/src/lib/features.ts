// @relation(SPEC-011)
// @relation(SPEC-020)

/**
 * Single Source of Truth for Demiurge's "機能領域" (Feature Area), item types,
 * lifecycle statuses, and verification verdicts across all screens.
 *
 * Information Architecture Rule:
 * - REQ / SPEC / ADR each own 1 Feature Area (stored in `component`).
 * - User Story (STORY) represents cross-cutting user value (many-to-many) and
 *   automatically aggregates the Feature Areas of its child REQs / SPECs.
 * - All screens MUST use these canonical helpers rather than ad-hoc inline labels.
 */
export interface FeatureCatalogEntry {
  id: string;
  label: string;
  description: string;
}

export const FEATURE_CATALOG: readonly FeatureCatalogEntry[] = [
  {
    id: 'verify',
    label: '品質検証・保証',
    description: '記述ルール準拠・実測テスト・PR/CI整合性検証',
  },
  {
    id: 'ui',
    label: 'UI・操作性',
    description: 'ダッシュボード・6層グラフ・一覧・マトリクス・ナビゲーション',
  },
  {
    id: 'ai',
    label: 'AI支援・対話',
    description: 'AIトリアージ・深掘り質問・ドラフト生成・チャット・Copilot連携',
  },
  { id: 'db', label: '仕様管理・検索', description: '全文検索・依存関係トレース・採番管理' },
  {
    id: 'ops',
    label: '運用・設定基盤',
    description: '起動設定・構造化ロギング・監査・RBAC・単一バイナリ運用',
  },
] as const;

const FEATURE_LABEL_BY_SLUG: Record<string, string> = {
  verify: '品質検証・保証',
  assurance: '品質検証・保証',
  github: '品質検証・保証',
  'github-sync': '品質検証・保証',
  ui: 'UI・操作性',
  'web-ui': 'UI・操作性',
  ai: 'AI支援・対話',
  db: '仕様管理・検索',
  specs: '仕様管理・検索',
  ops: '運用・設定基盤',
  config: '運用・設定基盤',
  auth: '運用・設定基盤',
  core: '運用・設定基盤',
  runner: '運用・設定基盤',
};

export function canonicalFeatureId(raw?: string | null): string {
  const key = (raw || '').trim().toLowerCase();
  if (!key || key === '(未分類)') return '';
  switch (key) {
    case 'verify':
    case 'assurance':
    case 'github':
    case 'github-sync':
      return 'verify';
    case 'ui':
    case 'web-ui':
      return 'ui';
    case 'ai':
      return 'ai';
    case 'db':
    case 'specs':
      return 'db';
    case 'ops':
    case 'config':
    case 'auth':
    case 'core':
    case 'runner':
      return 'ops';
    default:
      return key;
  }
}

export function featureLabel(raw?: string | null): string {
  const key = (raw || '').trim();
  if (!key || key === '(未分類)') return '未分類';
  return FEATURE_LABEL_BY_SLUG[key.toLowerCase()] ?? key;
}

export const ITEM_TYPE_JA: Record<string, string> = {
  story: 'ユーザーストーリー (STORY)',
  req: '業務要件 (REQ)',
  spec: '外部仕様 (SPEC)',
  adr: '設計判断 (ADR)',
  task: 'タスク (TASK)',
};

export const LAYER_LABEL_JA: Record<string, string> = {
  product: 'プロダクト方針',
  story: 'ユーザーストーリー',
  req: '要件',
  spec: '仕様',
  impl: '実装証跡',
  test: 'テスト保証',
};

export const STATUS_JA: Record<string, string> = {
  draft: '下書き',
  approved: '承認済',
  in_progress: '進行中',
  done: '完了',
  deprecated: '廃止',
};

export function itemTypeJa(t?: string): string {
  if (!t) return '-';
  return ITEM_TYPE_JA[t] ?? t;
}

export function layerLabelJa(layer?: string): string {
  if (!layer) return '-';
  return LAYER_LABEL_JA[layer] ?? layer;
}

export function statusJa(s?: string): string {
  if (!s) return '-';
  return STATUS_JA[s] ?? s;
}

/** Canonical overall consistency verdict label used across Matrix, Drawer, Stats, and Specs. */
export function verdictJa(v?: string): string {
  switch (v) {
    case 'consistent':
    case 'verified':
      return '整合済';
    case 'inconsistent':
    case 'failed':
      return '不整合';
    case 'warning':
      return '要確認';
    case 'static_ok':
      return '静的OK';
    default:
      return '未検証';
  }
}

export function verdictClass(v?: string): 'ok' | 'ng' | 'warn' | 'neutral' {
  switch (v) {
    case 'consistent':
    case 'verified':
      return 'ok';
    case 'inconsistent':
    case 'failed':
      return 'ng';
    case 'warning':
      return 'warn';
    default:
      return 'neutral';
  }
}

export function verdictIcon(
  v?: string,
): 'check-circle' | 'x-circle' | 'alert-triangle' | 'circle-dot' {
  switch (v) {
    case 'consistent':
    case 'verified':
      return 'check-circle';
    case 'inconsistent':
    case 'failed':
      return 'x-circle';
    case 'warning':
      return 'alert-triangle';
    default:
      return 'circle-dot';
  }
}

/** Canonical stage result label for ① 構造検証. */
export function structuralStatusJa(status?: string): string {
  switch (status) {
    case 'ok':
      return 'PASS';
    case 'warning':
      return '要確認';
    case 'error':
    case 'fail':
      return 'FAIL';
    default:
      return '未実行';
  }
}

/** Canonical stage result label for ② テスト検証. */
export function ciStatusJa(ci?: string): string {
  switch (ci) {
    case 'success':
    case 'pass':
      return 'PASS';
    case 'failure':
    case 'fail':
      return 'FAIL';
    case 'pending':
      return '実行中';
    default:
      return '未実行';
  }
}
