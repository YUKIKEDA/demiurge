// @relation(SPEC-017)
// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';

const svelteFiles = import.meta.glob(['../**/*.svelte'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('Issue #68: Modal unification & DarkSelect rollout', () => {
  it('uses ui/Modal.svelte with no hand-rolled modal backdrops in src/', () => {
    const offenders = Object.entries(svelteFiles)
      .filter(([file]) => !file.endsWith('/ui/Modal.svelte'))
      .filter(([, content]) => /class="(?:modal|sync-modal)-backdrop"/.test(content))
      .map(([file]) => file);
    expect(offenders).toEqual([]);
  });

  it('applies focusTrap to CommandPalette.svelte', () => {
    const cp = svelteFiles['../components/CommandPalette.svelte'] || '';
    expect(cp).toContain('use:focusTrap');
  });

  it('eliminates all native <select> elements and feature-area datalist from src/', () => {
    const selectOffenders = Object.entries(svelteFiles)
      .filter(([, content]) => /<select\b/.test(content))
      .map(([file]) => file);
    expect(selectOffenders).toEqual([]);

    const intake = svelteFiles['../components/IntakeGrillTab.svelte'] || '';
    expect(intake).not.toContain('feature-area-options');
  });

  it('removes duplicate admin login form from AiCopilotSection.svelte', () => {
    const ai = svelteFiles['../components/settings/AiCopilotSection.svelte'] || '';
    expect(ai).not.toContain('inlineAdminToken');
    expect(ai).toContain('onRequestAdminLogin');
  });

  it('adds keyboard-accessible column move buttons in ProjectBoardView.svelte', () => {
    const board = svelteFiles['../components/tasks/ProjectBoardView.svelte'] || '';
    expect(board).toContain('前の列へ移動');
    expect(board).toContain('次の列へ移動');
  });
});
