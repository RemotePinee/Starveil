import { useCallback, useEffect, useRef, useState } from 'react';
import { MagnifyingGlass } from '@phosphor-icons/react';
import { useToast } from '@/components/ui/Toast';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';

/**
 * 「搜片 → 立即补」：顶部一个搜索框，结果用浮层展开，不占页面高度。
 *
 * 三个设计决定：
 *  - 结果做成浮层而不是平铺：搜索是临时动作，铺开会把下面的配置和日志往下顶，
 *    搜完还得滚回去；
 *  - 浮层内部自己分页：后端 vods 接口没有 page 参数（只有 limit，上限 50），
 *    所以一次取 50 条、前端每页 8 条，翻页不重新请求；
 *  - 手动补不写 backdrop_state：失败不该把片子从待补队列里踢出去。
 */

type Vod = {
  vod_id: number;
  vod_name: string;
  vod_year?: string;
  vod_pic?: string;
  vod_pic_slide?: string;
};

type OneResult = { hit: boolean; url?: string; tmdb?: string; title?: string; why?: string };

const PAGE_SIZE = 8;
const FETCH_LIMIT = 50;

export function SearchFixPanel({ onDone }: { onDone: () => void }) {
  const toast = useToast();
  const boxRef = useRef<HTMLDivElement>(null);
  const [wd, setWd] = useState('');
  const [rows, setRows] = useState<Vod[]>([]);
  const [page, setPage] = useState(0);
  const [open, setOpen] = useState(false);
  const [busyID, setBusyID] = useState(0);
  const [loading, setLoading] = useState(false);
  const [searched, setSearched] = useState(false);
  /*
   * 人工点名：自动匹配靠"片名+年份完全相等"，采集站片名带季数/年份（打歌2026、
   * 密室大逃脱第八季）时基本命中不了。这里让运营把 TMDB 页面链接粘进来，
   * 后端按链接里的 id 直接取横图，绕开匹配规则。
   */
  const [linkFor, setLinkFor] = useState(0);
  const [linkText, setLinkText] = useState('');

  // 点浮层外部收起；Esc 也收。搜索框失焦但还在点分页时不该关，所以绑在容器上。
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  const search = useCallback(async () => {
    const q = wd.trim();
    if (!q) return;
    setLoading(true);
    try {
      const res = await api.get<{ list: Vod[] }>(`vods?wd=${encodeURIComponent(q)}&limit=${FETCH_LIMIT}`);
      setRows(res.list ?? []);
      setPage(0);
      setSearched(true);
      setOpen(true);
    } catch (err) {
      toast.error(errorText(err, '搜索失败'));
    } finally {
      setLoading(false);
    }
  }, [wd, toast]);

  async function fixOne(id: number) {
    setBusyID(id);
    try {
      const res = await api.post<OneResult>('backdrop/one', { vod_id: id });
      if (res.hit) {
        toast.success(`已补：${res.title ?? ''} ${res.tmdb ?? ''}`);
        onDone();
      } else {
        toast.info(res.why || '没有匹配到');
      }
    } catch (err) {
      toast.error(errorText(err, '补图失败'));
    } finally {
      setBusyID(0);
    }
  }

  /**
   * 按 TMDB 链接补一条。
   *
   * 自动匹配失败时用：运营在 TMDB 搜到目标页，把地址栏链接粘进来，
   * 后端从链接里取 movie/tv + id 直接拉横图，不再过片名与年份的校验。
   */
  async function fixByLink(id: number) {
    const ref = linkText.trim();
    if (!ref) {
      toast.info('先粘贴 TMDB 页面链接');
      return;
    }
    setBusyID(id);
    try {
      const res = await api.post<OneResult>('backdrop/one', { vod_id: id, tmdb: ref });
      if (res.hit) {
        toast.success(`已按链接补：${res.title ?? ''} ${res.tmdb ?? ''}`);
        setLinkFor(0);
        setLinkText('');
        onDone();
      } else {
        toast.info(res.why || '这个条目没有横图');
      }
    } catch (err) {
      toast.error(errorText(err, '按链接补图失败'));
    } finally {
      setBusyID(0);
    }
  }

  const pages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE));
  const view = rows.slice(page * PAGE_SIZE, page * PAGE_SIZE + PAGE_SIZE);

  return (
    <div ref={boxRef} className="relative flex min-w-0 flex-1 items-center gap-2">
      <div className="relative flex min-w-0 flex-1 items-center">
        <MagnifyingGlass className="pointer-events-none absolute left-3 size-4 text-fg3" aria-hidden />
        {/* !pl-9 是必要的：.ctl 里写死了 padding，普通 pl-9 会被它压掉，图标就和文字叠在一起 */}
        <input
          className="ctl !pl-9"
          placeholder="搜片名，对单条立即补"
          value={wd}
          onChange={(e) => {
            const next = e.target.value;
            setWd(next);
            // 清空输入就收起面板：留着上一次的结果，看着像"搜到了这些"的假象
            if (!next.trim()) {
              setOpen(false);
              setRows([]);
              setSearched(false);
            }
          }}
          onFocus={() => searched && setOpen(true)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') void search();
          }}
        />
      </div>
      <button
        type="button"
        className={`btn btn-ghost shrink-0 ${loading ? 'opacity-50' : ''}`}
        disabled={loading || !wd.trim()}
        onClick={() => void search()}
      >
        {/* 文案保持「搜索」不变：换成「搜索中…」会把按钮撑宽，挤压旁边整行的布局 */}
        搜索
      </button>

      {open ? (
        <div className="absolute top-full right-0 left-0 z-30 mt-2 overflow-hidden rounded-tile border border-soft bg-tile shadow-pop">
          {view.length === 0 ? (
            <p className="px-3 py-4 text-kicker text-fg3">没有搜到影片。</p>
          ) : (
            <>
              {view.map((v) => (
                <div key={v.vod_id} className="border-b border-soft/60 last:border-b-0">
                <div className="flex items-center gap-2 px-3 py-2">
                  {/* id 与片名同字号同层高：kicker 是 10px、xs 是 12px，混用会看出基线错位 */}
                  <span className="w-9 shrink-0 font-mono text-xs leading-4 tabular-nums text-fg3">{v.vod_id}</span>
                  <span className="min-w-0 flex-1 truncate text-xs leading-4 text-fg">{v.vod_name}</span>
                  <span className="shrink-0 font-mono text-kicker text-fg3">{v.vod_year || '—'}</span>
                  <span className={`shrink-0 text-kicker ${v.vod_pic_slide ? 'text-fg3' : 'text-tomato'}`}>
                    {v.vod_pic_slide ? '有横图' : '无横图'}
                  </span>
                  <button
                    type="button"
                    className="row-act shrink-0"
                    title="自动匹配不到时，去 TMDB 找到该片页面，把链接粘进来"
                    onClick={() => {
                      setLinkFor(linkFor === v.vod_id ? 0 : v.vod_id);
                      setLinkText('');
                    }}
                  >
                    {linkFor === v.vod_id ? '收起' : '按链接'}
                  </button>
                  <button
                    type="button"
                    className="row-act shrink-0"
                    disabled={busyID === v.vod_id}
                    onClick={() => void fixOne(v.vod_id)}
                  >
                    {busyID === v.vod_id ? '补图中…' : '立即补'}
                  </button>
                </div>
                {linkFor === v.vod_id ? (
                  <div className="flex items-center gap-2 pb-2 pl-12 pr-3">
                    <input
                      className="ctl flex-1"
                      placeholder="粘贴 TMDB 链接，如 https://www.themoviedb.org/tv/1399-… 或 tv:1399"
                      value={linkText}
                      onChange={(e) => setLinkText(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter') void fixByLink(v.vod_id);
                      }}
                    />
                    <button
                      type="button"
                      className="btn btn-sm btn-primary shrink-0"
                      disabled={busyID === v.vod_id}
                      onClick={() => void fixByLink(v.vod_id)}
                    >
                      按链接补
                    </button>
                  </div>
                ) : null}
                </div>
              ))}
              <div className="flex items-center gap-2 border-t border-soft px-3 py-2">
                <span className="text-kicker text-fg3">
                  共 {rows.length} 条 · 第 {page + 1}/{pages} 页
                </span>
                <span className="flex-1" />
                <button
                  type="button"
                  className="row-act"
                  disabled={page === 0}
                  onClick={() => setPage((p) => Math.max(0, p - 1))}
                >
                  上一页
                </button>
                <button
                  type="button"
                  className="row-act"
                  disabled={page >= pages - 1}
                  onClick={() => setPage((p) => Math.min(pages - 1, p + 1))}
                >
                  下一页
                </button>
              </div>
            </>
          )}
        </div>
      ) : null}
    </div>
  );
}
