// @relation(SPEC-011)
// @relation(SPEC-020)

/**
 * Single Source of Truth for Demiurge's "機能領域" (Feature Area) taxonomy.
 *
 * Information Architecture Rule:
 * - REQ / SPEC / ADR each own 1 Feature Area (stored in `component`).
 * - User Story (STORY) represents cross-cutting user value (many-to-many) and
 *   automatically aggregates the Feature Areas of its child REQs / SPECs.
 * - All 5 screens (Quality Dashboard, Spec List, Trace Matrix, Create Wizard,
 *   Coverage Analysis) MUST use `featureLabel()` and the unified term "機能領域".
 */
export interface FeatureCatalogEntry {
  id: string;
  label: string;
  description: string;
}

export const FEATURE_CATALOG: readonly FeatureCatalogEntry[] = [
  { id: 'verify', label: '品質検証・保証', description: 'EARS構文検証・実測テスト・PR/CI整合性検証' },
  { id: 'ui', label: 'UI・操作性', description: 'ダッシュボード・6層グラフ・一覧・マトリクス・ナビゲーション' },
  { id: 'ai', label: 'AI支援・対話', description: 'AIトリアージ・深掘り質問・ドラフト生成・チャット・Copilot連携' },
  { id: 'db', label: '仕様管理・検索', description: 'FTS5全文検索・DAGトレーサビリティ・採番管理' },
  { id: 'ops', label: '運用・設定基盤', description: '起動設定・構造化ロギング・監査・RBAC・単一バイナリ運用' },
] as const;

const FEATURE_LABEL_BY_SLUG: Record<string, string> = {
  verify: '品質検証・保証',
  assurance: '品質検証・保証',
  github: '品質検証・保証',
  ui: 'UI・操作性',
  'web-ui': 'UI・操作性',
  ai: 'AI支援・対話',
  db: '仕様管理・検索',
  ops: '運用・設定基盤',
  config: '運用・設定基盤',
  runner: '自動実装',
};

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

export function statusJa(s?: string): string {
  if (!s) return '-';
  return STATUS_JA[s] ?? s;
}
