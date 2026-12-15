import type { ExternalSubtitle } from '@/api/library';
import { primarySubtag } from '@/lib/player/audioTrack';

/**
 * Pick the external subtitle to load by default when playback opens.
 *
 * External sidecars always outrank embedded tracks (liberika preselects
 * the first embedded ASS track on open, and the caller applies this pick
 * over it), so only external subtitles are considered here. Priority:
 *
 * 1. the user's explicit preferred subtitle languages, in order;
 * 2. a subtitle flagged `default` in its file name;
 * 3. the first subtitle whose language primary subtag matches the
 *    preferred (UI) language primary subtag;
 * 4. the first subtitle in list order.
 */
export function pickDefaultExternalSubtitle(
  subs: ExternalSubtitle[],
  preferredLanguage: string,
  preferredLangs?: string[]
): ExternalSubtitle | undefined {
  if (subs.length === 0) return undefined;

  for (const pref of preferredLangs ?? []) {
    const want = primarySubtag(pref);
    if (!want) continue;
    const matched = subs.find((sub) => primarySubtag(sub.language ?? '') === want);
    if (matched) return matched;
  }

  const flagged = subs.find((sub) => sub.default);
  if (flagged) return flagged;

  const preferred = primarySubtag(preferredLanguage);
  if (preferred) {
    const matched = subs.find((sub) => primarySubtag(sub.language ?? '') === preferred);
    if (matched) return matched;
  }

  return subs[0];
}

export interface SubtitleTrackLike {
  id: number;
  language?: string;
  default?: boolean;
}

export interface PickEmbeddedSubtitleOptions {
  preferredSubtitleLangs?: string[];
  locale?: string;
}

/**
 * Pick the embedded subtitle track to select by default when no
 * external sidecar was chosen. Priority (mirrors the desktop native
 * player's embedded fallback):
 *
 * 1. the user's explicit preferred subtitle languages, in order;
 * 2. a track flagged `default`;
 * 3. the UI locale language;
 * 4. the first track in list order.
 */
export function pickDefaultEmbeddedSubtitle(
  tracks: SubtitleTrackLike[],
  options: PickEmbeddedSubtitleOptions
): SubtitleTrackLike | undefined {
  if (tracks.length === 0) return undefined;

  const matchFirst = (pref: string): SubtitleTrackLike | undefined => {
    if (!pref) return undefined;
    return tracks.find((track) => primarySubtag(track.language ?? '') === pref);
  };

  for (const pref of options.preferredSubtitleLangs ?? []) {
    const matched = matchFirst(primarySubtag(pref));
    if (matched) return matched;
  }

  const flagged = tracks.find((track) => track.default);
  if (flagged) return flagged;

  const byLocale = matchFirst(primarySubtag(options.locale ?? ''));
  if (byLocale) return byLocale;

  return tracks[0];
}
