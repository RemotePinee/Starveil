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
  emptyHint?: string;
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
 * 把类型树与当前选值转成结构恒定的筛选行。
 *
 * 固定输出 5 个筛选维度行（频道 / 类型 / 地区 / 年份 / 语言）+ 排序元数据行：
 * 无论切到哪个分类或子分类，行数永远保持 5 行，切换维度时下方排序条与海报墙零跳动。
 */
export function buildFilterRows(types: VodType[], search: CatalogSearch, selectedType: number): FilterRow[] {
  const current = types.find((item) => item.type_id === selectedType);
  const roots = types.filter((item) => item.type_pid === 0);
  const rootSelected = current ? (current.type_pid > 0 ? current.type_pid : current.type_id) : 0;
  const children = rootSelected > 0 ? types.filter((item) => item.type_pid === rootSelected) : [];
  const extend = extendOf(types, selectedType);
  const classOptions = selectedType > 0 ? unique(extend?.class) : [];

  const rows: FilterRow[] = [];
  if (roots.length > 0) {
    rows.push({
      kind: 'type',
      label: '频道',
      options: [
        { label: '全部', value: ALL_TYPE_VALUE },
        ...roots.map((item) => ({ label: item.type_name, value: String(item.type_id) })),
      ],
      selected: String(rootSelected),
    });

    const subtypeOptions: FilterOption[] = [
      { label: '全部', value: String(rootSelected) },
      ...children.map((item) => ({ label: item.type_name, value: String(item.type_id) })),
      ...classOptions.map((value) => ({ label: value, value: `class:${value}` })),
    ];
    const subtypeSelected = search.class
      ? `class:${search.class}`
      : selectedType > 0 && current && current.type_pid > 0
        ? String(selectedType)
        : String(rootSelected);

    rows.push({
      kind: 'subtype',
      label: '类型',
      options: subtypeOptions,
      selected: subtypeSelected,
      emptyHint:
        subtypeOptions.length <= 1
          ? rootSelected === 0
            ? '选择上方频道可按细分类型筛选'
            : '当前频道暂无细分类型'
          : undefined,
    });
  }

  const extendRows: Array<[FilterKind, string, string[] | undefined, string]> = [
    ['area', '地区', extend?.area, search.area ?? ALL_VALUE],
    ['year', '年份', extend?.year, search.year ?? ALL_VALUE],
    ['lang', '语言', extend?.lang, search.lang ?? ALL_VALUE],
  ];
  for (const [kind, label, values, selected] of extendRows) {
    const options = unique(values);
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
