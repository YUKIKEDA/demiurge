import { describe, expect, it } from 'vitest';
import { computeLineDiff, summarizeDiff } from './diff';

describe('computeLineDiff', () => {
  it('returns only context lines when inputs are identical', () => {
    const lines = computeLineDiff('a\nb', 'a\nb');
    expect(lines).toEqual([
      { kind: 'context', text: 'a', oldLine: 1, newLine: 1 },
      { kind: 'context', text: 'b', oldLine: 2, newLine: 2 },
    ]);
    expect(summarizeDiff(lines)).toEqual({ added: 0, removed: 0, unchanged: 2, hasChanges: false });
  });

  it('tracks added and removed lines accurately', () => {
    const lines = computeLineDiff(
      'title: old\nstatus: draft',
      'title: new\nstatus: draft\npriority: 1',
    );
    expect(summarizeDiff(lines)).toEqual({ added: 2, removed: 1, unchanged: 1, hasChanges: true });
    expect(lines.map((l) => l.kind)).toEqual(['removed', 'added', 'context', 'added']);
  });

  it('normalizes CRLF endings and handles empty files', () => {
    expect(summarizeDiff(computeLineDiff('x\r\ny', 'x\ny')).hasChanges).toBe(false);
    expect(summarizeDiff(computeLineDiff('', 'new line'))).toEqual({
      added: 1,
      removed: 0,
      unchanged: 0,
      hasChanges: true,
    });
  });
});
