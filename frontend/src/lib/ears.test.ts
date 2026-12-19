import { describe, expect, it } from 'vitest';
import {
  assuranceBadgeClass,
  formatDurationMS,
  patternBadgeClass,
  patternLabel,
  patternLabelJa,
} from './ears';

describe('EARS display helpers', () => {
  it('maps all five official EARS patterns to labels and neutral badges', () => {
    expect(patternLabel('ubiquitous')).toBe('Ubiquitous');
    expect(patternLabel('event_driven')).toBe('Event-driven');
    expect(patternLabel('state_driven')).toBe('State-driven');
    expect(patternLabel('unwanted_behavior')).toBe('Unwanted behavior');
    expect(patternLabel('optional_feature')).toBe('Optional feature');
    expect(patternBadgeClass('event_driven')).toBe('neutral');
    expect(patternBadgeClass('invalid')).toBe('ng');
    expect(patternLabelJa('ubiquitous')).toBe('常時成立');
    expect(patternLabelJa('event_driven')).toBe('イベント駆動');
    expect(patternLabelJa('state_driven')).toBe('状態駆動');
    expect(patternLabelJa('unwanted_behavior')).toBe('異常・境界条件');
    expect(patternLabelJa('optional_feature')).toBe('オプション機能');
    expect(patternLabelJa('invalid')).toBe('形式エラー');
  });

  it('formats durations and maps assurance badges cleanly', () => {
    expect(formatDurationMS(0.4)).toBe('0.4ms');
    expect(formatDurationMS(42.5)).toBe('42.5ms');
    expect(formatDurationMS(1520)).toBe('1.52s');
    expect(formatDurationMS(undefined)).toBe('-');
    expect(assuranceBadgeClass('verified')).toBe('ok');
    expect(assuranceBadgeClass('failed')).toBe('ng');
    expect(assuranceBadgeClass('warning')).toBe('warn');
  });
});
