/**
 * 资源页的列装配：把 schema 的 ColumnSpec 翻成 DataTable 需要的 Column。
 *
 * 单独一个文件是因为 ResourcePage 已经贴着行数上限，而这段"哪种列该挂 render"
 * 的判断本身就有三种来源（schema 自定义、树形名称、rel 名称、状态徽章），
 * 混在页面里既难读也难改。
 */
import type { Column } from '@/components/ui/DataTable';
import { renderBadge } from './resource-utils';
import type { ColumnSpec } from './schema/types';

export type ColumnContext = {
  /** 树形资源的主键字段（分类页）；没有树时为空 */
  treeKey?: string;
  /** rel 字段 → 名称的映射（如 block_id → 区块名） */
  nameByID: Map<string, string>;
  /** 树形名称的渲染：带层级缩进 */
  renderTreeName: (row: Record<string, unknown>) => React.ReactNode;
  isNumeric: (key: string) => boolean;
  isStrong: (key: string) => boolean;
};

export function buildColumns(
  columns: ColumnSpec[],
  ctx: ColumnContext,
): Column<Record<string, unknown>>[] {
  return columns.map((c) => {
    const base = {
      key: c.key,
      label: c.label,
      width: c.width,
      numeric: ctx.isNumeric(c.key),
      strong: ctx.isStrong(c.key),
    };
    // schema 自带的渲染优先：多字段合成的徽章（播放器的解析方式）只能在这一层表达
    if (c.render) {
      return { ...base, render: (row: Record<string, unknown>) => c.render?.(row) };
    }
    // 只有真正需要自定义渲染的列才挂 render：
    // 挂了 render 却返回 undefined 会把默认格式化短路掉，单元格变空白。
    if (ctx.treeKey && c.key === 'name') {
      return { ...base, render: (row: Record<string, unknown>) => ctx.renderTreeName(row) };
    }
    if (ctx.treeKey && c.key === ctx.treeKey) {
      return {
        ...base,
        render: (row: Record<string, unknown>) => ctx.nameByID.get(String(row[c.key])) ?? '—',
      };
    }
    // 状态列按映射出中文徽章：published / 0 这类原值不直接摊给运营看
    if (c.badge) {
      return { ...base, render: (row: Record<string, unknown>) => renderBadge(row[c.key], c.badge!) };
    }
    return base;
  });
}
