// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';

const svelteFiles = import.meta.glob(['../**/*.svelte'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('Initial load & polling performance guardrails', () => {
  it('defers strategy theme fetching until strategy view is active and avoids setInterval overlap in ProductAssuranceTab', () => {
    const assurance = svelteFiles['../components/ProductAssuranceTab.svelte'] || '';
    const mountBlock = assurance.match(/onMount\(\(\)\s*=>\s*\{([\s\S]*?)\}\);/);
    expect(mountBlock).not.toBeNull();
    expect(mountBlock?.[1] || '').not.toContain('loadStrategy');
    expect(assurance).not.toContain('window.setInterval');
    expect(assurance).toContain('pollRunningAssurance');
  });

  it('isolates SpecsRunnerTab route $effect with untrack so item selection and typing do not re-fetch /api/items', () => {
    const specs = svelteFiles['../components/SpecsRunnerTab.svelte'] || '';
    expect(specs).toContain('untrack');
    expect(specs).toContain('lastLoadedComp');
  });

  it('passes refresh=1 when manually refreshing GitHub workspace overview in TasksReleasesTab', () => {
    const tasks = svelteFiles['../components/TasksReleasesTab.svelte'] || '';
    expect(tasks).toContain("params.set('refresh', '1')");
    expect(tasks).toContain('loadAll(true)');
  });
});
