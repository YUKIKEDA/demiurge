import { describe, expect, it } from 'vitest';
import { assuranceBadgeClass, formatDurationMS, patternBadgeClass, patternLabel } from './ears';

describe('ears display helpers', () => {
  it('maps official EARS patterns to readable labels and badge classes', () => {
    expect(patternLabel('event_driven')).toBe('Event-driven');
    expect(patternLabel('unwanted_behavior')).toBe('Unwanted behavior');
    expect(patternLabel('invalid')).toBe('Invalid EARS');
    expect(patternBadgeClass('state_driven')).toBe('pat-state');
    expect(patternBadgeClass('invalid')).toBe('ng');
  });

  it('formats assurance statuses and test durations cleanly', () => {
    expect(assuranceBadgeClass('verified')).toBe('ok');
    expect(assuranceBadgeClass('failed')).toBe('ng');
    expect(formatDurationMS(12.4)).toBe('12.4ms');
    expect(formatDurationMS(1450)).toBe('1.45s');
    expect(formatDurationMS(undefined)).toBe('-');
  });
});
