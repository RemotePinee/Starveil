/**
 * 资源页表格上方的工具条：标题 + 条数 + 状态筛选 + 搜索 + 导出 + 新增。
 *
 * 从 ResourcePage 里抽出来，是因为这一行和表格本身没有关系，
 * 而页面已经贴着 450 行上限——再往里塞筛选控件就得删注释凑数。
 *
 * 状态筛选（review 三件套）放在导出按钮左边、与它们同一行：
 * 运营的视线本来就在这一行，切「全部」找历史行不用换视线。
 */
import { useEffect, useId } from 'react';
import { Info } from '@phosphor-icons/react';
import { useToast } from '@/components/ui/Toast';
import { Select } from '@/components/ui/Select';
import { Tooltip } from '@/components/ui/Tooltip';
import { apiUrl } from '@/lib/api';
import type { ResourceConfig } from './schema';
import { searchEnabled } from './resource-utils';

export function ResourceToolbar({
  cfg,
  total,
  error,
  notice,
  search,
  onSearch,
  filterValue,
  onFilterChange,
  onNew,
}: {
  /** 当前资源：标题、搜索/导出开关、筛选档位都从这里取 */
  cfg: ResourceConfig;
  /** 当前条件下的总条数 */
  total: number;
  /** 加载/操作错误，空串表示没有 */
  error: string;
  /** 一次性成功提示，空串表示没有 */
  notice: string;
  search: string;
  onSearch: (value: string) => void;
  /** 当前筛选档（字符串形式，空串表示「全部」） */
  filterValue: string;
  onFilterChange: (value: string) => void;
  onNew: () => void;
}) {
  // props 里带进来的错误与提示：推右下角浮层，不占布局
  const toast = useToast();
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const filter = cfg.filter;
  // 关联 label 用：Select 的 id 落在触发器按钮上，button 本身就是 labelable
  const filterId = useId();

  return (
    <div className="pane-head">
      <h2 className="text-sm font-semibold text-fg">{cfg.title}</h2>
      {cfg.hint ? (
        <Tooltip text={cfg.hint}>
          <button
            type="button"
            aria-label={`${cfg.title}说明`}
            className="grid size-4 shrink-0 place-items-center rounded-full text-fg3 transition-colors hover:text-fg"
          >
            <Info className="size-3.5" aria-hidden />
          </button>
        </Tooltip>
      ) : null}
      <span className="badge">{total}</span>
      <span className="flex-1" />
      {filter ? (
        <label className="flex items-center gap-2 text-xs text-fg3" htmlFor={filterId}>
          状态
          <Select
            id={filterId}
            ariaLabel={filter.label}
            className="w-36"
            value={filterValue}
            // 值统一转字符串：弹幕的 0 / 1 与评论的 pending 走同一套比较
            options={filter.options.map((o) => ({ value: String(o.value), label: o.label }))}
            onChange={onFilterChange}
          />
        </label>
      ) : null}
      {searchEnabled(cfg) ? (
        <input
          className="ctl ctl-search"
          placeholder="搜索"
          aria-label="搜索"
          value={search}
          onChange={(e) => onSearch(e.target.value)}
        />
      ) : null}
      {cfg.exportPath ? (
        <a className="btn btn-ghost" href={apiUrl(cfg.exportPath)} download>
          导出 CSV
        </a>
      ) : null}
      {cfg.readonly ? null : (
        <button type="button" className="btn btn-primary" onClick={onNew}>
          新增
        </button>
      )}
    </div>
  );
}
