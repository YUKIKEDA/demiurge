// @relation(SPEC-012)
/**
 * Browser-history synchronized navigation helpers for Demiurge.
 * Encodes and decodes active tab, selected item key, and component filter into URL query parameters.
 */

import type { NavTabId } from './glossary';

export interface RouteState {
  tab: NavTabId;
  item: string;
  component: string;
}

export interface HistoryEntryState extends RouteState {
  historyIndex: number;
}

const VALID_TABS = new Set<NavTabId>([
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
  const item = (route.item ?? '').trim();
  const component = (route.component ?? '').trim();
  if (tab !== 'specs') {
    return { tab, item: '', component: '' };
  }
  return { tab, item, component };
}

export function parseRouteFromSearch(search: string): RouteState {
  const params = new URLSearchParams(search.startsWith('?') ? search.slice(1) : search);
  return normalizeRoute({
    tab: normalizeTab(params.get('tab')),
    item: params.get('item') ?? '',
    component: params.get('component') ?? '',
  });
}

export function buildSearchFromRoute(route: RouteState): string {
  const normalized = normalizeRoute(route);
  const params = new URLSearchParams();
  if (normalized.tab !== 'assurance') {
    params.set('tab', normalized.tab);
  }
  if (normalized.tab === 'specs' && normalized.item) {
    params.set('item', normalized.item);
  }
  if (normalized.tab === 'specs' && normalized.component) {
    params.set('component', normalized.component);
  }
  const qs = params.toString();
  return qs ? `?${qs}` : '';
}

export function routesEqual(a: RouteState, b: RouteState): boolean {
  const na = normalizeRoute(a);
  const nb = normalizeRoute(b);
  return na.tab === nb.tab && na.item === nb.item && na.component === nb.component;
}
