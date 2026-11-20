export type RankTab = 'zhui' | 'list';
export type RankSearch = { tab?: RankTab };

export function validateRankSearch(raw: Record<string, unknown>): RankSearch {
  return { tab: raw.tab === 'list' ? 'list' : 'zhui' };
}
