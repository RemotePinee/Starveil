export type SearchParams = {
  wd?: string;
  page?: number;
};

/** URL 是搜索状态的唯一来源；这里只做归一化，不替用户编造关键词。 */
export function validateSearch(raw: Record<string, unknown>): SearchParams {
  const wd = typeof raw.wd === 'string' ? raw.wd.trim().slice(0, 80) : '';
  const pageRaw = Number(raw.page);
  const page = Number.isInteger(pageRaw) && pageRaw > 0 ? Math.min(pageRaw, 10_000) : 1;
  return { wd, page };
}
