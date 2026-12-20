import type { EARSPattern } from './api';

export function patternLabel(p: EARSPattern): string {
  switch (p) {
    case 'ubiquitous':
      return 'Ubiquitous';
    case 'event_driven':
      return 'Event-driven';
    case 'state_driven':
      return 'State-driven';
    case 'unwanted_behavior':
      return 'Unwanted behavior';
    case 'optional_feature':
      return 'Optional feature';
    default:
      return 'Invalid EARS';
  }
}

/** Returns canonical Japanese label for structured acceptance criteria patterns. */
export function patternLabelJa(p: EARSPattern): string {
  switch (p) {
    case 'ubiquitous':
      return '常時成立';
    case 'event_driven':
      return 'イベント駆動';
    case 'state_driven':
      return '状態駆動';
    case 'unwanted_behavior':
      return '異常・境界条件';
    case 'optional_feature':
      return 'オプション機能';
    default:
      return '形式エラー';
  }
}

export function patternBadgeClass(p: EARSPattern): string {
  if (p === 'invalid') return 'ng';
  return 'neutral';
}

export function assuranceStatusLabel(status: string): string {
  switch (status) {
    case 'verified':
      return 'VERIFIED';
    case 'static_ok':
      return 'STATIC OK';
    case 'warning':
      return 'WARNING';
    case 'failed':
      return 'FAILED';
    default:
      return status.toUpperCase();
  }
}

export function assuranceBadgeClass(status: string): string {
  switch (status) {
    case 'verified':
      return 'ok';
    case 'static_ok':
      return 'neutral';
    case 'warning':
      return 'warn';
    case 'failed':
      return 'ng';
    default:
      return 'neutral';
  }
}

export function formatDurationMS(ms?: number): string {
  if (ms === undefined || ms === null || Number.isNaN(ms)) return '-';
  if (ms < 1000) return `${ms.toFixed(1)}ms`;
  return `${(ms / 1000).toFixed(2)}s`;
}
