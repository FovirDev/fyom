/**
 * Fullscreen/orientation helper behaviour.
 *
 * Regression context: tapping fullscreen on a handheld only called
 * requestFullscreen(), which never rotates the screen — playback stayed
 * portrait. These tests pin the landscape-lock wiring and its silent
 * degradation on platforms without the APIs (iOS Safari, desktop).
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import {
  enterFullscreen,
  exitFullscreen,
  fullscreenElement,
  lockLandscapeOnCoarsePointer,
  unlockOrientation,
} from '@/lib/player/fullscreen';

function fakeElement(overrides: Record<string, unknown> = {}) {
  return overrides as unknown as HTMLElement;
}

function stubMatchMedia(coarse: boolean) {
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query === '(pointer: coarse)' ? coarse : false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }));
}

function stubOrientation(orientation: Record<string, unknown> | undefined) {
  vi.stubGlobal('screen', { orientation });
}

beforeEach(() => {
  vi.restoreAllMocks();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('enterFullscreen', () => {
  it('prefers the standard requestFullscreen', async () => {
    const standard = vi.fn(async () => undefined);
    const webkit = vi.fn(async () => undefined);
    const el = fakeElement({ requestFullscreen: standard, webkitRequestFullscreen: webkit });
    await enterFullscreen(el);
    expect(standard).toHaveBeenCalledTimes(1);
    expect(webkit).not.toHaveBeenCalled();
  });

  it('falls back to webkitRequestFullscreen', async () => {
    const webkit = vi.fn(async () => undefined);
    const el = fakeElement({ webkitRequestFullscreen: webkit });
    await enterFullscreen(el);
    expect(webkit).toHaveBeenCalledTimes(1);
  });

  it('throws when no fullscreen API exists (e.g. iPhone Safari element)', async () => {
    await expect(enterFullscreen(fakeElement())).rejects.toThrow('not available');
  });
});

describe('exitFullscreen', () => {
  it('uses document.exitFullscreen when available', async () => {
    const exit = vi.fn(async () => undefined);
    Object.defineProperty(document, 'exitFullscreen', { value: exit, configurable: true });
    await exitFullscreen();
    expect(exit).toHaveBeenCalledTimes(1);
  });

  it('falls back to webkitExitFullscreen', async () => {
    const exit = vi.fn(async () => undefined);
    Object.defineProperty(document, 'exitFullscreen', { value: undefined, configurable: true });
    Object.defineProperty(document, 'webkitExitFullscreen', { value: exit, configurable: true });
    await exitFullscreen();
    expect(exit).toHaveBeenCalledTimes(1);
  });
});

describe('fullscreenElement', () => {
  it('reads the standard property, then the webkit one', () => {
    const el = fakeElement();
    Object.defineProperty(document, 'fullscreenElement', { value: el, configurable: true });
    expect(fullscreenElement()).toBe(el);
    Object.defineProperty(document, 'fullscreenElement', { value: null, configurable: true });
    Object.defineProperty(document, 'webkitFullscreenElement', { value: el, configurable: true });
    expect(fullscreenElement()).toBe(el);
  });
});

describe('lockLandscapeOnCoarsePointer', () => {
  it('locks landscape on coarse pointers when the API exists', async () => {
    const lock = vi.fn(async () => undefined);
    stubMatchMedia(true);
    stubOrientation({ lock });
    await lockLandscapeOnCoarsePointer();
    expect(lock).toHaveBeenCalledWith('landscape');
  });

  it('does nothing on fine pointers (desktop)', async () => {
    const lock = vi.fn(async () => undefined);
    stubMatchMedia(false);
    stubOrientation({ lock });
    await lockLandscapeOnCoarsePointer();
    expect(lock).not.toHaveBeenCalled();
  });

  it('does nothing when orientation.lock is unsupported (iOS Safari)', async () => {
    stubMatchMedia(true);
    stubOrientation({ type: 'portrait-primary' });
    await expect(lockLandscapeOnCoarsePointer()).resolves.toBeUndefined();
  });

  it('swallows lock rejections (system rotation locked)', async () => {
    const lock = vi.fn(async () => {
      throw new Error('disallowed');
    });
    stubMatchMedia(true);
    stubOrientation({ lock });
    await expect(lockLandscapeOnCoarsePointer()).resolves.toBeUndefined();
  });
});

describe('unlockOrientation', () => {
  it('calls screen.orientation.unlock when available', () => {
    const unlock = vi.fn();
    stubOrientation({ unlock });
    unlockOrientation();
    expect(unlock).toHaveBeenCalledTimes(1);
  });

  it('is a no-op without orientation', () => {
    stubOrientation(undefined);
    expect(() => unlockOrientation()).not.toThrow();
  });
});
