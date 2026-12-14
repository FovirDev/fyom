// External database IDs (NFO <uniqueid>) rendered as outbound links
// on the detail page. The API exposes unique_ids as a type -> value
// map; parsing here also tolerates the raw JSON string / array forms
// so the helper stays robust against payload shape changes.

export interface ExternalIdLink {
  provider: string;
  label: string;
  value: string;
  url?: string;
}

type ProviderRule = (id: string, mediaType: string) => string;

const PROVIDERS: Record<string, { label: string; url?: ProviderRule }> = {
  imdb: {
    label: 'IMDb',
    url: (id) => `https://www.imdb.com/title/${id}/`,
  },
  tmdb: {
    label: 'TMDB',
    url: (id, mediaType) =>
      `https://www.themoviedb.org/${mediaType === 'movie' ? 'movie' : 'tv'}/${id}`,
  },
  tvdb: {
    label: 'TVDB',
    url: (id, mediaType) =>
      mediaType === 'movie'
        ? `https://thetvdb.com/?tab=movie&id=${id}`
        : `https://thetvdb.com/?tab=series&id=${id}`,
  },
};

const PROVIDER_ORDER = ['imdb', 'tmdb', 'tvdb'];

export function parseUniqueIds(raw: unknown): Record<string, string> {
  let value: unknown = raw;
  if (typeof value === 'string') {
    try {
      value = JSON.parse(value) as unknown;
    } catch {
      return {};
    }
  }
  if (Array.isArray(value)) {
    const map: Record<string, string> = {};
    for (const entry of value) {
      if (entry && typeof entry === 'object') {
        const record = entry as { type?: unknown; value?: unknown };
        if (typeof record.type === 'string' && typeof record.value === 'string') {
          map[record.type] = record.value;
        }
      }
    }
    return map;
  }
  if (value && typeof value === 'object') {
    const map: Record<string, string> = {};
    for (const [type, id] of Object.entries(value as Record<string, unknown>)) {
      if (typeof id === 'string' && id !== '') map[type] = id;
    }
    return map;
  }
  return {};
}

export function externalIdLinks(raw: unknown, mediaType?: string): ExternalIdLink[] {
  const ids = parseUniqueIds(raw);
  const type = mediaType ?? '';
  const links: ExternalIdLink[] = [];
  for (const provider of PROVIDER_ORDER) {
    const id = ids[provider];
    if (!id) continue;
    const rule = PROVIDERS[provider];
    links.push({
      provider,
      label: rule.label,
      value: id,
      url: rule.url?.(id, type),
    });
    delete ids[provider];
  }
  for (const provider of Object.keys(ids).sort()) {
    links.push({ provider, label: provider, value: ids[provider] });
  }
  return links;
}
