import type { VodType } from '@/shared/api/types';
import type { CatalogSearch } from './searchParams';

export const ALL_VALUE = '';
export const ALL_TYPE_VALUE = '0';

export type FilterKind = 'type' | 'subtype' | 'order' | 'area' | 'year' | 'class' | 'lang';

export type FilterOption = { label: string; value: string };

export type FilterRow = {
  kind: FilterKind;
  label: string;
  options: FilterOption[];
  selected: string;
};

function unique(values: string[] | undefined): string[] {
  return [...new Set(values ?? [])];
}

function extendOf(types: VodType[], selected: number): VodType['extend'] {
  const current = types.find((item) => item.type_id === selected);
  if (current?.extend) return current.extend;
  const roots = types.filter((item) => item.type_pid === 0);
  if (selected > 0) return null;
  return {
    area: unique(roots.flatMap((item) => item.extend?.area ?? [])),
    year: unique(roots.flatMap((item) => item.extend?.year ?? [])),
    class: [],
    lang: unique(roots.flatMap((item) => item.extend?.lang ?? [])),
  };
}

/**
 * 把类型树与当前选值转成筛选行。规则与 Android FilterUiState 一致：
 * 分类行 → 二级 → 地区 → 年份 → 题材 → 语言 → 排序；候选为空的行不渲染。
 */
export function buildFilterRows(types: VodType[], search: CatalogSearch, selectedType: number): FilterRow[] {
  const current = types.find((item) => item.type_id === selectedType);
  const roots = types.filter((item) => item.type_pid === 0);
  const rootSelected = current ? (current.type_pid > 0 ? current.type_pid : current.type_id) : 0;
  const children = rootSelected > 0 ? types.filter((item) => item.type_pid === rootSelected) : [];
  const extend = extendOf(types, selectedType);
  const showClass = selectedType > 0;

  const rows: FilterRow[] = [];
  if (roots.length > 0) {
    rows.push({
      kind: 'type',
      label: '分类',
      options: [
        { label: '全部', value: ALL_TYPE_VALUE },
        ...roots.map((item) => ({ label: item.type_name, value: String(item.type_id) })),
      ],
      selected: String(rootSelected),
    });
  }

  if (children.length > 0) {
    rows.push({
      kind: 'subtype',
      label: '细分',
      options: [
        { label: '全部', value: String(rootSelected) },
        ...children.map((item) => ({ label: item.type_name, value: String(item.type_id) })),
      ],
      selected: String(selectedType || rootSelected),
    });
  }

  const extendRows: Array<[FilterKind, string, string[] | undefined, string]> = [
    ['area', '地区', extend?.area, search.area ?? ALL_VALUE],
    ['year', '年份', extend?.year, search.year ?? ALL_VALUE],
    ['lang', '语言', extend?.lang, search.lang ?? ALL_VALUE],
  ];
  if (showClass) extendRows.push(['class', '题材', extend?.class, search.class ?? ALL_VALUE]);

  for (const [kind, label, values, selected] of extendRows) {
    const options = unique(values);
    if (options.length === 0) continue;
    rows.push({
      kind,
      label,
      options: [{ label: '全部', value: ALL_VALUE }, ...options.map((value) => ({ label: value, value }))],
      selected,
    });
  }

  rows.push({
    kind: 'order',
    label: '排序',
    options: [
      { label: '最新', value: ALL_VALUE },
      { label: '最热', value: 'hits' },
      { label: '评分', value: 'score' },
    ],
    selected: search.by ?? ALL_VALUE,
  });

  return rows;
}
