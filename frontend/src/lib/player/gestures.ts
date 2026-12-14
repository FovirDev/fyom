// Pure helpers for canvas touch gestures (brightness/volume swipe and
// long-press speed). The view owns timers and pointer capture; these
// functions only classify geometry and map drags to values.

export type GestureSide = 'left' | 'right';

export const TAP_THRESHOLD_PX = 12;
export const LONG_PRESS_MS = 450;
export const DRAG_RANGE_PX = 160;
export const MIN_BRIGHTNESS = 0.15;

export function gestureSide(clientX: number, rectLeft: number, rectWidth: number): GestureSide {
  return clientX < rectLeft + rectWidth / 2 ? 'left' : 'right';
}

export function exceedsTapThreshold(
  startX: number,
  startY: number,
  clientX: number,
  clientY: number,
  threshold: number = TAP_THRESHOLD_PX
): boolean {
  return Math.hypot(clientX - startX, clientY - startY) > threshold;
}

function clamp01(value: number): number {
  return Math.min(1, Math.max(0, value));
}

/** Vertical drag → volume in [0, 1]; DRAG_RANGE_PX of travel spans the full range. */
export function volumeForDrag(startVolume: number, startY: number, currentY: number): number {
  return clamp01(startVolume + (startY - currentY) / DRAG_RANGE_PX);
}

/** Vertical drag → brightness in [MIN_BRIGHTNESS, 1] (1 = no dimming overlay). */
export function brightnessForDrag(
  startBrightness: number,
  startY: number,
  currentY: number
): number {
  const next = startBrightness + (startY - currentY) / DRAG_RANGE_PX;
  return Math.min(1, Math.max(MIN_BRIGHTNESS, next));
}

/** Temporary long-press speed: double the current rate, floored at 2x, capped at 4x. */
export function longPressRate(currentRate: number): number {
  if (!Number.isFinite(currentRate) || currentRate <= 0) return 2;
  return Math.min(Math.max(currentRate * 2, 2), 4);
}
