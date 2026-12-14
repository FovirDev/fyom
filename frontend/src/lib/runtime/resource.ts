/**
 * Runtime-aware resource URL normalization.
 *
 * In both desktop (MyGo) and browser mode, API calls use relative paths
 * that are served by the same-origin backend.
 */

/**
 * Normalize a resource URL for the current runtime environment.
 *
 * - empty input -> ''
 * - already absolute (http:// or https://) -> unchanged
 * - /api/v1/... paths -> kept as-is (same origin in both modes)
 */
export function resolveResourceUrl(raw?: string): string {
  if (!raw) return '';

  // Already absolute.
  if (raw.startsWith('http://') || raw.startsWith('https://')) {
    return raw;
  }

  // In both desktop and browser mode, relative paths are served
  // by the same-origin backend.
  return raw;
}

/**
 * Absolutize a resource URL against the current page URL.
 *
 * Same-origin playback works with the relative form, but a copied
 * stream URL must be absolute to be usable in another tab or an
 * external player (mpv, VLC).
 */
export function absoluteResourceUrl(raw?: string): string {
  if (!raw) return '';
  try {
    return new URL(raw, window.location.href).href;
  } catch {
    return raw;
  }
}
