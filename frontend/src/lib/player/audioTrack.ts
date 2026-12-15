/**
 * Default audio track selection for the web player.
 *
 * Priority (mirrors the desktop native player's policy):
 * 1. the user's explicit preferred audio languages, in order;
 * 2. the work's original language (from media metadata);
 * 3. a track flagged `default`;
 * 4. the UI locale language;
 * 5. the first audio track.
 *
 * Language comparison uses primary subtags with common ISO 639-2
 * codes normalized to ISO 639-1 ("jpn" matches "ja").
 */

export interface AudioTrackLike {
  id: number;
  language?: string;
  default?: boolean;
}

const ISO3_TO_ISO1: Record<string, string> = {
  jpn: 'ja',
  eng: 'en',
  enm: 'en',
  zho: 'zh',
  chi: 'zh',
  kor: 'ko',
  ara: 'ar',
  ger: 'de',
  deu: 'de',
  fre: 'fr',
  fra: 'fr',
  spa: 'es',
  ita: 'it',
  por: 'pt',
  rus: 'ru',
  hin: 'hi',
  tha: 'th',
  tur: 'tr',
  pol: 'pl',
  dut: 'nl',
  nld: 'nl',
  ind: 'id',
  may: 'ms',
  msa: 'ms',
  vie: 'vi',
  heb: 'he',
  ukr: 'uk',
  ces: 'cs',
  hun: 'hu',
  ell: 'el',
};

export function primarySubtag(tag: string): string {
  const primary = tag.trim().toLowerCase().split(/[-_]/)[0] ?? '';
  return ISO3_TO_ISO1[primary] ?? primary;
}

export function parseAudioLangPrefs(raw: string | undefined | null): string[] {
  if (!raw) return [];
  return raw
    .split(',')
    .map((part) => part.trim().toLowerCase())
    .filter((part) => part.length > 0);
}

export function isValidAudioLangList(raw: string): boolean {
  return parseAudioLangPrefs(raw).every((tok) => {
    const [primary, region] = tok.split('-');
    if (primary.length !== 2 && primary.length !== 3) return false;
    if (!/^[a-z]+$/.test(primary)) return false;
    if (tok.includes('-') && !region) return false;
    return true;
  });
}

export interface PickAudioOptions {
  originLanguage?: string;
  preferredAudioLangs?: string[];
  locale?: string;
}

export function pickDefaultAudioTrack<T extends AudioTrackLike>(
  tracks: T[],
  options: PickAudioOptions
): T | undefined {
  if (tracks.length === 0) return undefined;

  const matchFirst = (pref: string): T | undefined => {
    if (!pref) return undefined;
    return tracks.find((track) => primarySubtag(track.language ?? '') === pref);
  };

  for (const pref of options.preferredAudioLangs ?? []) {
    const matched = matchFirst(primarySubtag(pref));
    if (matched) return matched;
  }

  const origin = matchFirst(primarySubtag(options.originLanguage ?? ''));
  if (origin) return origin;

  const flagged = tracks.find((track) => track.default);
  if (flagged) return flagged;

  const byLocale = matchFirst(primarySubtag(options.locale ?? ''));
  if (byLocale) return byLocale;

  return tracks[0];
}
