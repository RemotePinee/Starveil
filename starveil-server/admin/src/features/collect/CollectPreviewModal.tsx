import { useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';

/**
 * 采集预览弹窗：先看源站目录，再决定采什么。
 *
 * 对齐苹果CMS 的采集页：关键字搜索 + 分页浏览 + 「采选中 / 采当天 / 采全部」。
 * 之前只能填页数闭着眼睛入队，运营看不到采进来的是什么，也没法只补某几部。
 *
 * 三种采法对应后端入队参数：
 *   采选中 → 无（预览接口暂不支持按 id 采，走源站 ids；见 TODO）
 *   采当天 → recent_hours = 24
 *   采全部 → pages = 页数输入值，recent_hours = 0
 */

export type PreviewRow = {
  vod_id: number;
  name: string;
  type_id: number;
  type_name: string;
  remarks: string;
  time: string;
  /** 源分类是否已绑本地分类；false 的条目采集时会被直接跳过。 */
  bound: boolean;
};

type PreviewPayload = {
  list: PreviewRow[];
  page: number;
  pagecount: number;
  pagesize: number;
  total: number;
};

const PAGE_SIZE = 20;

/** 采什么：当天（24h）/ 本周（168h）/ 全部（不限制）。 */
export type CollectScope = 'day' | 'week' | 'all';

export function CollectPreviewModal({
  sourceID,
  sourceName,
  onClose,
  onCollect,
  busy,
}: {
  sourceID: number;
  sourceName: string;
  onClose: () => void;
  /** ids 非空时表示「只采这几部」，pages/scope 被忽略。 */
  onCollect: (pages: number, scope: CollectScope, ids?: number[]) => void;
  busy: boolean;
}) {
  const [page, setPage] = useState(1);
  const [wd, setWd] = useState('');
  const [keyword, setKeyword] = useState('');
  const [pages, setPages] = useState('1');
  // 勾选的源站影片 id：采选中用它，走 ac=detail&ids=
  const [picked, setPicked] = useState<Set<number>>(new Set());

  // 换源或换关键字都从第一页看起
  useEffect(() => setPage(1), [sourceID, keyword]);

  const query = useQuery({
    queryKey: ['collect-preview', sourceID, page, keyword],
    queryFn: () =>
      api.get<PreviewPayload>(
        `collect/preview?source_id=${sourceID}&page=${page}&limit=${PAGE_SIZE}`
          + (keyword ? `&wd=${encodeURIComponent(keyword)}` : ''),
      ),
  });

  const data = query.data;
  const pageCount = Math.max(1, data?.pagecount ?? 1);

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/60 p-6">
      <div
        role="dialog"
        aria-modal="true"
        aria-label="采集预览"
        className="flex max-h-full w-full max-w-5xl flex-col overflow-hidden rounded-tile bg-tile shadow-pop"
      >
        <div className="pane-head">
          <h3 className="text-sm font-bold text-fg">采集预览 · {sourceName}</h3>
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={onClose}>
            关闭
          </button>
        </div>

        <div className="flex items-center gap-2 border-b border-line/60 px-4 py-3">
          <input
            className="ctl flex-1"
            placeholder="按片名搜索源站（留空看全部）"
            value={wd}
            onChange={(e) => setWd(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') setKeyword(wd.trim());
            }}
          />
          <button type="button" className="btn btn-ghost" onClick={() => setKeyword(wd.trim())}>
            查询
          </button>
          <span className="text-xs text-fg3">
            {data ? `共 ${data.total} 条` : '加载中…'}
          </span>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-4">
          {query.isPending ? (
            // 弹窗里不用 PageSkeleton：那是概览页的 12 列栅格，放进来是几块大方块
            <p className="p-6 text-center text-xs text-fg3">正在拉取源站目录…</p>
          ) : query.error ? (
            <p className="p-4 text-xs text-tomato">{errorText(query.error, '拉取源站目录失败')}</p>
          ) : !data || data.list.length === 0 ? (
            <p className="p-6 text-center text-xs text-fg3">源站这一页没有数据</p>
          ) : (
            <table className="tbl tbl-fixed">
              <thead>
                <tr>
                  <th scope="col" style={{ width: 40 }}>
                    <input
                      type="checkbox"
                      aria-label="全选本页"
                      checked={!!data && data.list.length > 0 && data.list.every((r) => picked.has(r.vod_id))}
                      onChange={(e) => {
                        const next = new Set(picked);
                        for (const r of data?.list ?? []) {
                          if (e.target.checked) next.add(r.vod_id);
                          else next.delete(r.vod_id);
                        }
                        setPicked(next);
                      }}
                    />
                  </th>
                  <th scope="col">名称</th>
                  <th scope="col" style={{ width: 160 }}>分类</th>
                  <th scope="col" style={{ width: 90 }}>绑定</th>
                  <th scope="col" style={{ width: 120 }}>备注</th>
                  <th scope="col" style={{ width: 170 }}>更新时间</th>
                </tr>
              </thead>
              <tbody>
                {(data?.list ?? []).map((row) => (
                  <tr key={row.vod_id}>
                    <td>
                      <input
                        type="checkbox"
                        aria-label={`选择 ${row.name}`}
                        checked={picked.has(row.vod_id)}
                        onChange={(e) => {
                          const next = new Set(picked);
                          if (e.target.checked) next.add(row.vod_id);
                          else next.delete(row.vod_id);
                          setPicked(next);
                        }}
                      />
                    </td>
                    <td>{row.name}</td>
                    <td>{row.type_name || '—'}</td>
                    {/* 未绑定的条目采不进来：在这里就说清楚，别让运营以为漏采 */}
                    <td>
                      <span className={row.bound ? 'text-xs text-success' : 'text-xs text-tomato'}>
                        {row.bound ? '已绑' : '未绑'}
                      </span>
                    </td>
                    <td>{row.remarks || '—'}</td>
                    <td>{row.time || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>

        <div className="flex items-center gap-2 border-t border-line/60 px-4 py-3">
          <label className="flex shrink-0 items-center gap-1.5 text-xs whitespace-nowrap text-fg3" htmlFor="preview-pages">
            抓取页数
            <input
              className="ctl w-20" id="preview-pages" inputMode="numeric"
              value={pages} onChange={(e) => setPages(e.target.value)}
            />
          </label>
          <span className="shrink-0 text-xs whitespace-nowrap text-fg3">
            {data ? `第 ${data.page} / ${pageCount} 页` : ''}
          </span>

          <span className="flex-1" />

          <button
            type="button" className="btn btn-ghost"
            disabled={page <= 1} onClick={() => setPage(page - 1)}
          >
            上一页
          </button>
          <button
            type="button" className="btn btn-ghost"
            disabled={page >= pageCount} onClick={() => setPage(page + 1)}
          >
            下一页
          </button>

          <button
            type="button" className="btn btn-ghost"
            disabled={busy || picked.size === 0}
            onClick={() => onCollect(Number(pages) || 1, 'all', [...picked])}
          >
            采选中（{picked.size}）
          </button>
          <button
            type="button" className="btn btn-ghost"
            disabled={busy} onClick={() => onCollect(Number(pages) || 1, 'day')}
          >
            采当天
          </button>
          <button
            type="button" className="btn btn-ghost"
            disabled={busy} onClick={() => onCollect(Number(pages) || 1, 'week')}
          >
            采本周
          </button>
          <button
            type="button" className="btn btn-primary"
            disabled={busy} onClick={() => onCollect(Number(pages) || 1, 'all')}
          >
            {busy ? '提交中…' : '采全部'}
          </button>
        </div>
      </div>
    </div>
  );
}
