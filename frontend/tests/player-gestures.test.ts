/**
 * Touch gesture math for the player canvas: left/right halves drive
 * brightness/volume, long-press boosts rate temporarily.
 */
import { describe, it, expect } from 'vitest';
import {
  brightnessForDrag,
  exceedsTapThreshold,
  gestureSide,
  longPressRate,
  volumeForDrag,
  MIN_BRIGHTNESS,
} from '@/lib/player/gestures';

describe('gestureSide', () => {
  it('splits at the rect midpoint', () => {
    expect(gestureSide(49, 0, 100)).toBe('left');
    expect(gestureSide(50, 0, 100)).toBe('right');
    expect(gestureSide(150, 100, 100)).toBe('right');
    expect(gestureSide(149, 100, 100)).toBe('left');
  });
});

describe('exceedsTapThreshold', () => {
  it('ignores movement within the threshold', () => {
    expect(exceedsTapThreshold(100, 100, 105, 108)).toBe(false);
    expect(exceedsTapThreshold(100, 100, 100, 100)).toBe(false);
  });

  it('triggers beyond the threshold in any direction', () => {
    expect(exceedsTapThreshold(100, 100, 100, 120)).toBe(true);
    expect(exceedsTapThreshold(100, 100, 80, 100)).toBe(true);
    expect(exceedsTapThreshold(100, 100, 112, 112)).toBe(true);
  });
});

describe('volumeForDrag', () => {
  it('maps 160px of upward travel to full volume swing', () => {
    expect(volumeForDrag(0.5, 400, 240)).toBeCloseTo(1);
    expect(volumeForDrag(0.5, 400, 560)).toBeCloseTo(0);
    expect(volumeForDrag(0.5, 400, 320)).toBeCloseTo(1);
  });

  it('clamps to [0, 1]', () => {
    expect(volumeForDrag(0.9, 400, 0)).toBe(1);
    expect(volumeForDrag(0.1, 0, 400)).toBe(0);
  });

  it('horizontal movement does not affect volume', () => {
    expect(volumeForDrag(0.4, 300, 300)).toBeCloseTo(0.4);
  });
});

describe('brightnessForDrag', () => {
  it('dims on downward drag and restores on upward drag', () => {
    expect(brightnessForDrag(1, 400, 480)).toBeCloseTo(0.5);
    expect(brightnessForDrag(0.5, 480, 400)).toBeCloseTo(1);
  });

  it('clamps to [MIN_BRIGHTNESS, 1]', () => {
    expect(brightnessForDrag(0.2, 400, 900)).toBe(MIN_BRIGHTNESS);
    expect(brightnessForDrag(0.9, 400, 0)).toBe(1);
  });
});

describe('longPressRate', () => {
  it('doubles the current rate floored at 2x', () => {
    expect(longPressRate(1)).toBe(2);
    expect(longPressRate(1.25)).toBe(2.5);
    expect(longPressRate(1.5)).toBe(3);
  });

  it('caps at 4x', () => {
    expect(longPressRate(2)).toBe(4);
    expect(longPressRate(3)).toBe(4);
    expect(longPressRate(4)).toBe(4);
  });

  it('falls back to 2x for invalid rates', () => {
    expect(longPressRate(0)).toBe(2);
    expect(longPressRate(Number.NaN)).toBe(2);
    expect(longPressRate(-1)).toBe(2);
  });
});
