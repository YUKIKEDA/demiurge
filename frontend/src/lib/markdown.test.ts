import { describe, expect, it } from 'vitest';
import { renderMarkdown } from './markdown';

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

  it('escapes raw HTML tags to prevent XSS', () => {
    const html = renderMarkdown('<script>alert(1)</script>');
    expect(html).not.toContain('<script>');
    expect(html).toContain('&lt;script&gt;alert(1)&lt;/script&gt;');
  });

  it('handles empty input gracefully', () => {
    expect(renderMarkdown('')).toContain('本文なし');
  });
});
