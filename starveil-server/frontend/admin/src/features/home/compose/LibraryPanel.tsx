/**
 * 编排页右栏：当前模块的标题 + 已配置影片 + 片库搜索。
 */
import { useEffect, useState } from 'react';
import { useToast } from '@/components/ui/Toast';
import { MODULE_LABELS } from '../preview-labels';
import type { PreviewVod } from '../PhonePreview';
import type { Row } from './model';

export function LibraryPanel({
  current,
  block,
  configuredVods,
  results,
  keyword,
  error,
  notice,
  onKeyword,
  onSearch,
  onAddVod,
  onRemoveVod,
  onSaveTitle,
}: {
  current: string;
  block?: Row;
  configuredVods: PreviewVod[];
  results: PreviewVod[];
  keyword: string;
  error: string;
  notice: string;
  onKeyword: (value: string) => void;
  onSearch: () => void;
  onAddVod: (vod: PreviewVod) => void;
  onRemoveVod: (id: number) => void;
  onSaveTitle: (slot: string, title: string, subtitle: string) => Promise<void>;
}) {
  // 错误与提示由上层传入，推右下角浮层而不是在面板里占一行
  const toast = useToast();
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);

  return (
    <section className="flex min-h-0 flex-col rounded-tile bg-tile p-3">
      <div className="px-0.5 pb-2 pt-2.5 font-mono text-kicker uppercase tracking-[0.14em] text-fg3">
        当前模块 · {MODULE_LABELS[current]}
      </div>

      <ModuleTitleField module={current} block={block} onSave={onSaveTitle} />

      {/*
       * 已配置内容：读的是同一张 home_block / vod_ids，
       * 所以这里删一部，/home/featured、/home/hot 那些页面立刻同步（都读同一行）。
       */}
      <div className="flex flex-col gap-1 pb-2">
        <div className="flex items-baseline gap-2">
          <span className="text-mini font-semibold text-fg2">已配置</span>
          <span className="font-mono text-kicker text-fg3">{configuredVods.length}</span>
          <span className="ml-auto text-kicker text-fg3">删除即时同步到配置页</span>
        </div>
        {configuredVods.length === 0 ? (
          <p className="text-kicker text-fg3">这个模块还没有配置影片</p>
        ) : (
          <div className="flex max-h-40 flex-col gap-0.5 overflow-auto">
            {configuredVods.map((v, i) => (
              <div key={`${v.id}-${i}`} className="flex items-center gap-2 rounded-control px-1 py-1 hover:bg-tile2">
                <span className="w-4 shrink-0 text-center font-mono text-kicker text-fg3">{i + 1}</span>
                <span className="min-w-0 flex-1 truncate text-mini text-fg">{v.name}</span>
                <span className="shrink-0 font-mono text-kicker text-fg3">#{v.id}</span>
                <button
                  type="button"
                  aria-label={`移除 ${v.name}`}
                  onClick={() => onRemoveVod(v.id)}
                  className="row-act row-act-danger shrink-0 px-1"
                >
                  ×
                </button>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="flex h-7 items-center gap-1.5 rounded-pill bg-tile2 px-2.5 text-mini text-fg3">
        <span aria-hidden>⌕</span>
        <input
          value={keyword}
          onChange={(e) => onKeyword(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') onSearch();
          }}
          placeholder="搜片库，回车搜索"
          aria-label="搜索片库"
          className="min-w-0 flex-1 bg-transparent text-fg outline-none"
        />
      </div>

      <div className="mt-1 flex min-h-0 flex-1 flex-col gap-0.5 overflow-auto">
        {results.length === 0 ? <p className="empty">搜一下片名，回车</p> : null}
        {results.map((v) => (
          <div key={v.id} className="flex items-center gap-2 rounded-control px-1.5 py-1.5 hover:bg-tile2">
            {/* 有封面就显示真图：选片全靠认脸，色块只能告诉运营"这里有个东西" */}
            {v.pic ? (
              <img
                src={v.pic}
                alt=""
                loading="lazy"
                referrerPolicy="no-referrer"
                className="h-8 w-6 shrink-0 rounded-tiny bg-tile2 object-cover"
              />
            ) : (
              <span
                className="h-8 w-6 shrink-0 rounded-tiny"
                style={{ background: `var(--sf-poster-${(v.id % 5) + 1})` }}
                aria-hidden
              />
            )}
            <div className="min-w-0 flex-1">
              <div className="truncate text-mini font-semibold text-fg">{v.name}</div>
              <div className="font-mono text-kicker text-fg3">#{v.id}</div>
            </div>
            <button type="button" className="row-act" onClick={() => onAddVod(v)}>
              加入
            </button>
          </div>
        ))}
      </div>
    </section>
  );
}

/**
 * ModuleTitleField：在「当前模块」里直接改区块标题。
 *
 * 客户端展示的标题来自 `block.title`（留空回落到内置文案），
 * 所以这里改完保存的是同一个字段；轮播 / 快捷入口 / 继续观看 / 专题 / 直播
 * 的标题是客户端写死的，只给出说明，不放输入框骗人。
 */
function ModuleTitleField({
  module,
  block,
  onSave,
}: {
  module: string;
  block?: Row;
  onSave: (slot: string, title: string, subtitle: string) => Promise<void>;
}) {
  const editable = ['featured', 'hot', 'guess', 'blocks'].includes(module);
  const slot = module === 'blocks' ? 'home' : module;
  const [title, setTitle] = useState('');
  const [subtitle, setSubtitle] = useState('');
  const [busy, setBusy] = useState(false);

  // 切模块时把该区块现有的标题填进来
  useEffect(() => {
    setTitle(String(block?.title ?? ''));
    setSubtitle(String(block?.subtitle ?? ''));
  }, [module, block?.id, block?.title, block?.subtitle]);

  if (!editable) {
    return <p className="px-0.5 pb-2 text-kicker text-fg3">这个模块的标题由客户端固定，不在后台配置</p>;
  }

  return (
    <div className="flex flex-col gap-1.5 pb-2">
      {/* 标签列定宽：标题/副标题字数不同也不会把输入框挤得左边缘不齐 */}
      <label className="grid grid-cols-[34px_1fr] items-center gap-1.5 text-kicker text-fg3" htmlFor="library-title">
        标题
        <input
          id="library-title" value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="留空用默认文案"
          className="ctl h-7 w-full text-mini"
        />
      </label>
      <label className="grid grid-cols-[34px_1fr] items-center gap-1.5 text-kicker text-fg3" htmlFor="library-subtitle">
        副标题
        <input
          id="library-subtitle" value={subtitle}
          onChange={(e) => setSubtitle(e.target.value)}
          className="ctl h-7 w-full text-mini"
        />
      </label>
      <button
        type="button"
        className="btn btn-primary btn-sm"
        disabled={busy}
        onClick={() => {
          setBusy(true);
          void onSave(slot, title, subtitle).finally(() => setBusy(false));
        }}
      >
        {busy ? '保存中…' : '保存标题'}
      </button>
    </div>
  );
}
