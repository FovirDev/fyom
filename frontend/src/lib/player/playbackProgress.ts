/**
 * Playback-progress save/resume decisions for the browser player,
 * mirroring the native desktop player's policy (10s save buckets,
 * resume only when the saved position is comfortably mid-item).
 */

export interface SavedProgress {
  position: number;
  duration: number;
  finished: boolean;
}

export interface ProgressPayload {
  position: number;
  duration: number;
  finished: boolean;
}

/** Positions are persisted when they cross into a new bucket of this size (seconds). */
export const PROGRESS_SAVE_INTERVAL_SECONDS = 10;

/** Saved positions at or past this fraction of the duration restart from the beginning. */
export const RESUME_END_RATIO = 0.95;

export function progressBucket(position: number): number {
  if (!Number.isFinite(position) || position < 0) return 0;
  return Math.floor(position / PROGRESS_SAVE_INTERVAL_SECONDS);
}

/** Whether a timeupdate at `position` should trigger a progress write. */
export function shouldSaveProgress(lastBucket: number, position: number): boolean {
  return position >= 1 && progressBucket(position) !== lastBucket;
}

/**
 * The position to seek to when opening an item, or null to start from
 * the beginning: unknown, finished, negligible, near-end progress is
 * not resumed (replaying a finished item must not land on its tail).
 */
export function resumePosition(saved: SavedProgress | null | undefined): number | null {
  if (!saved || saved.finished) return null;
  const { position, duration } = saved;
  if (!Number.isFinite(position) || !Number.isFinite(duration)) return null;
  if (position <= 0 || duration <= 0) return null;
  if (position >= duration * RESUME_END_RATIO) return null;
  return position;
}

/** Clamp a playback state into the wire payload (whole seconds, position within duration). */
export function buildProgressPayload(
  position: number,
  duration: number,
  finished: boolean
): ProgressPayload {
  const dur = Number.isFinite(duration) && duration > 0 ? Math.trunc(duration) : 0;
  let pos = Number.isFinite(position) && position > 0 ? Math.trunc(position) : 0;
  if (dur > 0 && pos > dur) pos = dur;
  return { position: pos, duration: dur, finished };
}
