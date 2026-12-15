// @relation(SPEC-017)
// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';
import { computeNextTrapTarget, isTopmostTrap } from './focusTrap';

const mkEl = (id: string) => ({ id }) as unknown as HTMLElement;

describe('focusTrap computeNextTrapTarget', () => {
  it('wraps Tab from last element back to first element', () => {
    const a = mkEl('a');
    const b = mkEl('b');
    const c = mkEl('c');
    expect(computeNextTrapTarget([a, b, c], c, false)).toBe(a);
    expect(computeNextTrapTarget([a, b, c], a, false)).toBeNull();
    expect(computeNextTrapTarget([a, b, c], b, false)).toBeNull();
  });

  it('wraps Shift+Tab from first element back to last element', () => {
    const a = mkEl('a');
    const b = mkEl('b');
    const c = mkEl('c');
    expect(computeNextTrapTarget([a, b, c], a, true)).toBe(c);
    expect(computeNextTrapTarget([a, b, c], c, true)).toBeNull();
  });

  it('brings focus back inside when activeElement is outside the container', () => {
    const a = mkEl('a');
    const b = mkEl('b');
    const outside = mkEl('outside');
    expect(computeNextTrapTarget([a, b], outside, false)).toBe(a);
    expect(computeNextTrapTarget([a, b], outside, true)).toBe(b);
    expect(computeNextTrapTarget([], outside, false)).toBeNull();
  });

  it('activates only the topmost trap when multiple overlays are stacked', () => {
    const aiDock = mkEl('ai-dock');
    const modal = mkEl('modal');
    expect(isTopmostTrap([], aiDock)).toBe(false);
    expect(isTopmostTrap([aiDock], aiDock)).toBe(true);
    expect(isTopmostTrap([aiDock, modal], aiDock)).toBe(false);
    expect(isTopmostTrap([aiDock, modal], modal)).toBe(true);
  });
});
