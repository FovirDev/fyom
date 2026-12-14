// Adjacent-episode lookup for the episode detail page.
//
// Episodes come from getEpisodes(showId), already ordered by season,
// then episode on the server; sorting again here keeps the navigation
// correct regardless of the response order. Missing numbers sort first
// (SQLite ASC puts NULLs first), matching the server ordering.

export interface EpisodeRef {
  id: string;
  season?: number | null;
  episode?: number | null;
}

export interface AdjacentEpisodes<T> {
  prev?: T;
  next?: T;
}

function numberKey(value: number | null | undefined): number {
  return value ?? -1;
}

export function sortEpisodes<T extends EpisodeRef>(episodes: readonly T[]): T[] {
  return [...episodes].sort(
    (a, b) =>
      numberKey(a.season) - numberKey(b.season) || numberKey(a.episode) - numberKey(b.episode)
  );
}

export function findAdjacentEpisodes<T extends EpisodeRef>(
  episodes: readonly T[],
  currentId: string
): AdjacentEpisodes<T> {
  const sorted = sortEpisodes(episodes);
  const index = sorted.findIndex((episode) => episode.id === currentId);
  if (index < 0) return {};
  return { prev: sorted[index - 1], next: sorted[index + 1] };
}

export function formatEpisodeCode(episode: EpisodeRef): string {
  const parts: string[] = [];
  if (episode.season !== undefined && episode.season !== null) {
    parts.push(`S${String(episode.season).padStart(2, '0')}`);
  }
  if (episode.episode !== undefined && episode.episode !== null) {
    parts.push(`E${String(episode.episode).padStart(2, '0')}`);
  }
  return parts.join(' ');
}
