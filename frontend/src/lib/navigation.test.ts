// @relation(SPEC-012)
// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';
import {
  buildSearchFromRoute,
  normalizeRoute,
  normalizeTab,
  parseRouteFromSearch,
  routesEqual,
  subViewBreadcrumbLabel,
} from './navigation';

describe('Browser-history navigation helpers (SPEC-012 / Issue #71)', () => {
  it('defaults unknown or missing tab query to assurance', () => {
    expect(normalizeTab(null)).toBe('assurance');
    expect(normalizeTab('unknown')).toBe('assurance');
    expect(parseRouteFromSearch('')).toEqual({
      tab: 'assurance',
      item: '',
      component: '',
      view: '',
      mode: '',
    });
  });

  it('round-trips tab, item, component, view, and mode query parameters cleanly', () => {
    const specsRoute = {
      tab: 'specs' as const,
      item: 'SPEC-011',
      component: 'ui',
      view: 'dag',
      mode: 'flat',
    };
    const search = buildSearchFromRoute(specsRoute);
    expect(search).toBe('?tab=specs&view=dag&mode=flat&item=SPEC-011&component=ui');
    expect(parseRouteFromSearch(search)).toEqual(specsRoute);
  });

  it('supports sub-views, modes, and detail drawer item state across all 7 tabs', () => {
    expect(buildSearchFromRoute({ tab: 'assurance', item: '', component: '' })).toBe('');
    expect(
      parseRouteFromSearch(buildSearchFromRoute({ tab: 'assurance', view: 'list', item: '' })),
    ).toEqual({
      tab: 'assurance',
      view: 'list',
      item: '',
      component: '',
      mode: '',
    });
    expect(
      parseRouteFromSearch(
        buildSearchFromRoute({ tab: 'assurance', view: '', item: 'spec:SPEC-001' }),
      ),
    ).toEqual({
      tab: 'assurance',
      view: '',
      item: 'spec:SPEC-001',
      component: '',
      mode: '',
    });
    expect(
      parseRouteFromSearch(
        buildSearchFromRoute({ tab: 'discovery', view: 'watch_diagnosis', item: 'INSIGHT-001' }),
      ),
    ).toEqual({
      tab: 'discovery',
      view: 'watch_diagnosis',
      item: '',
      component: '',
      mode: '',
    });
    expect(
      parseRouteFromSearch(
        buildSearchFromRoute({ tab: 'matrix', item: 'SPEC-020', component: 'ui' }),
      ),
    ).toEqual({
      tab: 'matrix',
      item: 'SPEC-020',
      component: 'ui',
      view: '',
      mode: '',
    });
    expect(parseRouteFromSearch(buildSearchFromRoute({ tab: 'tasks', view: 'releases' }))).toEqual({
      tab: 'tasks',
      view: 'releases',
      item: '',
      component: '',
      mode: '',
    });
    expect(parseRouteFromSearch(buildSearchFromRoute({ tab: 'intake', mode: 'manual' }))).toEqual({
      tab: 'intake',
      mode: 'manual',
      view: '',
      item: '',
      component: '',
    });
    expect(parseRouteFromSearch(buildSearchFromRoute({ tab: 'tasks', view: 'flow' }))).toEqual({
      tab: 'tasks',
      view: 'flow',
      mode: '',
      item: '',
      component: '',
    });
    expect(parseRouteFromSearch('?tab=stats&view=flow')).toEqual({
      tab: 'tasks',
      view: 'flow',
      mode: '',
      item: '',
      component: '',
    });
    expect(parseRouteFromSearch('?tab=strategy')).toEqual({
      tab: 'strategy',
      mode: '',
      view: '',
      item: '',
      component: '',
    });
    expect(parseRouteFromSearch('?tab=assurance&view=strategy')).toEqual({
      tab: 'strategy',
      view: '',
      mode: '',
      item: '',
      component: '',
    });
    expect(parseRouteFromSearch('?tab=discovery&view=strategy')).toEqual({
      tab: 'strategy',
      view: '',
      mode: '',
      item: '',
      component: '',
    });
  });

  it('drops invalid sub-view combinations and compares normalized routes accurately', () => {
    expect(normalizeRoute({ tab: 'specs', item: '', view: 'dag', mode: 'tree' })).toEqual({
      tab: 'specs',
      item: '',
      component: '',
      view: '',
      mode: '',
    });
    expect(
      routesEqual(
        { tab: 'specs', item: 'SPEC-012', component: '', view: 'impact', mode: '' },
        { tab: 'specs', item: ' SPEC-012 ', component: ' ', view: ' impact ', mode: 'tree' },
      ),
    ).toBe(true);
    expect(routesEqual({ tab: 'matrix', item: 'SPEC-012' }, { tab: 'matrix', item: '' })).toBe(
      false,
    );
    expect(subViewBreadcrumbLabel({ tab: 'specs', item: 'SPEC-001', view: 'history' })).toBe(
      '変更履歴',
    );
    expect(subViewBreadcrumbLabel({ tab: 'tasks', view: 'releases' })).toBe('リリース計画');
    expect(subViewBreadcrumbLabel({ tab: 'tasks', view: 'flow' })).toBe('開発フロー分析');
    expect(subViewBreadcrumbLabel({ tab: 'strategy' })).toBe('');
  });
});
