// @relation(SPEC-015)
import type { TraceMatrixRow, VerificationDetails } from './api';
import { canonicalFeatureId, featureLabel } from './features';

export type MatrixVerdictFilter = '' | 'consistent' | 'warning' | 'inconsistent' | 'unverified';
export type MatrixCIFilter = '' | 'success' | 'failure' | 'pending' | 'unknown';
export type MatrixPRFilter = '' | 'has_pr' | 'local_only';
export type MatrixDriftFilter = '' | 'warning' | 'ok';

export interface MatrixFilterState {
  keyword: string;
  reqKey: string;
  component?: string;
  verdict: MatrixVerdictFilter;
  ciStatus: MatrixCIFilter;
  prFilter: MatrixPRFilter;
  driftFilter?: MatrixDriftFilter;
}

export const INITIAL_MATRIX_FILTER: MatrixFilterState = {
  keyword: '',
  reqKey: '',
  component: '',
  verdict: '',
  ciStatus: '',
  prFilter: '',
  driftFilter: '',
};

export interface ReqFilterOption {
  key: string;
  title: string;
}

/**
 * Parses VerificationDetails JSON safely from a TraceMatrixRow.
 */
export function parseMatrixDetails(row: TraceMatrixRow): VerificationDetails {
  if (!row.latest_check?.details_json) return {};
  try {
    return JSON.parse(row.latest_check.details_json) as VerificationDetails;
  } catch {
    return {};
  }
}

/**
 * Resolves the effective CI/test status for a matrix row.
 */
export function resolveRowCIStatus(
  row: TraceMatrixRow,
): 'success' | 'failure' | 'pending' | 'unknown' {
  const det = parseMatrixDetails(row);
  const raw = (row.ci_status || det.behavioral?.status || 'unknown').toLowerCase();
  if (raw === 'success' || raw === 'failure' || raw === 'pending') {
    return raw;
  }
  return 'unknown';
}

/**
 * Resolves the effective verdict for a matrix row.
 */
export function resolveRowVerdict(
  row: TraceMatrixRow,
): 'consistent' | 'warning' | 'inconsistent' | 'unverified' {
  const v = row.latest_check?.verdict;
  if (v === 'consistent' || v === 'warning' || v === 'inconsistent') {
    return v;
  }
  return 'unverified';
}

/**
 * Extracts sorted unique REQ options from trace matrix rows.
 */
export function extractReqOptions(rows: TraceMatrixRow[]): ReqFilterOption[] {
  const map = new Map<string, string>();
  for (const r of rows) {
    if (r.req_key && !map.has(r.req_key)) {
      map.set(r.req_key, r.req_title || '');
    }
  }
  const entries = Array.from(map.entries());
  entries.sort((a, b) => a[0].localeCompare(b[0]));
  return entries.map(([key, title]) => ({ key, title }));
}

/**
 * Returns true if any filter criterion is active.
 */
export function extractFeatureOptions(rows: TraceMatrixRow[]): { id: string; label: string }[] {
  const map = new Map<string, string>();
  for (const r of rows) {
    const id = canonicalFeatureId(r.component);
    if (id && !map.has(id)) map.set(id, featureLabel(id));
  }
  const opts = Array.from(map.entries(), ([id, label]) => ({ id, label }));
  // oxlint-disable-next-line unicorn/no-array-sort
  opts.sort((a, b) => a.label.localeCompare(b.label, 'ja'));
  return opts;
}

export function hasActiveMatrixFilter(filter: MatrixFilterState): boolean {
  return (
    filter.keyword.trim() !== '' ||
    filter.reqKey !== '' ||
    (filter.component ?? '') !== '' ||
    filter.verdict !== '' ||
    filter.ciStatus !== '' ||
    filter.prFilter !== '' ||
    (filter.driftFilter ?? '') !== ''
  );
}

/**
 * Filters trace matrix rows using AND semantics across keyword, REQ, verdict, CI status, and PR presence.
 */
export function filterMatrixRows(
  rows: TraceMatrixRow[],
  filter: MatrixFilterState,
): TraceMatrixRow[] {
  const q = filter.keyword.trim().toLowerCase();
  return rows.filter((row) => {
    if (filter.reqKey === '__unlinked__') {
      if (row.req_key) return false;
    } else if (filter.reqKey && row.req_key !== filter.reqKey) {
      return false;
    }

    if (filter.component) {
      if (canonicalFeatureId(row.component) !== canonicalFeatureId(filter.component)) return false;
    }

    if (filter.verdict) {
      if (resolveRowVerdict(row) !== filter.verdict) return false;
    }

    if (filter.ciStatus) {
      if (resolveRowCIStatus(row) !== filter.ciStatus) return false;
    }

    if (filter.prFilter === 'has_pr' && !row.pr_number) {
      return false;
    }
    if (filter.prFilter === 'local_only' && !!row.pr_number) {
      return false;
    }

    if (filter.driftFilter === 'warning' && row.drift?.status !== 'warning') {
      return false;
    }
    if (filter.driftFilter === 'ok' && row.drift?.status === 'warning') {
      return false;
    }

    if (q) {
      const prText = row.pr_number ? `#${row.pr_number}` : 'local';
      const hay = [
        row.req_key,
        row.req_title,
        row.spec_key,
        row.spec_title,
        row.component,
        row.status,
        prText,
        row.latest_check?.summary ?? '',
      ]
        .join(' ')
        .toLowerCase();
      if (!hay.includes(q)) return false;
    }

    return true;
  });
}
