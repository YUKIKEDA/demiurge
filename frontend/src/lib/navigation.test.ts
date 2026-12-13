import { describe, expect, it } from 'vitest';
import {
  buildSearchFromRoute,
  normalizeRoute,
  normalizeTab,
  parseRouteFromSearch,
  routesEqual,
} from './navigation';

describe('Browser-history navigation helpers (SPEC-012)', () => {
  it('defaults unknown or missing tab query to assurance', () => {
    expect(normalizeTab(null)).toBe('assurance');
    expect(normalizeTab('unknown')).toBe('assurance');
    expect(parseRouteFromSearch('')).toEqual({ tab: 'assurance', item: '', component: '' });
  });

  it('round-trips tab, item, and component query parameters cleanly', () => {
    const route = { tab: 'specs' as const, item: 'SPEC-011', component: 'ui' };
    const search = buildSearchFromRoute(route);
    expect(search).toBe('?tab=specs&item=SPEC-011&component=ui');
    expect(parseRouteFromSearch(search)).toEqual(route);
  });

  it('omits query string for default assurance landing route', () => {
    expect(buildSearchFromRoute({ tab: 'assurance', item: 'SPEC-001', component: 'ui' })).toBe('');
    expect(normalizeRoute({ tab: 'matrix', item: 'SPEC-001', component: 'ui' })).toEqual({
      tab: 'matrix',
      item: '',
      component: '',
    });
  });

  it('compares normalized routes accurately', () => {
    expect(
      routesEqual(
        { tab: 'specs', item: 'SPEC-012', component: '' },
        { tab: 'specs', item: ' SPEC-012 ', component: ' ' },
      ),
    ).toBe(true);
    expect(
      routesEqual(
        { tab: 'specs', item: 'SPEC-012', component: '' },
        { tab: 'specs', item: 'SPEC-013', component: '' },
      ),
    ).toBe(false);
  });
});
