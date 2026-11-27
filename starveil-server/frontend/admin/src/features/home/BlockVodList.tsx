/**
 * 栏目内影片列表：封面可点换图、可拖排、可移除。
 *
 * 从 BlocksPage 拆出来是因为那个文件已经贴着 450 行上限，而这块是完整的
 * 一张表 + 两个写接口，职责独立。
 *
 * 取图规则与全站一致：`layout` 是横排（land/hori/wide）就走横图，其余走竖图。
 * 点封面直接开全局的 MediaPicker，选中即写回影片本身。
 */
import { useCallback, useMemo, useState } from 'react';
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { DataTable } from '@/components/ui/DataTable';
import { MediaPicker } from '@/components/ui/MediaPicker';
import { Tooltip } from '@/components/ui/Tooltip';
import { coverOf, type CardShape } from './compose/model';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';

type BlockRef = {
  id: number;
  title: string;
  subtitle: string;
  layout: string;
  slot: string;
  category_id: number;
  sort: number;
  status: string;
  vod_ids: number[] | null;
};

type PickVod = { vod_id: number; vod_name: string; vod_pic?: string; vod_pic_slide?: string };
type Row = Record<string, unknown>;

const EMPTY_IDS: number[] = [];
const EMPTY_VODS: Record<number, PickVod> = {};

export function BlockVodList({
  block,
  onChanged,
  onError,
  onNotice,
}: {
  block: BlockRef;
  /** 写成功后把新的 id 顺序交出去：外层据此刷新列表并同步右栏表单草稿。 */
  onChanged: (ids: number[]) => void;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}) {
  const queryClient = useQueryClient();
  const ids = useMemo(() => block.vod_ids ?? EMPTY_IDS, [block.vod_ids]);
  const idsKey = ids.join(',');
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState<{ vodID: number; field: 'poster' | 'backdrop' } | null>(null);

  const vodsQuery = useQuery({
    queryKey: ['vods', 'by-ids', idsKey],
    queryFn: async () => {
      const res = await api.get<{ list: PickVod[] }>(`vods?ids=${idsKey}&limit=60`);
      const map: Record<number, PickVod> = {};
      for (const v of res.list ?? []) map[v.vod_id] = v;
      return map;
    },
    enabled: ids.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });
  const vods = ids.length > 0 ? (vodsQuery.data ?? EMPTY_VODS) : EMPTY_VODS;

  const saveIDs = useCallback(
    async (next: number[], note: string) => {
      setBusy(true);
      try {
        await api.post<{ id: number }>('home/blocks', { ...block, vod_ids: next });
        onNotice(note);
        // 把新的 id 顺序交出去：右栏表单是独立草稿，不跟着同步会在下次保存时把它覆盖掉
        onChanged(next);
      } catch (err) {
        onError(errorText(err, '更新影片列表失败'));
      } finally {
        setBusy(false);
      }
    },
    [block, onChanged, onError, onNotice],
  );

  async function saveCover(url: string) {
    const target = editing;
    setEditing(null);
    const value = url.trim();
    if (!target || !value) return;
    try {
      await api.post('vods/update', target.field === 'backdrop'
        ? { id: target.vodID, backdrop: value }
        : { id: target.vodID, poster: value });
      const patch = target.field === 'backdrop' ? { vod_pic_slide: value } : { vod_pic: value };
      queryClient.setQueriesData<Record<number, PickVod>>({ queryKey: ['vods', 'by-ids'] }, (prev) => {
        const cur = prev?.[target.vodID];
        if (!prev || !cur) return prev;
        return { ...prev, [target.vodID]: { ...cur, ...patch } };
      });
      void queryClient.invalidateQueries({ queryKey: ['resource', 'vods'] });
      void queryClient.invalidateQueries({ queryKey: ['compose'] });
      onNotice('封面已更新');
    } catch (err) {
      onError(errorText(err, '换封面失败，请重试'));
    }
  }

  function move(vodID: number, delta: number) {
    const next = [...ids];
    const from = next.indexOf(vodID);
    const to = from + delta;
    if (from < 0 || to < 0 || to >= next.length) return;
    next.splice(to, 0, ...next.splice(from, 1));
    void saveIDs(next, `已${delta < 0 ? '上移' : '下移'}影片 #${vodID}`);
  }

  const rows: Row[] = ids.map((id, i) => {
    const vod = vods[id];
    return {
      id: String(id),
      vod_id: id,
      name: vod?.vod_name || `#${id}`,
      web_cover: vod ? coverOf(vod, 'landscape') : '',
      app_cover: vod ? coverOf(vod, 'portrait') : '',
      order: i + 1,
    };
  });

  if (ids.length === 0) {
    return <p className="empty">这个栏目还没有影片，用上面的「加片」或「选片」添加</p>;
  }

  return (
    <>
      <DataTable
        idKey="id"
        rows={rows}
        empty="这个栏目还没有影片"
        columns={[
          { key: 'vod_id', label: '影片ID', width: 'w-20', numeric: true },
          { key: 'name', label: '片名', strong: true },
          {
            key: 'web_cover',
            label: 'Web 封面（横）',
            width: 'w-24',
            sortable: false,
            labelNode: (
              <Tooltip text="Web 端是横卡：取横版海报（backdrop/vod_pic_slide），缺横图时退回竖图。点击可换横图">
                Web 封面（横）
              </Tooltip>
            ),
            render: (row: Row) => (
              <button
                type="button"
                title="点击更换 Web 横版封面"
                onClick={() => setEditing({
                  vodID: Number(row.vod_id),
                  field: 'backdrop',
                })}
                className="block cursor-pointer"
              >
                <MiniCover src={String(row.web_cover ?? '')} shape="landscape" />
              </button>
            ),
          },
          {
            key: 'app_cover',
            label: 'App 封面（竖）',
            width: 'w-20',
            sortable: false,
            labelNode: (
              <Tooltip text="App 端是竖卡：取竖版海报（poster/vod_pic）。点击可换竖图">
                App 封面（竖）
              </Tooltip>
            ),
            render: (row: Row) => (
              <button
                type="button"
                title="点击更换 App 竖版封面"
                onClick={() => setEditing({
                  vodID: Number(row.vod_id),
                  field: 'poster',
                })}
                className="block cursor-pointer"
              >
                <MiniCover src={String(row.app_cover ?? '')} shape="portrait" />
              </button>
            ),
          },
          { key: 'order', label: '排序', width: 'w-14', numeric: true },
        ]}
        actions={(row) => {
          const vodID = Number(row.vod_id);
          const index = ids.indexOf(vodID);
          return (
            <>
              <button type="button" className="row-act" disabled={busy || index <= 0} onClick={() => move(vodID, -1)}>上移</button>
              <button type="button" className="row-act" disabled={busy || index >= ids.length - 1} onClick={() => move(vodID, 1)}>下移</button>
              <button
                type="button"
                className="row-act row-act-danger"
                disabled={busy}
                onClick={() => void saveIDs(ids.filter((id) => id !== vodID), `已移除影片 #${vodID}`)}
              >
                移除
              </button>
            </>
          );
        }}
      />

      <MediaPicker
        open={editing !== null}
        onClose={() => setEditing(null)}
        onPick={(url) => void saveCover(url)}
      />
    </>
  );
}

/** 列表里的小封面：横卡 16:9、竖卡 3:4。缺图给「空」。 */
function MiniCover({ src, shape }: { src: string; shape: CardShape }) {
  // 两种形态统一 36px 高：竖卡若用 48px，同一行里横竖两个框会一高一低，
  // 行高也被竖卡撑大，看起来像没对齐。宽度按各自比例给（16:9 / 3:4）。
  const size = shape === 'landscape' ? 'h-9 w-16' : 'h-9 w-7';
  if (!src) {
    return <span className={`block ${size} rounded-card bg-tile text-center text-kicker leading-9 text-fg3`}>空</span>;
  }
  return <img src={src} alt="" className={`block ${size} rounded-card object-cover`} />;
}
