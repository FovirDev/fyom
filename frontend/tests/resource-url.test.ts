/**
 * absoluteResourceUrl: copied stream URLs must be absolute so external
 * players (mpv, VLC) and other tabs can resolve them; the raw API value
 * is a same-origin relative path.
 */
import { describe, it, expect, vi, afterEach } from 'vitest';
import { absoluteResourceUrl, resolveResourceUrl } from '@/lib/runtime/resource';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('absoluteResourceUrl', () => {
  it('absolutizes a relative presigned stream path against the page URL', () => {
    const raw = '/api/v1/media/6f657985-6cc0-4260-abca-a435e9d4b77c/stream?exp=1797320253&sig=abc';
    expect(absoluteResourceUrl(raw)).toBe(
      `${window.location.origin}/api/v1/media/6f657985-6cc0-4260-abca-a435e9d4b77c/stream?exp=1797320253&sig=abc`
    );
  });

  it('leaves absolute URLs unchanged', () => {
    const raw = 'https://cdn.example.com/movie.mkv?exp=1&sig=x';
    expect(absoluteResourceUrl(raw)).toBe(raw);
  });

  it('returns empty for empty input', () => {
    expect(absoluteResourceUrl('')).toBe('');
    expect(absoluteResourceUrl(undefined)).toBe('');
  });

  it('falls back to the raw value when the base URL is invalid', () => {
    vi.stubGlobal('window', {
      location: { href: '::not a url' },
    });
    expect(absoluteResourceUrl('/api/v1/media/x/stream?sig=y')).toBe(
      '/api/v1/media/x/stream?sig=y'
    );
  });

  it('resolves relative paths against a custom-scheme page URL (desktop shell)', () => {
    vi.stubGlobal('window', {
      location: { href: 'mygo://localhost/play/abc' },
    });
    expect(absoluteResourceUrl('/api/v1/media/x/stream?sig=y')).toBe(
      'mygo://localhost/api/v1/media/x/stream?sig=y'
    );
  });
});

describe('resolveResourceUrl (unchanged same-origin behavior)', () => {
  it('keeps relative paths relative for in-page playback', () => {
    expect(resolveResourceUrl('/api/v1/media/x/stream?sig=y')).toBe('/api/v1/media/x/stream?sig=y');
  });
});
