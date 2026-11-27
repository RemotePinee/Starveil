export type RankTab = 'list' | 'week' | 'day';
export type RankSearch = { tab?: RankTab };

export function validateRankSearch(raw: Record<string, unknown>): RankSearch {
  if (raw.tab === 'week' || raw.tab === 'day') return { tab: raw.tab };
  return { tab: 'list' };
}
