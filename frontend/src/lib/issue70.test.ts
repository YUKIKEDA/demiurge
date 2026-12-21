// @relation(SPEC-008)
// @relation(SPEC-017)
// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';

const svelteFiles = import.meta.glob(['../**/*.svelte'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('Issue #70: IA consolidation, spec detail sub-tabs, GitOps orphan filtering & CommandPalette', () => {
  it('consolidates market watch, value diagnosis, and proposal queue into DiscoveryTab', () => {
    const disc = svelteFiles['../components/DiscoveryTab.svelte'] || '';
    const marketView = svelteFiles['../components/discovery/MarketDiagnosisView.svelte'] || '';
    const stats = svelteFiles['../components/StatsTreemapTab.svelte'] || '';
    const intake = svelteFiles['../components/IntakeGrillTab.svelte'] || '';

    expect(disc).toContain('MarketDiagnosisView');
    expect(disc).toContain('discovery-subtab-watch');
    expect(disc).toContain('discovery-subtab-proposals');
    expect(marketView).toContain('/api/discovery/watchlists');
    expect(marketView).toContain('/api/discovery/diagnosis/run');
    expect(marketView).toContain('/api/upstream/proposals');

    expect(stats).not.toContain('/api/discovery/watchlists');
    expect(intake).not.toContain('/api/upstream/proposals');
    expect(intake).toContain('confirmDiscardIfDirty');
    expect(intake).toContain('handleBeforeUnloadGuard');
  });

  it('uses detail sub-tabs in SpecsRunnerTab and hides .jobs-drawer when jobs.length === 0', () => {
    const specs = svelteFiles['../components/SpecsRunnerTab.svelte'] || '';
    expect(specs).toContain('spec-detail-subtabs');
    expect(specs).toContain('spec-subtab-content');
    expect(specs).toContain('spec-subtab-dag');
    expect(specs).toContain('spec-subtab-impact');
    expect(specs).toContain('spec-subtab-history');
    expect(specs).toContain('{#if jobs.length > 0}');
  });

  it('registers all 7 navigation tabs including discovery in CommandPalette and shares GitOpsSyncModal', () => {
    const cp = svelteFiles['../components/CommandPalette.svelte'] || '';
    for (const id of [
      'tab-strategy',
      'tab-discovery',
      'tab-assurance',
      'tab-specs',
      'tab-matrix',
      'tab-tasks',
      'tab-intake',
      'tab-stats',
    ]) {
      expect(cp).toContain(id);
    }

    const disc = svelteFiles['../components/DiscoveryTab.svelte'] || '';
    const strategy = svelteFiles['../components/discovery/StrategyKpiView.svelte'] || '';
    expect(disc).toContain('GitOpsSyncModal');
    expect(strategy).toContain('GitOpsSyncModal');
  });
});
