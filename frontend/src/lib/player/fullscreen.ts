// Fullscreen + orientation helpers for handheld playback.
//
// requestFullscreen alone never rotates the screen: handheld Chrome
// additionally needs screen.orientation.lock('landscape') from the
// fullscreen user gesture, and iOS Safari has no orientation-lock API
// at all (rotation there is physical only). Every helper degrades
// silently when the platform lacks the APIs.

type WebkitElement = HTMLElement & {
  webkitRequestFullscreen?: () => Promise<void>;
};

type WebkitDocument = Document & {
  webkitFullscreenElement?: Element | null;
  webkitExitFullscreen?: () => Promise<void>;
};

type LockableOrientation = ScreenOrientation & {
  lock?: (orientation: string) => Promise<void>;
};

export function fullscreenElement(): Element | null {
  const doc = document as WebkitDocument;
  return doc.fullscreenElement ?? doc.webkitFullscreenElement ?? null;
}

export async function enterFullscreen(el: HTMLElement): Promise<void> {
  const target = el as WebkitElement;
  const request = target.requestFullscreen ?? target.webkitRequestFullscreen;
  if (!request) throw new Error('Fullscreen API is not available');
  await request.call(el);
}

export async function exitFullscreen(): Promise<void> {
  const doc = document as WebkitDocument;
  const exit = doc.exitFullscreen ?? doc.webkitExitFullscreen;
  if (exit) await exit.call(doc);
}

export async function lockLandscapeOnCoarsePointer(): Promise<void> {
  if (typeof window === 'undefined' || typeof screen === 'undefined') return;
  if (!window.matchMedia?.('(pointer: coarse)').matches) return;
  const orientation = screen.orientation as LockableOrientation | undefined;
  if (!orientation?.lock) return;
  try {
    await orientation.lock('landscape');
  } catch {
    // Rejected when system rotation is locked or platform conditions
    // are unmet; fullscreen itself already engaged.
  }
}

export function unlockOrientation(): void {
  try {
    (screen.orientation as LockableOrientation | undefined)?.unlock?.();
  } catch {
    // Not locked or unsupported — nothing to release.
  }
}
