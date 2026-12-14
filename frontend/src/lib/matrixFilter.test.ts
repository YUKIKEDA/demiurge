// Unit tests for SPEC-015 (trace matrix multi-condition filtering)
import { describe, expect, it } from 'vitest';
import type { TraceMatrixRow } from './api';
import {
  INITIAL_MATRIX_FILTER,
  extractReqOptions,
  filterMatrixRows,
  hasActiveMatrixFilter,
} from './matrixFilter';

const sampleRows: TraceMatrixRow[] = [
  {
    req_key: 'REQ-001',
    req_title: '全文検索',
    spec_id: '1',
    spec_key: 'SPEC-001',
    spec_title: 'FTS5検索',
    component: 'db',
    status: 'approved',
    ci_status: 'success',
    latest_check: {
      id: 1,
      item_id: '1',
      pr_id: 0,
      checked_sha: 'local',
      verdict: 'consistent',
      summary: 'ローカル検証 OK',
      details_json: '{}',
      checked_at: '',
    },
  },
  {
    req_key: 'REQ-003',
    req_title: 'GitHub同期',
    spec_id: '2',
    spec_key: 'SPEC-005',
    spec_title: 'ETag Polling',
    component: 'github',
    status: 'approved',
    pr_id: 10,
    pr_number: 42,
    pr_url: 'https://github.com/YUKIKEDA/demiurge/pull/42',
    ci_status: 'failure',
    latest_check: {
      id: 2,
      item_id: '2',
      pr_id: 10,
      checked_sha: 'abc123',
      verdict: 'inconsistent',
      summary: 'CI 失敗検知',
      details_json: '{}',
      checked_at: '',
    },
  },
  {
    req_key: '',
    req_title: '',
    spec_id: '3',
    spec_key: 'SPEC-999',
    spec_title: '未検証のドラフト仕様',
    component: 'ui',
    status: 'draft',
  },
];

describe('matrixFilter (SPEC-015)', () => {
  it('filters by keyword, REQ, verdict, CI status, and PR presence with AND semantics', () => {
    expect(filterMatrixRows(sampleRows, INITIAL_MATRIX_FILTER)).toHaveLength(3);
    expect(hasActiveMatrixFilter(INITIAL_MATRIX_FILTER)).toBe(false);

    const byKeyword = filterMatrixRows(sampleRows, {
      ...INITIAL_MATRIX_FILTER,
      keyword: 'Polling',
    });
    expect(byKeyword.map((r) => r.spec_key)).toEqual(['SPEC-005']);

    const byReq = filterMatrixRows(sampleRows, { ...INITIAL_MATRIX_FILTER, reqKey: 'REQ-001' });
    expect(byReq.map((r) => r.spec_key)).toEqual(['SPEC-001']);

    const unlinked = filterMatrixRows(sampleRows, {
      ...INITIAL_MATRIX_FILTER,
      reqKey: '__unlinked__',
    });
    expect(unlinked.map((r) => r.spec_key)).toEqual(['SPEC-999']);

    const byVerdict = filterMatrixRows(sampleRows, {
      ...INITIAL_MATRIX_FILTER,
      verdict: 'unverified',
    });
    expect(byVerdict.map((r) => r.spec_key)).toEqual(['SPEC-999']);

    const byCI = filterMatrixRows(sampleRows, { ...INITIAL_MATRIX_FILTER, ciStatus: 'failure' });
    expect(byCI.map((r) => r.spec_key)).toEqual(['SPEC-005']);

    const byPR = filterMatrixRows(sampleRows, { ...INITIAL_MATRIX_FILTER, prFilter: 'has_pr' });
    expect(byPR.map((r) => r.spec_key)).toEqual(['SPEC-005']);

    const byLocal = filterMatrixRows(sampleRows, {
      ...INITIAL_MATRIX_FILTER,
      prFilter: 'local_only',
    });
    expect(byLocal.map((r) => r.spec_key)).toEqual(['SPEC-001', 'SPEC-999']);

    const combined = filterMatrixRows(sampleRows, {
      keyword: 'github',
      reqKey: 'REQ-003',
      verdict: 'inconsistent',
      ciStatus: 'failure',
      prFilter: 'has_pr',
    });
    expect(combined.map((r) => r.spec_key)).toEqual(['SPEC-005']);
    expect(hasActiveMatrixFilter({ ...INITIAL_MATRIX_FILTER, prFilter: 'has_pr' })).toBe(true);
  });

  it('filters by spec drift warning status', () => {
    const withDrift: TraceMatrixRow[] = sampleRows.map((r, idx) =>
      idx === 1
        ? {
            ...r,
            drift: {
              status: 'warning',
              impl_commits_since_spec: 3,
              git_available: true,
              reasons: ['3 commits since spec update'],
            },
          }
        : {
            ...r,
            drift: {
              status: 'ok',
              impl_commits_since_spec: 0,
              git_available: true,
            },
          },
    );
    const warnings = filterMatrixRows(withDrift, {
      ...INITIAL_MATRIX_FILTER,
      driftFilter: 'warning',
    });
    expect(warnings.map((r) => r.spec_key)).toEqual(['SPEC-005']);

    const nonWarnings = filterMatrixRows(withDrift, {
      ...INITIAL_MATRIX_FILTER,
      driftFilter: 'ok',
    });
    expect(nonWarnings.map((r) => r.spec_key)).toEqual(['SPEC-001', 'SPEC-999']);
    expect(hasActiveMatrixFilter({ ...INITIAL_MATRIX_FILTER, driftFilter: 'warning' })).toBe(true);
  });

  it('extracts sorted unique REQ options', () => {
    const opts = extractReqOptions(sampleRows);
    expect(opts).toEqual([
      { key: 'REQ-001', title: '全文検索' },
      { key: 'REQ-003', title: 'GitHub同期' },
    ]);
  });
});
