export type DiffKind = 'context' | 'added' | 'removed';

export interface DiffLine {
  kind: DiffKind;
  text: string;
  oldLine?: number;
  newLine?: number;
}

export interface DiffSummary {
  added: number;
  removed: number;
  unchanged: number;
  hasChanges: boolean;
}

function splitLines(input: string): string[] {
  if (input === '') return [];
  return input.replace(/\r\n/g, '\n').split('\n');
}

/**
 * Computes a line-by-line diff between oldText and newText using LCS dynamic programming.
 */
export function computeLineDiff(oldText: string, newText: string): DiffLine[] {
  const a = splitLines(oldText);
  const b = splitLines(newText);
  const m = a.length;
  const n = b.length;

  // Build LCS table (suffix DP so forward reconstruction prefers stable ordering).
  const dp: number[][] = Array.from({ length: m + 1 }, () =>
    Array.from<number>({ length: n + 1 }).fill(0),
  );
  for (let i = m - 1; i >= 0; i--) {
    for (let j = n - 1; j >= 0; j--) {
      if (a[i] === b[j]) {
        dp[i][j] = dp[i + 1][j + 1] + 1;
      } else {
        dp[i][j] = dp[i + 1][j] >= dp[i][j + 1] ? dp[i + 1][j] : dp[i][j + 1];
      }
    }
  }

  const lines: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < m && j < n) {
    if (a[i] === b[j]) {
      lines.push({ kind: 'context', text: a[i], oldLine: i + 1, newLine: j + 1 });
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      lines.push({ kind: 'removed', text: a[i], oldLine: i + 1 });
      i++;
    } else {
      lines.push({ kind: 'added', text: b[j], newLine: j + 1 });
      j++;
    }
  }
  while (i < m) {
    lines.push({ kind: 'removed', text: a[i], oldLine: i + 1 });
    i++;
  }
  while (j < n) {
    lines.push({ kind: 'added', text: b[j], newLine: j + 1 });
    j++;
  }
  return lines;
}

export function summarizeDiff(lines: DiffLine[]): DiffSummary {
  let added = 0;
  let removed = 0;
  let unchanged = 0;
  for (const line of lines) {
    if (line.kind === 'added') added++;
    else if (line.kind === 'removed') removed++;
    else unchanged++;
  }
  return {
    added,
    removed,
    unchanged,
    hasChanges: added > 0 || removed > 0,
  };
}
