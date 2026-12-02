/**
 * 后台 AI 助手 · 未收录求片热榜面板：展示 C 端「求片收录」沉淀，支持标为已收录、忽略与单条/批量清理。
 */
import { useCallback, useEffect, useState } from 'react';
import { ArrowClockwise, BookmarkSimple, Check, Trash, X } from '@phosphor-icons/react';
import {
  clearWishlist,
  deleteWishlistItem,
  fetchAdminWishlist,
  updateWishlistStatus,
  type AdminWishlistItem,
} from '@/features/assistant/admin-assistant-api';

const STATUS_LABEL: Record<AdminWishlistItem['status'], string> = {
  pending: '待处理',
  fulfilled: '已收录',
  ignored: '已忽略',
};

export function AdminWishlistPanel() {
  const [items, setItems] = useState<AdminWishlistItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [busyId, setBusyId] = useState<number | null>(null);
  const [clearing, setClearing] = useState(false);
  const [confirmClearAll, setConfirmClearAll] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    setConfirmClearAll(false);
    try {
      const list = await fetchAdminWishlist('all');
      setItems(list);
    } catch {
      setError('求片列表加载失败，请重试。');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function setStatus(id: number, status: 'fulfilled' | 'ignored') {
    setBusyId(id);
    setConfirmClearAll(false);
    try {
      await updateWishlistStatus(id, status);
      setItems((prev) => prev.map((it) => (it.id === id ? { ...it, status } : it)));
    } finally {
      setBusyId(null);
    }
  }

  async function removeOne(id: number) {
    setBusyId(id);
    setConfirmClearAll(false);
    try {
      await deleteWishlistItem(id);
      setItems((prev) => prev.filter((it) => it.id !== id));
    } finally {
      setBusyId(null);
    }
  }

  async function handleClear(scope: 'done' | 'all') {
    if (scope === 'all' && !confirmClearAll) {
      setConfirmClearAll(true);
      return;
    }
    setClearing(true);
    setConfirmClearAll(false);
    try {
      await clearWishlist(scope);
      setItems((prev) => (scope === 'all' ? [] : prev.filter((it) => it.status === 'pending')));
    } finally {
      setClearing(false);
    }
  }

  const hasDone = items.some((it) => it.status !== 'pending');

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="min-w-0 flex-1 text-xs text-fg3">
          C 端点击「求片收录」后实时沉淀至此，按求片次数与最近热度排序。
        </p>
        <div className="flex shrink-0 items-center gap-1.5">
          {hasDone ? (
            <button
              type="button"
              onClick={() => void handleClear('done')}
              disabled={loading || clearing}
              className="inline-flex shrink-0 items-center gap-1 rounded-control bg-tile2 px-2 py-1 text-mini text-fg2 hover:bg-tile3 hover:text-fg disabled:opacity-40"
            >
              清理已处理
            </button>
          ) : null}
          {items.length > 0 ? (
            <button
              type="button"
              onClick={() => void handleClear('all')}
              onBlur={() => setConfirmClearAll(false)}
              disabled={loading || clearing}
              className={`inline-flex shrink-0 items-center gap-1 rounded-control px-2 py-1 text-mini transition-colors disabled:opacity-40 ${
                confirmClearAll
                  ? 'bg-tomato/20 font-medium text-tomato hover:bg-tomato/30'
                  : 'bg-tile2 text-fg2 hover:bg-tile3 hover:text-fg'
              }`}
            >
              <Trash className="size-3.5" aria-hidden />
              {confirmClearAll ? '确认清空' : '清空'}
            </button>
          ) : null}
          <button
            type="button"
            onClick={() => void load()}
            disabled={loading || clearing}
            aria-label="刷新求片榜"
            className="inline-flex shrink-0 items-center gap-1 rounded-control bg-tile2 px-2 py-1 text-mini text-fg2 hover:bg-tile3 disabled:opacity-40"
          >
            <ArrowClockwise className="size-3.5" aria-hidden />
            刷新
          </button>
        </div>
      </div>

      {error ? (
        <p className="rounded-card bg-tile2 px-3 py-2 text-xs text-tomato">{error}</p>
      ) : loading ? (
        <div className="flex flex-col gap-2">
          {[0, 1, 2].map((n) => (
            <div key={n} className="h-14 animate-pulse rounded-card bg-tile2/70" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="flex flex-col items-center gap-1.5 rounded-card bg-tile px-4 py-8 text-center">
          <BookmarkSimple className="size-6 text-fg3" aria-hidden />
          <p className="text-xs font-medium text-fg2">暂无未收录求片记录</p>
          <p className="text-mini text-fg3">用户在 C 端点击「求片收录」后会自动出现在这里</p>
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          {items.map((item) => {
            const meta = [item.vod_year, item.type_name].filter(Boolean).join(' · ');
            const isPending = item.status === 'pending';
            const disabled = busyId === item.id || clearing;
            return (
              <div
                key={item.id}
                className="flex items-center justify-between gap-2.5 rounded-card border border-soft bg-tile px-3 py-2.5"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-1.5">
                    <span className="truncate text-xs font-semibold text-fg">{item.vod_name}</span>
                    <span className="shrink-0 rounded-control bg-lime/15 px-1.5 py-0.5 font-mono text-mini font-medium text-lime">
                      {item.hits}人求片
                    </span>
                  </div>
                  <p className="mt-0.5 truncate text-mini text-fg3">
                    {meta || '未标注年份分类'} · {STATUS_LABEL[item.status]}
                  </p>
                </div>

                <div className="flex shrink-0 items-center gap-1">
                  {isPending ? (
                    <>
                      <button
                        type="button"
                        disabled={disabled}
                        onClick={() => void setStatus(item.id, 'fulfilled')}
                        title="标为已收录"
                        className="inline-flex items-center gap-0.5 rounded-control bg-lime/20 px-2 py-1 text-mini font-medium text-lime hover:bg-lime/30 disabled:opacity-40"
                      >
                        <Check className="size-3" aria-hidden />
                        已收录
                      </button>
                      <button
                        type="button"
                        disabled={disabled}
                        onClick={() => void setStatus(item.id, 'ignored')}
                        title="忽略"
                        className="rounded-control bg-tile2 p-1 text-fg3 hover:bg-tile3 hover:text-fg disabled:opacity-40"
                      >
                        <X className="size-3.5" aria-hidden />
                      </button>
                    </>
                  ) : (
                    <span className="shrink-0 rounded-control bg-tile2 px-2 py-0.5 text-mini text-fg3">
                      {STATUS_LABEL[item.status]}
                    </span>
                  )}
                  <button
                    type="button"
                    disabled={disabled}
                    onClick={() => void removeOne(item.id)}
                    aria-label={`删除 ${item.vod_name}`}
                    title="删除记录"
                    className="rounded-control bg-tile2 p-1 text-fg3 hover:bg-tomato/20 hover:text-tomato disabled:opacity-40"
                  >
                    <Trash className="size-3.5" aria-hidden />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
