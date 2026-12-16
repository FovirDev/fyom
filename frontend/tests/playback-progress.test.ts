/**
 * Playback-progress save/resume decisions (mirrors the native player's
 * 10s save buckets and near-end restart).
 */
import { describe, it, expect } from 'vitest';
import {
  buildProgressPayload,
  progressBucket,
  resumePosition,
  shouldSaveProgress,
} from '@/lib/player/playbackProgress';

describe('progressBucket / shouldSaveProgress', () => {
  it('buckets positions by 10 seconds', () => {
    expect(progressBucket(0)).toBe(0);
    expect(progressBucket(9.9)).toBe(0);
    expect(progressBucket(10)).toBe(1);
    expect(progressBucket(61)).toBe(6);
  });

  it('saves when crossing into a new bucket, not within one', () => {
    expect(shouldSaveProgress(-1, 0.5)).toBe(false); // below 1s: nothing to resume
    expect(shouldSaveProgress(-1, 1)).toBe(true);
    expect(shouldSaveProgress(0, 9)).toBe(false);
    expect(shouldSaveProgress(0, 10)).toBe(true);
    expect(shouldSaveProgress(6, 5)).toBe(true); // seek backwards crosses buckets too
  });

  it('tolerates non-finite positions', () => {
    expect(progressBucket(NaN)).toBe(0);
    expect(shouldSaveProgress(0, NaN)).toBe(false);
  });
});

describe('resumePosition', () => {
  it('resumes mid-item progress', () => {
    expect(resumePosition({ position: 600, duration: 3600, finished: false })).toBe(600);
  });

  it('does not resume finished, empty, or unknown progress', () => {
    expect(resumePosition(null)).toBeNull();
    expect(resumePosition(undefined)).toBeNull();
    expect(resumePosition({ position: 600, duration: 3600, finished: true })).toBeNull();
    expect(resumePosition({ position: 0, duration: 3600, finished: false })).toBeNull();
    expect(resumePosition({ position: 600, duration: 0, finished: false })).toBeNull();
  });

  it('restarts near the end instead of resuming the tail', () => {
    expect(resumePosition({ position: 3419, duration: 3600, finished: false })).toBe(3419);
    expect(resumePosition({ position: 3420, duration: 3600, finished: false })).toBeNull(); // 95%
    expect(resumePosition({ position: 3600, duration: 3600, finished: false })).toBeNull();
  });
});

describe('buildProgressPayload', () => {
  it('truncates to whole seconds and clamps position into duration', () => {
    expect(buildProgressPayload(12.9, 100.5, false)).toEqual({
      position: 12,
      duration: 100,
      finished: false,
    });
    expect(buildProgressPayload(150, 100, true)).toEqual({
      position: 100,
      duration: 100,
      finished: true,
    });
  });

  it('zeroes non-finite or negative values', () => {
    expect(buildProgressPayload(NaN, -5, false)).toEqual({
      position: 0,
      duration: 0,
      finished: false,
    });
  });
});
