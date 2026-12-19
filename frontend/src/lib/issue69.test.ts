// @relation(SPEC-015)
// @relation(SPEC-017)
// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';

const svelteFiles = import.meta.glob(['../**/*.svelte'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('Issue #69: TraceMatrix right-edge visibility & responsive off-canvas shell', () => {
  it('keeps TraceMatrix DEFAULT_COL_WIDTHS <= 960px and pins overall verdict right', () => {
    const matrix = svelteFiles['../components/TraceMatrixTab.svelte'] || '';
    const block = matrix.match(/DEFAULT_COL_WIDTHS[\s\S]*?=\s*\{([\s\S]*?)\};/);
    expect(block).not.toBeNull();
    const nums = [...(block?.[1] || '').matchAll(/:\s*(\d+)/g)].map((m) => Number(m[1]));
    expect(nums.length).toBe(8);
    const total = nums.reduce((a, b) => a + b, 0);
    expect(total).toBeLessThanOrEqual(960);
    expect(matrix).toContain('sticky-col-right');
    expect(matrix).toContain('matrix-filter-toggle-btn');
    expect(matrix).toContain('empty-cell');
  });

  it('implements off-canvas mobile sidebar <= 900px and mobile menu toggle in App.svelte', () => {
    const app = svelteFiles['../App.svelte'] || '';
    expect(app).toContain('mobile-menu-btn');
    expect(app).toContain('mobile-sidebar-backdrop');
    expect(app).toContain('viewportWidth <= 900');
    expect(app).toContain('viewportWidth <= 1366 || rightDetailOpen');
  });

  it('supports overlay drawer mode in AiChatPanel.svelte', () => {
    const chat = svelteFiles['../components/AiChatPanel.svelte'] || '';
    expect(chat).toContain('.ai-dock.overlay');
    expect(chat).toContain('@media (max-width: 1366px)');
  });
});
