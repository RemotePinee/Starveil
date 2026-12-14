export type SearchRouteParams = {
  wd?: string;
  page?: number;
};

export function validateSearchParams(raw: Record<string, unknown>): SearchRouteParams {
  const wd = typeof raw.wd === 'string' ? raw.wd.trim().slice(0, 60) : '';
  const parsedPage = Number(raw.page);
  const page = Number.isInteger(parsedPage) && parsedPage > 1 ? parsedPage : undefined;
  return {
    ...(wd ? { wd } : {}),
    ...(page ? { page } : {}),
  };
}
