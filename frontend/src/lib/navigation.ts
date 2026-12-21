// @relation(SPEC-012)
// @relation(SPEC-020)
/**
 * Browser-history synchronized navigation helpers for Demiurge.
 * Encodes and decodes active tab, sub-view, sub-mode, selected item/drawer key,
 * and feature-area filter into URL query parameters.
 */

import type { NavTabId } from './glossary';

export interface RouteState {
  tab: NavTabId;
  item: string;
  component: string;
  view: string;
  mode: string;
}

export interface HistoryEntryState extends RouteState {
  historyIndex: number;
}

const VALID_TABS = new Set<NavTabId>([
  'strategy',
  'discovery',
  'assurance',
  'specs',
  'matrix',
  'tasks',
  'intake',
  'stats',
]);

export function normalizeTab(raw: string | null | undefined): NavTabId {
  if (raw && VALID_TABS.has(raw as NavTabId)) {
    return raw as NavTabId;
  }
  return 'assurance';
}

export function normalizeRoute(route: Partial<RouteState>): RouteState {
  const tab = normalizeTab(route.tab);
  const rawItem = (route.item ?? '').trim();
  const rawComponent = (route.component ?? '').trim();
  const rawView = (route.view ?? '').trim();
  const rawMode = (route.mode ?? '').trim();

  switch (tab) {
    case 'strategy': {
      return { tab: 'strategy', item: '', component: '', view: '', mode: '' };
    }
    case 'discovery': {
      if (rawView === 'strategy') {
        return { tab: 'strategy', item: '', component: '', view: '', mode: '' };
      }
      const view = rawView === 'watch_diagnosis' || rawView === 'proposals' ? rawView : '';
      const item = view === '' ? rawItem : '';
      return { tab, item, component: '', view, mode: '' };
    }
    case 'assurance': {
      if (rawView === 'strategy') {
        return { tab: 'strategy', item: '', component: '', view: '', mode: '' };
      }
      const view = rawView === 'list' ? rawView : '';
      return { tab, item: rawItem, component: '', view, mode: '' };
    }
    case 'specs': {
      const mode = rawMode === 'flat' ? 'flat' : '';
      const view =
        rawItem && (rawView === 'dag' || rawView === 'impact' || rawView === 'history')
          ? rawView
          : '';
      return { tab, item: rawItem, component: rawComponent, view, mode };
    }
    case 'matrix': {
      return { tab, item: rawItem, component: rawComponent, view: '', mode: '' };
    }
    case 'tasks': {
      const view =
        rawView === 'board' || rawView === 'releases' || rawView === 'flow' ? rawView : '';
      return { tab, item: '', component: '', view, mode: '' };
    }
    case 'intake': {
      const mode = rawMode === 'manual' ? 'manual' : '';
      return { tab, item: '', component: '', view: '', mode };
    }
    case 'stats': {
      if (rawView === 'flow') {
        return { tab: 'tasks', item: '', component: '', view: 'flow', mode: '' };
      }
      return { tab, item: '', component: '', view: '', mode: '' };
    }
  }
}

export function parseRouteFromSearch(search: string): RouteState {
  const params = new URLSearchParams(search.startsWith('?') ? search.slice(1) : search);
  return normalizeRoute({
    tab: normalizeTab(params.get('tab')),
    item: params.get('item') ?? '',
    component: params.get('component') ?? '',
    view: params.get('view') ?? '',
    mode: params.get('mode') ?? '',
  });
}

export function buildSearchFromRoute(route: Partial<RouteState>): string {
  const normalized = normalizeRoute(route);
  const params = new URLSearchParams();
  if (normalized.tab !== 'assurance') {
    params.set('tab', normalized.tab);
  }
  if (normalized.view) {
    params.set('view', normalized.view);
  }
  if (normalized.mode) {
    params.set('mode', normalized.mode);
  }
  if (normalized.item) {
    params.set('item', normalized.item);
  }
  if (normalized.component) {
    params.set('component', normalized.component);
  }
  const qs = params.toString();
  return qs ? `?${qs}` : '';
}

export function routesEqual(a: Partial<RouteState>, b: Partial<RouteState>): boolean {
  const na = normalizeRoute(a);
  const nb = normalizeRoute(b);
  return (
    na.tab === nb.tab &&
    na.item === nb.item &&
    na.component === nb.component &&
    na.view === nb.view &&
    na.mode === nb.mode
  );
}

/** Human-readable Japanese breadcrumb suffix for active non-default sub-views or modes. */
export function subViewBreadcrumbLabel(route: Partial<RouteState>): string {
  const r = normalizeRoute(route);
  switch (r.tab) {
    case 'discovery':
      if (r.view === 'watch_diagnosis') return '市場ウォッチ & 価値診断';
      if (r.view === 'proposals') return '提案・承認キュー';
      return '';
    case 'assurance':
      if (r.view === 'list') return 'リスト';
      return '';
    case 'specs':
      if (r.view === 'dag') return '依存グラフ';
      if (r.view === 'impact') return '影響範囲';
      if (r.view === 'history') return '変更履歴';
      return '';
    case 'tasks':
      if (r.view === 'board') return 'プロジェクトボード';
      if (r.view === 'releases') return 'リリース計画';
      if (r.view === 'flow') return '開発フロー分析';
      return '';
    case 'intake':
      if (r.mode === 'manual') return '手動で直接作成';
      return '';
    case 'stats':
      return '';
    default:
      return '';
  }
}
