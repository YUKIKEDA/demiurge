// @relation(SPEC-018)
// @relation(SPEC-020)
// @relation(SPEC-022)
import { describe, expect, it } from 'vitest';
import { renderMarkdown, sanitizeUrl } from './markdown';

describe('renderMarkdown', () => {
  it('renders headings, EARS bullet lists, bold, and inline code', () => {
    const md = [
      '## 受け入れ条件 (EARS記法)',
      '- **AC-1:** `SPEC-001` を検索したとき該当項目を返すこと。',
    ].join('\n');
    const html = renderMarkdown(md);
    expect(html).toContain('<h3>受け入れ条件 (EARS記法)</h3>');
    expect(html).toContain('<ul>');
    expect(html).toContain('<strong>AC-1:</strong>');
    expect(html).toContain('<code>SPEC-001</code>');
  });

  it('renders fenced code blocks with language class and escapes HTML inside code', () => {
    const md = ['```go', 'if a < b && c > 0 {', '  fmt.Println("<script>")', '}', '```'].join('\n');
    const html = renderMarkdown(md);
    expect(html).toContain('<pre class="md-code-block"><code class="language-go">');
    expect(html).toContain('if a &lt; b &amp;&amp; c &gt; 0 {');
    expect(html).toContain('&lt;script&gt;');
    expect(html).not.toContain('<script>');
  });

  it('renders GFM pipe tables with alignment', () => {
    const md = [
      '| 項目 | 状態 | 件数 |',
      '| :--- | :---: | ---: |',
      '| SPEC-001 | **PASS** | `3` |',
      '| SPEC-002 | OK | 2 |',
    ].join('\n');
    const html = renderMarkdown(md);
    expect(html).toContain('<div class="md-table-wrap"><table>');
    expect(html).toContain('<th style="text-align:left">項目</th>');
    expect(html).toContain('<th style="text-align:center">状態</th>');
    expect(html).toContain('<th style="text-align:right">件数</th>');
    expect(html).toContain('<td style="text-align:center"><strong>PASS</strong></td>');
    expect(html).toContain('<td style="text-align:right"><code>3</code></td>');
  });

  it('renders ordered lists and blockquotes', () => {
    const md = ['1. 手順一', '2. 手順二', '', '> 重要な補足メモ', '> - 引用内の箇条書き'].join(
      '\n',
    );
    const html = renderMarkdown(md);
    expect(html).toContain('<ol>');
    expect(html).toContain('<li>手順一</li>');
    expect(html).toContain('<li>手順二</li>');
    expect(html).toContain('<blockquote>');
    expect(html).toContain('<p>重要な補足メモ</p>');
    expect(html).toContain('<li>引用内の箇条書き</li>');
  });

  it('renders safe external and relative links with rel/target attributes', () => {
    const md = [
      '[GitHub](https://github.com/YUKIKEDA/demiurge)',
      '[仕様画面](/?tab=specs&item=SPEC-001)',
      '[セクション](#ac-1)',
      '[`SPEC-001`](/?tab=specs&item=SPEC-001)',
    ].join('\n');
    const html = renderMarkdown(md);
    expect(html).toContain(
      '<a href="https://github.com/YUKIKEDA/demiurge" target="_blank" rel="noopener noreferrer">GitHub</a>',
    );
    expect(html).toContain('<a href="/?tab=specs&amp;item=SPEC-001">仕様画面</a>');
    expect(html).toContain('<a href="#ac-1">セクション</a>');
    expect(html).toContain('<a href="/?tab=specs&amp;item=SPEC-001"><code>SPEC-001</code></a>');
    expect(html).not.toContain('MDTOK');
  });

  it('escapes raw HTML tags and neutralizes dangerous link schemes (XSS prevention)', () => {
    const malicious = [
      '<script>alert(1)</script>',
      '<img src=x onerror=alert(2)>',
      '[click me](javascript:alert(3))',
      '[data xss](data:text/html,<script>alert(4)</script>)',
      '[proto-rel](//evil.example/payload)',
    ].join('\n');
    const html = renderMarkdown(malicious);
    expect(html).not.toContain('<script>');
    expect(html).not.toContain('<img');
    expect(html).not.toContain('javascript:');
    expect(html).not.toContain('data:text/html');
    expect(html).not.toContain('evil.example');
    expect(html).toContain('&lt;script&gt;alert(1)&lt;/script&gt;');
    expect(html).toContain('click me');
    expect(sanitizeUrl('JaVaScRiPt:alert(1)')).toBeNull();
    expect(sanitizeUrl('vbscript:msgbox(1)')).toBeNull();
    expect(sanitizeUrl('https://example.com')).toBe('https://example.com');
  });

  it('handles empty input gracefully', () => {
    expect(renderMarkdown('')).toContain('本文なし');
  });
});
