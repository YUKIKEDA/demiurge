// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';

const svelteFiles = import.meta.glob(['../**/*.svelte'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('Initial load & polling performance guardrails', () => {
  it('defers strategy theme fetching until strategy view is active while keeping ProductAssuranceTab free of strategy polling', () => {
    const assurance = svelteFiles['../components/ProductAssuranceTab.svelte'] || '';
    const discovery = svelteFiles['../components/DiscoveryTab.svelte'] || '';
    const mountBlock = assurance.match(/onMount\(\(\)\s*=>\s*\{([\s\S]*?)\}\);/);
    expect(mountBlock).not.toBeNull();
    expect(mountBlock?.[1] || '').not.toContain('loadStrategy');
    expect(mountBlock?.[1] || '').toContain('loadAssurance(false)');
    expect(assurance).not.toContain('window.setInterval');
    expect(assurance).toContain('pollRunningAssurance');
    expect(discovery).toMatch(/subView === 'strategy'[\s\S]*?<StrategyKpiView/);
  });

  it('isolates SpecsRunnerTab route $effect with untrack and preserves in-tab filterComponent on item selection', () => {
    const specs = svelteFiles['../components/SpecsRunnerTab.svelte'] || '';
    expect(specs).toContain('untrack');
    expect(specs).toContain('lastLoadedComp');
    const effectMatch = specs.match(
      /const compChanged = comp !== lastLoadedComp;([\s\S]*?)if \(key && key !== lastLoadedKey\)/,
    );
    expect(effectMatch).not.toBeNull();
    const effectPrefix = effectMatch?.[1] || '';
    expect(effectPrefix).not.toMatch(/^\s*filterComponent = comp;/);
    expect(effectPrefix).toContain('else if (compChanged)');
  });

  it('passes refresh=1 when manually refreshing GitHub workspace overview in TasksReleasesTab', () => {
    const tasks = svelteFiles['../components/TasksReleasesTab.svelte'] || '';
    expect(tasks).toContain("params.set('refresh', '1')");
    expect(tasks).toContain('loadAll(true)');
  });
});
