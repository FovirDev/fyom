/**
 * Default audio track selection policy (mirrors the desktop native
 * player's pickDefaultAudioID).
 *
 * Priority: explicit user preferences > original language >
 * default-flagged track > UI locale > first track.
 */
import { describe, expect, it } from 'vitest';
import {
  parseAudioLangPrefs,
  pickDefaultAudioTrack,
  type AudioTrackLike,
} from '@/lib/player/audioTrack';

function track(id: number, language?: string, isDefault = false): AudioTrackLike {
  return { id, language, default: isDefault };
}

describe('pickDefaultAudioTrack', () => {
  it('returns undefined when there are no audio tracks', () => {
    expect(pickDefaultAudioTrack([], { locale: 'en' })).toBeUndefined();
  });

  it('prefers an explicit user preference over origin and default', () => {
    const tracks = [track(1, 'ja', true), track(2, 'en', true)];
    expect(
      pickDefaultAudioTrack(tracks, {
        originLanguage: 'ja',
        preferredAudioLangs: ['en'],
        locale: 'ja',
      })?.id
    ).toBe(2);
  });

  it('prefers the original language over default flag and locale', () => {
    const tracks = [track(1, 'ja'), track(2, 'en', true)];
    expect(pickDefaultAudioTrack(tracks, { originLanguage: 'jpn', locale: 'en' })?.id).toBe(1);
  });

  it('prefers a default-flagged track over the UI locale', () => {
    const tracks = [track(1, 'ja', true), track(2, 'en')];
    expect(pickDefaultAudioTrack(tracks, { locale: 'en' })?.id).toBe(1);
  });

  it('falls back to the UI locale language', () => {
    const tracks = [track(1, 'ja'), track(2, 'en')];
    expect(pickDefaultAudioTrack(tracks, { locale: 'en' })?.id).toBe(2);
  });

  it('falls back to the first track when nothing matches', () => {
    const tracks = [track(1, 'ja'), track(2, 'en')];
    expect(pickDefaultAudioTrack(tracks, { locale: 'ko' })?.id).toBe(1);
    expect(pickDefaultAudioTrack(tracks, {})?.id).toBe(1);
  });

  it('normalizes ISO 639-2 codes on both sides', () => {
    const tracks = [track(1, 'ja'), track(2, 'zh')];
    expect(pickDefaultAudioTrack(tracks, { preferredAudioLangs: ['chi'] })?.id).toBe(2);
    expect(pickDefaultAudioTrack(tracks, { originLanguage: 'jpn', locale: 'zh' })?.id).toBe(1);
  });
});

describe('parseAudioLangPrefs', () => {
  it('splits, trims and lowercases', () => {
    expect(parseAudioLangPrefs('JA, en-US, zh')).toEqual(['ja', 'en-us', 'zh']);
    expect(parseAudioLangPrefs('')).toEqual([]);
    expect(parseAudioLangPrefs(undefined)).toEqual([]);
  });
});
