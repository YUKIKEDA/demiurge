import { beforeAll, describe, expect, it } from 'vitest';

const raw = import.meta.glob(['../../index.html', '../**/*.svelte'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;
const { '../../index.html': html = '', ...svelte } = raw;
const defs = (s: string) => new Set([...s.matchAll(/(--[\w-]+)\s*:/g)].map((m) => m[1]));
const comp = (n: string) => svelte[`../components/${n}.svelte`];
let css = '';
const all = () => Object.entries({ '../app.css': css, ...svelte });

beforeAll(async () => {
  const mod = 'node:fs';
  const fs = (await import(/* @vite-ignore */ mod)) as {
    readFileSync: (p: URL, e: string) => string;
  };
  css = fs.readFileSync(new URL('../app.css', import.meta.url), 'utf8');
});

describe('Design System (Issue #67 / SPEC-020)', () => {
  it('removes Google Fonts', () => {
    expect(html.length).toBeGreaterThan(0);
    expect(html).not.toMatch(/fonts\.g(oogleapis|static)\.com/);
  });

  it('defines tokens and utilities', () => {
    expect(Object.keys(svelte)).toContain('../App.svelte');
    for (const t of 'color-scheme: dark|prefers-reduced-motion: reduce|--text-xs: 12px|--text-sm: 13px|--text-base: 14px|--text-md: 16px|--text-lg: 18px|--text-xl: 22px|--surface:|--surface-2:|--card-bg:|--bg-elev:|--radius:|--radius-sm:|--radius-lg:|--font-mono:|--danger:|--text-muted:|--accent-soft:|.badge.danger|.badge.subtle|.badge.prio|.btn.primary|.btn-primary|.ico-blue|.ico-info|.mono'.split(
      '|',
    )) {
      expect(css).toContain(t);
    }
  });

  it('resolves all CSS variables', () => {
    const g = defs(css);
    const miss = all().flatMap(([f, c]) => {
      const loc = defs(c);
      return [...c.matchAll(/var\(\s*(--[\w-]+)/g)]
        .filter((m) => !g.has(m[1]) && !loc.has(m[1]))
        .map((m) => f + ':' + m[1]);
    });
    expect(miss).toEqual([]);
  });

  it('bans <12px CSS and SVG font-size', () => {
    const bad: string[] = [];
    for (const [f, c] of all()) {
      for (const m of c.matchAll(/font-size\s*:\s*([0-9.]+)(px|rem)\b/g))
        if ((m[2] === 'rem' ? +m[1] * 16 : +m[1]) < 12) bad.push(f + ':' + m[0]);
      for (const m of c.matchAll(/font-size="([0-9.]+)"/g))
        if (+m[1] < 12) bad.push(f + ':' + m[0]);
    }
    expect(bad).toEqual([]);
  });

  it('enforces WCAG AA contrast and no uppercase headers', () => {
    expect(comp('StatsTreemapTab')).toMatch(/\.mode-seg-btn\.active\s*\{[^}]*color:\s*#0b0d12/s);
    expect(comp('DiscoveryTab')).toMatch(/\.pill\.active\s*\{[^}]*color:\s*#8cc5ff/s);
    expect(comp('CommandPalette')).not.toMatch(
      /\.cp-group-label\s*\{[^}]*text-transform:\s*uppercase/s,
    );
  });
});
