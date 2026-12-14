// @relation(SPEC-018)
// @relation(SPEC-020)
// @relation(SPEC-022)

function escapeHtml(s: string): string {
  return s.replace(
    /[&<>"']/g,
    (c) =>
      ({
        '&': '&amp;',
        '<': '&lt;',
        '>': '&gt;',
        '"': '&quot;',
        "'": '&#39;',
      })[c] || c,
  );
}

/**
 * Validates and sanitizes a URL for use in Markdown links.
 * Allows http(s)://, mailto:, relative paths (/, ./, ../), and #anchors.
 * Rejects dangerous schemes such as javascript:, data:, vbscript:, and protocol-relative //.
 */
export function sanitizeUrl(rawUrl: string): string | null {
  let cleaned = '';
  for (let i = 0; i < rawUrl.length; i++) {
    const code = rawUrl.charCodeAt(i);
    if (code > 0x1f && code !== 0x7f) cleaned += rawUrl[i];
  }
  cleaned = cleaned.trim();
  if (!cleaned) return null;
  if (cleaned.startsWith('//')) return null;
  if (
    cleaned.startsWith('#') ||
    cleaned.startsWith('/') ||
    cleaned.startsWith('./') ||
    cleaned.startsWith('../')
  ) {
    return cleaned;
  }
  const schemeMatch = cleaned.match(/^([a-zA-Z][a-zA-Z0-9+.-]*):/);
  if (!schemeMatch) {
    return null;
  }
  const scheme = schemeMatch[1].toLowerCase();
  if (scheme === 'http' || scheme === 'https' || scheme === 'mailto') {
    return cleaned;
  }
  return null;
}

function formatEmphasis(escaped: string): string {
  return escaped
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/~~([^~]+)~~/g, '<del>$1</del>')
    .replace(/(^|[^*])\*([^*\n]+)\*(?!\*)/g, '$1<em>$2</em>');
}

export function renderInline(text: string): string {
  const tokens: string[] = [];
  const stash = (html: string): string => {
    const idx = tokens.length;
    tokens.push(html);
    return `\uE000MDTOK${idx}\uE001`;
  };
  const restoreTokens = (s: string): string =>
    s.replace(/\uE000MDTOK(\d+)\uE001/g, (_m, idxStr: string) => tokens[Number(idxStr)] ?? '');

  // 1. Extract inline code spans first so markdown inside `code` is not parsed.
  let work = text.replace(/`([^`]+)`/g, (_m, code: string) =>
    stash(`<code>${escapeHtml(code)}</code>`),
  );

  // 2. Parse Markdown links [label](url) with strict URL sanitization.
  work = work.replace(
    /\[([^\]]+)\]\(([^)\s]+(?:\s+"[^"]*")?)\)/g,
    (_m, label: string, rawTarget: string) => {
      const urlPart = rawTarget.replace(/\s+"[^"]*"$/, '').trim();
      const safeUrl = sanitizeUrl(urlPart);
      const formattedLabel = restoreTokens(formatEmphasis(escapeHtml(label)));
      if (!safeUrl) {
        return stash(formattedLabel);
      }
      const isExternal = /^https?:\/\//i.test(safeUrl);
      const attrs = isExternal ? ' target="_blank" rel="noopener noreferrer"' : '';
      return stash(`<a href="${escapeHtml(safeUrl)}"${attrs}>${formattedLabel}</a>`);
    },
  );

  // 3. Escape remaining raw HTML and apply inline emphasis.
  let html = formatEmphasis(escapeHtml(work));

  // 4. Restore stashed HTML tokens (code spans and sanitized links).
  html = restoreTokens(html);
  return html;
}

function isTableSeparator(line: string): boolean {
  const trimmed = line.trim();
  if (!trimmed.includes('|') && !/^:?-{3,}:?$/.test(trimmed)) return false;
  const cells = splitTableRow(trimmed);
  if (cells.length === 0) return false;
  return cells.every((c) => /^:?-{3,}:?$/.test(c.trim()));
}

function splitTableRow(line: string): string[] {
  let trimmed = line.trim();
  if (trimmed.startsWith('|')) trimmed = trimmed.slice(1);
  if (trimmed.endsWith('|')) trimmed = trimmed.slice(0, -1);
  return trimmed.split('|').map((c) => c.trim());
}

function parseTableAlignments(sepLine: string): ('left' | 'center' | 'right' | '')[] {
  return splitTableRow(sepLine).map((cell) => {
    const t = cell.trim();
    const left = t.startsWith(':');
    const right = t.endsWith(':');
    if (left && right) return 'center';
    if (right) return 'right';
    if (left) return 'left';
    return '';
  });
}

function renderBlock(md: string): string {
  const lines = md.replace(/\r\n/g, '\n').split('\n');
  const out: string[] = [];
  let listType: 'ul' | 'ol' | null = null;

  const closeList = () => {
    if (listType) {
      out.push(`</${listType}>`);
      listType = null;
    }
  };

  let i = 0;
  while (i < lines.length) {
    const raw = lines[i];
    const line = raw.trimEnd();
    const trimmed = line.trim();

    // 1. Fenced code block (``` or ~~~)
    const fenceMatch = trimmed.match(/^(`{3,}|~{3,})\s*([a-zA-Z0-9_+-]*)\s*$/);
    if (fenceMatch) {
      closeList();
      const fenceChar = fenceMatch[1][0];
      const fenceLen = fenceMatch[1].length;
      const lang = fenceMatch[2];
      const codeLines: string[] = [];
      i++;
      while (i < lines.length) {
        const curTrim = lines[i].trim();
        if (
          curTrim.startsWith(fenceChar.repeat(fenceLen)) &&
          curTrim.replace(new RegExp(`^${fenceChar}+`), '').trim() === ''
        ) {
          i++;
          break;
        }
        codeLines.push(lines[i]);
        i++;
      }
      const langClass = lang ? ` class="language-${escapeHtml(lang)}"` : '';
      out.push(
        `<pre class="md-code-block"><code${langClass}>${escapeHtml(codeLines.join('\n'))}</code></pre>`,
      );
      continue;
    }

    // 2. Empty line
    if (trimmed === '') {
      closeList();
      i++;
      continue;
    }

    // 3. Headings
    if (line.startsWith('#### ')) {
      closeList();
      out.push(`<h5>${renderInline(line.slice(5))}</h5>`);
      i++;
      continue;
    }
    if (line.startsWith('### ')) {
      closeList();
      out.push(`<h4>${renderInline(line.slice(4))}</h4>`);
      i++;
      continue;
    }
    if (line.startsWith('## ')) {
      closeList();
      out.push(`<h3>${renderInline(line.slice(3))}</h3>`);
      i++;
      continue;
    }
    if (line.startsWith('# ')) {
      closeList();
      out.push(`<h2>${renderInline(line.slice(2))}</h2>`);
      i++;
      continue;
    }

    // 4. Horizontal rule
    if (/^(\*{3,}|-{3,}|_{3,})$/.test(trimmed)) {
      closeList();
      out.push('<hr />');
      i++;
      continue;
    }

    // 5. Blockquote (> ...)
    if (trimmed.startsWith('>')) {
      closeList();
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith('>')) {
        quoteLines.push(lines[i].replace(/^\s*>\s?/, ''));
        i++;
      }
      out.push(`<blockquote>${renderBlock(quoteLines.join('\n'))}</blockquote>`);
      continue;
    }

    // 6. GFM Pipe Table
    if (trimmed.includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      closeList();
      const headers = splitTableRow(lines[i]);
      const aligns = parseTableAlignments(lines[i + 1]);
      i += 2;
      const bodyRows: string[][] = [];
      while (i < lines.length) {
        const rowTrim = lines[i].trim();
        if (!rowTrim || !rowTrim.includes('|')) break;
        bodyRows.push(splitTableRow(lines[i]));
        i++;
      }
      const thHtml = headers
        .map((h, idx) => {
          const align = aligns[idx] ? ` style="text-align:${aligns[idx]}"` : '';
          return `<th${align}>${renderInline(h)}</th>`;
        })
        .join('');
      const bodyHtml = bodyRows
        .map((cells) => {
          const tds = headers
            .map((_h, idx) => {
              const align = aligns[idx] ? ` style="text-align:${aligns[idx]}"` : '';
              return `<td${align}>${renderInline(cells[idx] ?? '')}</td>`;
            })
            .join('');
          return `<tr>${tds}</tr>`;
        })
        .join('');
      out.push(
        `<div class="md-table-wrap"><table><thead><tr>${thHtml}</tr></thead><tbody>${bodyHtml}</tbody></table></div>`,
      );
      continue;
    }

    // 7. Unordered list (- or *)
    const ulMatch = line.match(/^\s*[-*]\s+(.*)$/);
    if (ulMatch) {
      if (listType !== 'ul') {
        closeList();
        out.push('<ul>');
        listType = 'ul';
      }
      out.push(`<li>${renderInline(ulMatch[1])}</li>`);
      i++;
      continue;
    }

    // 8. Ordered list (1. ...)
    const olMatch = line.match(/^\s*\d+\.\s+(.*)$/);
    if (olMatch) {
      if (listType !== 'ol') {
        closeList();
        out.push('<ol>');
        listType = 'ol';
      }
      out.push(`<li>${renderInline(olMatch[1])}</li>`);
      i++;
      continue;
    }

    // 9. Plain paragraph
    closeList();
    out.push(`<p>${renderInline(line)}</p>`);
    i++;
  }

  closeList();
  return out.join('\n');
}

export function renderMarkdown(md: string): string {
  if (!md || !md.trim()) return '<p class="muted">(本文なし)</p>';
  return renderBlock(md);
}
