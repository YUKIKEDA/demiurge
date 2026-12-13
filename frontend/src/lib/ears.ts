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

export function patternBadgeClass(p: EARSPattern): string {
  switch (p) {
    case 'event_driven':
      return 'pat-event';
    case 'state_driven':
      return 'pat-state';
    case 'unwanted_behavior':
      return 'pat-unwanted';
    case 'optional_feature':
      return 'pat-optional';
    case 'ubiquitous':
      return 'pat-ubiq';
    default:
      return 'ng';
  }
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
      return 'info';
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
  if (ms < 1) return `${ms.toFixed(1)}ms`;
  if (ms < 1000) return `${ms.toFixed(1)}ms`;
  return `${(ms / 1000).toFixed(2)}s`;
}
