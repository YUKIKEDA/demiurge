import { beforeAll, describe, expect, it } from 'vitest';

const raw = import.meta.glob(['../../index.html', '../**/*.svelte'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;
const { '../../index.html': html = '', ...svelte } = raw;

const stripCssComments = (s: string) => s.replace(/\/\*[\s\S]*?\*\//g, '');
const defs = (s: string) =>
  new Set([...stripCssComments(s).matchAll(/(--[\w-]+)\s*:/g)].map((m) => m[1]));
const comp = (n: string) => svelte[`../components/${n}.svelte`];
let css = '';
const all = () => Object.entries({ '../app.css': css, ...svelte });

function parseHexColor(hex: string): [number, number, number] {
  const clean = hex.trim().replace(/^#/, '');
  const full =
    clean.length === 3
      ? clean
          .split('')
          .map((c) => c + c)
          .join('')
      : clean;
  return [
    parseInt(full.slice(0, 2), 16),
    parseInt(full.slice(2, 4), 16),
    parseInt(full.slice(4, 6), 16),
  ];
}

function blendRgbaOnHex(rgba: string, bgHex: string): [number, number, number] {
  const m = /rgba\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*,\s*([0-9.]+)\s*\)/.exec(rgba);
  if (!m) throw new Error(`Invalid rgba: ${rgba}`);
  const [r, g, b, a] = [+m[1], +m[2], +m[3], +m[4]];
  const [br, bg, bb] = parseHexColor(bgHex);
  return [
    Math.round(r * a + br * (1 - a)),
    Math.round(g * a + bg * (1 - a)),
    Math.round(b * a + bb * (1 - a)),
  ];
}

function toLinearChannel(v: number): number {
  const s = v / 255;
  return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
}

function relativeLuminance([r, g, b]: [number, number, number]): number {
  return 0.2126 * toLinearChannel(r) + 0.7152 * toLinearChannel(g) + 0.0722 * toLinearChannel(b);
}

function contrastRatio(fg: [number, number, number], bg: [number, number, number]): number {
  const l1 = relativeLuminance(fg);
  const l2 = relativeLuminance(bg);
  const lighter = Math.max(l1, l2);
  const darker = Math.min(l1, l2);
  return (lighter + 0.05) / (darker + 0.05);
}

function extractRootVar(cssText: string, name: string): string {
  const m = new RegExp(`${name}\\s*:\\s*([^;]+);`).exec(stripCssComments(cssText));
  if (!m) throw new Error(`Missing token ${name}`);
  return m[1].trim();
}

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

  it('defines tokens and utilities including --border-control', () => {
    expect(Object.keys(svelte)).toContain('../App.svelte');
    for (const t of 'color-scheme: dark|prefers-reduced-motion: reduce|--text-xs: 12px|--text-sm: 13px|--text-base: 14px|--text-md: 16px|--text-lg: 18px|--text-xl: 22px|--border-control:|--surface:|--surface-2:|--card-bg:|--bg-elev:|--radius:|--radius-sm:|--radius-lg:|--font-mono:|--danger:|--text-muted:|--accent-soft:|.badge.danger|.badge.subtle|.badge.prio|.btn.primary|.btn-primary|.ico-blue|.ico-info|.mono'.split(
      '|',
    )) {
      expect(css).toContain(t);
    }
  });

  it('resolves all CSS variables outside comments', () => {
    const g = defs(css);
    const miss = all().flatMap(([f, c]) => {
      const clean = stripCssComments(c);
      const loc = defs(clean);
      return [...clean.matchAll(/var\(\s*(--[\w-]+)/g)]
        .filter((m) => !g.has(m[1]) && !loc.has(m[1]))
        .map((m) => f + ':' + m[1]);
    });
    expect(miss).toEqual([]);
  });

  it('enforces 6-step typography tokens and bans <12px or hardcoded CSS font-size literals', () => {
    const bad: string[] = [];
    for (const [f, c] of all()) {
      for (const m of c.matchAll(/font-size\s*:\s*([0-9.]+)(px|rem|em)\b/g)) {
        bad.push(f + ':' + m[0]);
      }
      for (const m of c.matchAll(/font-size="([0-9.]+)"/g)) {
        if (+m[1] < 12) bad.push(f + ':' + m[0]);
      }
    }
    expect(bad).toEqual([]);
  });

  it('verifies real WCAG 2.1 AA relative luminance contrast (>=4.5:1 text, >=3:1 control border)', () => {
    const surfaces = ['--bg', '--panel', '--panel-2', '--panel-3', '--panel-hover'].map((k) => [
      k,
      parseHexColor(extractRootVar(css, k)),
    ]) as Array<[string, [number, number, number]]>;
    const textTokens = [
      '--text',
      '--text-sec',
      '--text-dim',
      '--muted',
      '--amber',
      '--green',
      '--red',
      '--blue',
    ];

    for (const tok of textTokens) {
      const fg = parseHexColor(extractRootVar(css, tok));
      for (const [surfName, bg] of surfaces) {
        const ratio = contrastRatio(fg, bg);
        expect(ratio, `${tok} on ${surfName} must be >= 4.5:1`).toBeGreaterThanOrEqual(4.5);
      }
    }

    // Primary button (#0b0d12 on --amber) >= 4.5:1
    expect(
      contrastRatio(parseHexColor('#0b0d12'), parseHexColor(extractRootVar(css, '--amber'))),
    ).toBeGreaterThanOrEqual(4.5);

    // Interactive form control border (--border-control blended on --bg and --panel) >= 3.0:1 (WCAG 1.4.11)
    const borderCtrl = extractRootVar(css, '--border-control');
    for (const surfKey of ['--bg', '--panel']) {
      const surfHex = extractRootVar(css, surfKey);
      const blended = blendRgbaOnHex(borderCtrl, surfHex);
      expect(
        contrastRatio(blended, parseHexColor(surfHex)),
        `--border-control on ${surfKey} must be >= 3.0:1`,
      ).toBeGreaterThanOrEqual(3.0);
    }

    expect(css).toMatch(/\.ui-seg-btn\.active\s*\{[^}]*color:\s*#0b0d12/s);
    expect(css).toMatch(/\.btn\.secondary\s*\{[^}]*border-color:\s*var\(--border-control\)/s);
    expect(css).toMatch(/\.ui-segmented\s*\{[^}]*border:\s*1px solid var\(--border-control\)/s);
    expect(comp('DiscoveryTab')).toMatch(/\.pill\.active\s*\{[^}]*color:\s*#8cc5ff/s);
    expect(comp('CommandPalette')).not.toMatch(
      /\.cp-group-label\s*\{[^}]*text-transform:\s*uppercase/s,
    );
  });
});
