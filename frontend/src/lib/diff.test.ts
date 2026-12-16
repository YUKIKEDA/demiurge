import { describe, expect, it } from 'vitest';
import { computeLineDiff, summarizeDiff } from './diff';

describe('computeLineDiff', () => {
  it('returns only context lines for identical text', () => {
    const lines = computeLineDiff('line 1\nline 2', 'line 1\nline 2');
    expect(lines).toEqual([
      { kind: 'context', text: 'line 1', oldLine: 1, newLine: 1 },
      { kind: 'context', text: 'line 2', oldLine: 2, newLine: 2 },
    ]);
    expect(summarizeDiff(lines)).toEqual({
      added: 0,
      removed: 0,
      unchanged: 2,
      hasChanges: false,
    });
  });

  it('detects added, removed, and replaced lines with accurate line numbers', () => {
    const lines = computeLineDiff('a\nb\nc', 'a\nb2\nc\nd');
    expect(lines).toEqual([
      { kind: 'context', text: 'a', oldLine: 1, newLine: 1 },
      { kind: 'removed', text: 'b', oldLine: 2 },
      { kind: 'added', text: 'b2', newLine: 2 },
      { kind: 'context', text: 'c', oldLine: 3, newLine: 3 },
      { kind: 'added', text: 'd', newLine: 4 },
    ]);
    expect(summarizeDiff(lines)).toEqual({
      added: 2,
      removed: 1,
      unchanged: 2,
      hasChanges: true,
    });
  });

  it('normalizes CRLF line endings and handles empty strings', () => {
    const crlf = computeLineDiff('foo\r\nbar', 'foo\nbar');
    expect(summarizeDiff(crlf).hasChanges).toBe(false);

    const fromEmpty = computeLineDiff('', 'first\nsecond');
    expect(summarizeDiff(fromEmpty)).toEqual({
      added: 2,
      removed: 0,
      unchanged: 0,
      hasChanges: true,
    });

    const toEmpty = computeLineDiff('only', '');
    expect(summarizeDiff(toEmpty)).toEqual({
      added: 0,
      removed: 1,
      unchanged: 0,
      hasChanges: true,
    });
  });
});
