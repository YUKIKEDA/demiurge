import { describe, expect, it } from 'vitest';
import {
  INSPECTOR_DEFAULT_WIDTH,
  INSPECTOR_MAX_WIDTH,
  INSPECTOR_MIN_WIDTH,
  SIDEBAR_DEFAULT_WIDTH,
  SIDEBAR_MAX_WIDTH,
  SIDEBAR_MIN_WIDTH,
  clampInspectorWidth,
  clampSidebarWidth,
  computeNodeTypography,
  projectBezierPath,
  projectRectToScreen,
  shouldWheelZoom,
} from './graphViewport';

describe('graphViewport screen-space projection and interaction rules', () => {
  it('projects world rectangles to exact integer CSS pixels without subpixel drift', () => {
    const rect = projectRectToScreen(24.3, 54.7, 244, 58, 13.4, 17.6, 0.73);
    expect(Number.isInteger(rect.left)).toBe(true);
    expect(Number.isInteger(rect.top)).toBe(true);
    expect(Number.isInteger(rect.width)).toBe(true);
    expect(Number.isInteger(rect.height)).toBe(true);
    expect(rect.width).toBeGreaterThanOrEqual(1);
    expect(rect.height).toBeGreaterThanOrEqual(1);
  });

  it('builds a screen-space bezier path anchored to integer node boundaries', () => {
    const from = projectRectToScreen(24, 60, 224, 92, 10, 20, 0.8);
    const to = projectRectToScreen(312, 60, 226, 62, 10, 20, 0.8);
    const path = projectBezierPath(from, to);
    expect(path).toMatch(/^M \d+ [\d.]+ C \d+ [\d.]+, \d+ [\d.]+, \d+ [\d.]+$/);
    expect(path.startsWith(`M ${from.left + from.width} `)).toBe(true);
    expect(path.endsWith(`, ${to.left} ${Math.round((to.top + to.height / 2) * 2) / 2}`)).toBe(
      true,
    );
  });

  it('scales typography crisply and hides subtitles below very low zoom', () => {
    const normal = computeNodeTypography(1.0);
    expect(normal.keyFontPx).toBe(11.5);
    expect(normal.showSubtitle).toBe(true);
    expect(normal.showTitle).toBe(true);
    expect(normal.compactFeatureDot).toBe(false);
    expect(normal.shortColumnHeader).toBe(false);

    const medium = computeNodeTypography(0.58);
    expect(medium.showTitle).toBe(true);
    expect(medium.showSubtitle).toBe(false);
    expect(medium.compactFeatureDot).toBe(true);
    expect(medium.shortColumnHeader).toBe(true);

    const tiny = computeNodeTypography(0.35);
    expect(tiny.keyFontPx).toBeGreaterThanOrEqual(8);
    expect(tiny.showTitle).toBe(false);
    expect(tiny.showSubtitle).toBe(false);
    expect(tiny.compactFeatureDot).toBe(true);
    expect(tiny.shortColumnHeader).toBe(true);

    const zoomed = computeNodeTypography(1.6);
    expect(zoomed.keyFontPx).toBeGreaterThan(normal.keyFontPx);
    expect(zoomed.iconPx).toBeGreaterThan(normal.iconPx);
  });

  it('allows direct wheel zoom in both normal and maximized modes and ignores zero deltaY', () => {
    expect(shouldWheelZoom({ ctrlKey: false, metaKey: false }, false)).toBe(true);
    expect(shouldWheelZoom({ ctrlKey: false, metaKey: false, deltaY: -120 }, false)).toBe(true);
    expect(shouldWheelZoom({ ctrlKey: true, metaKey: false, deltaY: -120 }, false)).toBe(true);
    expect(shouldWheelZoom({ ctrlKey: false, metaKey: true, deltaY: 120 }, false)).toBe(true);
    expect(shouldWheelZoom({ ctrlKey: false, metaKey: false, deltaY: -120 }, true)).toBe(true);
    expect(shouldWheelZoom({ ctrlKey: false, metaKey: false, deltaY: 0 }, false)).toBe(false);
  });

  it('clamps sidebar and inspector widths safely', () => {
    expect(clampSidebarWidth(100)).toBe(SIDEBAR_MIN_WIDTH);
    expect(clampSidebarWidth(999)).toBe(SIDEBAR_MAX_WIDTH);
    expect(clampSidebarWidth(265.6)).toBe(266);
    expect(clampSidebarWidth(Number.NaN)).toBe(SIDEBAR_DEFAULT_WIDTH);

    expect(clampInspectorWidth(120)).toBe(INSPECTOR_MIN_WIDTH);
    expect(clampInspectorWidth(1200)).toBe(INSPECTOR_MAX_WIDTH);
    expect(clampInspectorWidth(600, 800)).toBe(520);
    expect(clampInspectorWidth(Number.NaN)).toBe(INSPECTOR_DEFAULT_WIDTH);
  });
});
