// @relation(SPEC-013)
/** Screen-space integer pixel rectangle for native-DPR HTML node placement. */
export interface ScreenRect {
  left: number;
  top: number;
  width: number;
  height: number;
}

/** Scaled typography and spacing metrics for native-DPR node rendering without CSS scale(). */
export interface NodeTypographyMetrics {
  keyFontPx: number;
  titleFontPx: number;
  subFontPx: number;
  iconPx: number;
  padY: number;
  padLeft: number;
  padRight: number;
  gapPx: number;
  radiusPx: number;
  borderLeftPx: number;
  showSubtitle: boolean;
  showTitle: boolean;
  compactFeatureDot: boolean;
  shortColumnHeader: boolean;
  showColumnSublabel: boolean;
  headerTitlePx: number;
  headerSubPx: number;
  headerIconPx: number;
  headerPadY: number;
  headerPadX: number;
  headerRadiusPx: number;
}

/** Minimum and maximum widths for the collapsible/resizable left sidebar (CSS px). */
export const SIDEBAR_MIN_WIDTH = 180;
export const SIDEBAR_MAX_WIDTH = 400;
export const SIDEBAR_DEFAULT_WIDTH = 236;
export const SIDEBAR_COLLAPSED_WIDTH = 56;

/** Minimum and maximum widths for the collapsible/resizable right graph inspector (CSS px). */
export const INSPECTOR_MIN_WIDTH = 260;
export const INSPECTOR_MAX_WIDTH = 720;
export const INSPECTOR_DEFAULT_WIDTH = 400;
export const INSPECTOR_COLLAPSED_WIDTH = 36;

/**
 * Projects a world-space rectangle onto integer CSS pixels in viewport coordinates.
 * Rounding both edges (`left`/`right` and `top`/`bottom`) prevents subpixel blur
 * and cumulative drift without applying CSS `transform: scale()` to HTML nodes.
 */
export function projectRectToScreen(
  x: number,
  y: number,
  w: number,
  h: number,
  panX: number,
  panY: number,
  zoom: number,
): ScreenRect {
  const left = Math.round(panX + x * zoom);
  const top = Math.round(panY + y * zoom);
  const right = Math.round(panX + (x + w) * zoom);
  const bottom = Math.round(panY + (y + h) * zoom);
  return {
    left,
    top,
    width: Math.max(1, right - left),
    height: Math.max(1, bottom - top),
  };
}

/**
 * Builds a cubic Bezier SVG path directly in screen pixels connecting the right
 * midpoint of `from` to the left midpoint of `to`.
 */
export function projectBezierPath(from: ScreenRect, to: ScreenRect): string {
  const x1 = from.left + from.width;
  const y1 = Math.round((from.top + from.height / 2) * 2) / 2;
  const x2 = to.left;
  const y2 = Math.round((to.top + to.height / 2) * 2) / 2;
  const dx = Math.max(12, Math.round(Math.abs(x2 - x1) * 0.5));
  return `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`;
}

function snapHalfPx(value: number, min: number): number {
  return Math.max(min, Math.round(value * 2) / 2);
}

/**
 * Computes crisp native-DPR typography and layout metrics for HTML graph nodes
 * and column headers at the given zoom level.
 */
export function computeNodeTypography(zoom: number): NodeTypographyMetrics {
  const z = Math.max(0.25, zoom);
  return {
    keyFontPx: snapHalfPx(11.5 * z, 8.5),
    titleFontPx: snapHalfPx(11.5 * z, 8.5),
    subFontPx: snapHalfPx(10.5 * z, 8),
    iconPx: Math.max(10, Math.round(13 * z)),
    padY: Math.max(2, Math.round(5 * z)),
    padLeft: Math.max(5, Math.round(11 * z)),
    padRight: Math.max(4, Math.round(9 * z)),
    gapPx: Math.max(1, Math.round(2 * z)),
    radiusPx: Math.max(3, Math.round(7 * z)),
    borderLeftPx: Math.max(2, Math.round(3 * z)),
    showSubtitle: z >= 0.78,
    showTitle: z >= 0.52,
    compactFeatureDot: z < 0.62,
    shortColumnHeader: z < 0.65,
    showColumnSublabel: z >= 0.88,
    headerTitlePx: snapHalfPx(11.5 * z, 8),
    headerSubPx: snapHalfPx(10.5 * z, 8.5),
    headerIconPx: Math.max(10, Math.round(13 * z)),
    headerPadY: Math.max(2, Math.round(5 * z)),
    headerPadX: Math.max(5, Math.round(10 * z)),
    headerRadiusPx: Math.max(3, Math.round(6 * z)),
  };
}

/**
 * Determines whether a wheel event over the graph viewport should zoom the graph.
 *
 * Since the app shell uses a fixed 100dvh viewport with no outer page scroll,
 * any vertical wheel event (with or without Ctrl/Cmd/pinch) zooms the graph directly
 * in both normal and maximized modes.
 */
export function shouldWheelZoom(
  event: { ctrlKey: boolean; metaKey: boolean; deltaY?: number },
  _isMaximized = false,
): boolean {
  if (event.deltaY === 0) return false;
  return true;
}

/** Clamps the left sidebar width to valid integer pixel bounds. */
export function clampSidebarWidth(width: number): number {
  if (!Number.isFinite(width)) return SIDEBAR_DEFAULT_WIDTH;
  return Math.min(SIDEBAR_MAX_WIDTH, Math.max(SIDEBAR_MIN_WIDTH, Math.round(width)));
}

/**
 * Clamps the right graph inspector width to valid integer pixel bounds,
 * optionally constrained by the current graph container width so the canvas
 * retains usable space.
 */
export function clampInspectorWidth(width: number, containerWidth?: number): number {
  if (!Number.isFinite(width)) return INSPECTOR_DEFAULT_WIDTH;
  const maxByContainer =
    containerWidth && Number.isFinite(containerWidth) && containerWidth > 0
      ? Math.max(INSPECTOR_MIN_WIDTH, Math.floor(containerWidth * 0.65))
      : INSPECTOR_MAX_WIDTH;
  const maxWidth = Math.min(INSPECTOR_MAX_WIDTH, maxByContainer);
  return Math.min(maxWidth, Math.max(INSPECTOR_MIN_WIDTH, Math.round(width)));
}
