/**
 * VodPicker：选片弹层。
 *
 * 后台所有「手填影片 id」的地方都用它。手填的流程是先跑片库查片、记 id、再回来粘，
 * 运营一天要点几十次，这是后台最烦的一步。
 *
 * 数据走既有 `vods` 接口：有关键词按词搜，没关键词按热度给一页——不搜也能翻。
 * 点一项直接回调，调用方负责合并去重与落库。
 *
 * 尺寸由 Modal 钉死：搜索中 / 空结果 / 有结果三种状态占同一块地方。
 * 换词时保留上一批结果（压暗），不清空——清空会把弹层从「一屏海报」抽成
 * 「一行加载中」，视觉上就是弹窗缩了一下。
 */
import { useEffect, useRef, useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '@/lib/api';
import { cn } from '@/lib/utils';
import { Modal } from '@/components/ui/Modal';
import { Skeleton } from '@/components/ui/Skeleton';

type PickVod = { vod_id: number; vod_name: string; vod_pic?: string };

const PAGE = 24;
const EMPTY_VODS: PickVod[] = [];

export function VodPicker({
  open,
  onClose,
  onPick,
  picked = [],
}: {
  open: boolean;
  onClose: () => void;
  onPick: (vod: PickVod) => void;
  /** 已在列表里的 id：标灰、不可再点，避免重复添加。 */
  picked?: number[];
}) {
  const [keyword, setKeyword] = useState('');
  const [submitted, setSubmitted] = useState('');
  const inputRef = useRef<HTMLInputElement>(null);

  // 每次打开都从空关键词重来：上次搜的词留着会让下次进来看到一堆不相关的结果
  useEffect(() => {
    if (!open) return;
    setKeyword('');
    setSubmitted('');
  }, [open]);

  const query = useQuery({
    queryKey: ['vod-picker', submitted],
    queryFn: async () => {
      const url = `vods?limit=${PAGE}${submitted ? `&wd=${encodeURIComponent(submitted)}` : ''}`;
      const res = await api.get<{ list: PickVod[] }>(url);
      return res.list ?? EMPTY_VODS;
    },
    enabled: open,
    placeholderData: keepPreviousData,
    staleTime: 15_000,
  });

  const runSearch = (kw: string) => {
    const next = kw.trim();
    if (next === submitted) void query.refetch();
    else setSubmitted(next);
  };

  const list = query.data ?? EMPTY_VODS;
  const loading = query.isFetching;
  const error = query.error ? '读取片库失败，请重试' : '';
  const firstLoad = query.isLoading && list.length === 0;

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="从片库选片"
      size="lg"
      initialFocusRef={inputRef}
      bodyClassName="p-4"
      toolbar={
        <>
          {/* .ctl 自带 width:100%，在 flex 行里会把按钮挤成竖排；min-w-0 + flex-1 才是「占满剩余」 */}
          <input
            ref={inputRef}
            className="ctl h-8 min-w-0 flex-1"
            placeholder="搜片名，回车搜索"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') runSearch(keyword);
            }}
          />
          <button
            type="button"
            className="row-act shrink-0 whitespace-nowrap"
            disabled={loading}
            onClick={() => runSearch(keyword)}
          >
            搜索
          </button>
        </>
      }
      footer={<>点封面即加入；已加入的会置灰。不搜也能翻当前热门的 {PAGE} 部。</>}
    >
      {error ? <p className="empty">{error}</p> : null}

      {/* 首屏没有旧结果可留，用等量骨架撑住；有旧结果时压暗它们，不换骨架 */}
      {firstLoad && !error ? (
        <div className="grid grid-cols-6 gap-3" aria-hidden>
          {Array.from({ length: PAGE }, (_, i) => (
            <div key={i}>
              <Skeleton className="aspect-2/3 w-full rounded-poster" />
              <Skeleton className="mt-1 h-3 w-3/4 rounded-pill" />
            </div>
          ))}
        </div>
      ) : null}

      {!error && list.length > 0 ? (
        <div
          className={cn(
            'grid grid-cols-6 gap-3 transition-opacity duration-150',
            loading && 'opacity-50',
          )}
        >
          {list.map((v) => {
            const used = picked.includes(v.vod_id);
            return (
              <button
                key={v.vod_id}
                type="button"
                disabled={used || loading}
                onClick={() => onPick(v)}
                title={`${v.vod_name}${used ? '（已加入）' : ''}`}
                className={`group text-left ${used ? 'cursor-not-allowed opacity-35' : ''}`}
              >
                {/* 缺图就给一块底色，不要在这里画品牌占位——后台只需要看得出这里有一格 */}
                <span className="relative block aspect-2/3 overflow-hidden rounded-poster bg-raised">
                  {v.vod_pic ? (
                    <img src={v.vod_pic} alt="" loading="lazy" className="size-full object-cover" />
                  ) : null}
                </span>
                <span className="mt-1 block truncate text-kicker text-fg2">{v.vod_name}</span>
              </button>
            );
          })}
        </div>
      ) : null}

      {!error && !loading && list.length === 0 ? <p className="empty">没搜到片子，换个词试试</p> : null}
    </Modal>
  );
}
