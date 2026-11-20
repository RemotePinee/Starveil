export const ORDERS = ['time', 'hits', 'score'] as const;
export type CatalogOrder = (typeof ORDERS)[number];

export type CatalogSearch = {
  type?: number;
  by?: CatalogOrder;
  area?: string;
  year?: string;
  class?: string;
  lang?: string;
  page?: number;
};

function text(raw: unknown): string | undefined {
  if (typeof raw !== 'string') return undefined;
  const value = raw.trim().slice(0, 40);
  return value || undefined;
}

function positivePage(raw: unknown): number | undefined {
  const value = Number(raw);
  return Number.isInteger(value) && value > 0 ? Math.min(value, 10_000) : undefined;
}

/** URL 是筛选条件的唯一来源；非法值静默丢弃，不把原始串带进请求。 */
export function validateCatalogSearch(raw: Record<string, unknown>): CatalogSearch {
  const type = Number(raw.type);
  const by = ORDERS.includes(raw.by as CatalogOrder) ? (raw.by as CatalogOrder) : undefined;
  return {
    type: Number.isInteger(type) && type > 0 ? type : undefined,
    by,
    area: text(raw.area),
    year: text(raw.year),
    class: text(raw.class),
    lang: text(raw.lang),
    page: positivePage(raw.page),
  };
}

/** 去掉分类键：/type/:id 用路径表达分类，query 里不应再留一份。 */
export function withoutType(search: CatalogSearch): CatalogSearch {
  const { type: _type, ...rest } = search;
  return rest;
}
