import { DataTable } from '@/components/ui/DataTable';

/**
 * 预告片列表（左栏）。
 *
 * 从 TrailerPage 拆出来：那一页同时管「列表交互」与「展示配置表单」两件互不相干的事，
 * 拆前已经 500 行。这里只认数据与回调，不碰接口——勾选、排序、上传都由页面注入，
 * 这样列表本身没有状态，重拉数据时不会自己抖。
 */
export type TrailerAssetRow = {
  vod_id: number;
  vod_name: string;
  vod_year: string;
  type_name: string;
  backdrop: string;
  cutout: string;
  picked: boolean;
  sort: number;
};

export type TrailerAssetTableProps = {
  assets: TrailerAssetRow[];
  /** 首次加载（没有任何数据）时为 true，之后的重拉保持 false，避免表格闪「加载中」 */
  loading: boolean;
  /** 抠图模式未开启时，上传入口置灰：透明图存了也不会被用到 */
  mattingOn: boolean;
  onToggle: (vodID: number, picked: boolean) => void;
  onMove: (vodID: number, delta: number) => void;
  onPosition: (vodID: number, position: number) => void;
  onUpload: (vodID: number, file: File) => void;
  onClear: (vodID: number) => void;
};

export function TrailerAssetTable({
  assets,
  loading,
  mattingOn,
  onToggle,
  onMove,
  onPosition,
  onUpload,
  onClear,
}: TrailerAssetTableProps) {
  // 上首页的片按 sort 排好；序号列显示的就是它在这份清单里的位置
  const pickedRows = assets.filter((a) => a.picked);
  const positionOf = (vodID: number) => pickedRows.findIndex((p) => p.vod_id === vodID) + 1;

  return (
    /*
     * 用共享 DataTable，而不是手写 <table>：它的表头与表体是分离的两块，
     * 表头右侧留了滚动条宽度的 gutter（tbl-split），滚动条冒出来时不会压到
     * 「操作」表头上，也不会把列宽挤歪。版本页、资源页都是这一套。
     */
    <DataTable
      idKey="vod_id"
      caption="预告片"
      rows={assets}
      /*
       * 首屏不显示任何占位文案：DataTable 的 `loading` 会渲染一行「加载中…」，
       * 首屏这一次必然出现再被替换，看起来就是闪一下。这里让它渲染一个空单元格
       * （`empty` 传空串）——表头与行高都已经在那儿，数据到了只换行内容。
       */
      loading={false}
      empty={loading ? '' : '还没有影片：点右上角「选片上传」，选任意一部片传透明 PNG 即可'}
      columns={[
        {
          key: 'picked',
          label: '首页',
          width: 'w-14',
          sortable: false,
          render: (a) => (
            <input
              type="checkbox"
              aria-label={`首页展示 ${a.vod_name}`}
              checked={a.picked}
              onChange={(e) => onToggle(a.vod_id, e.target.checked)}
            />
          ),
        },
        {
          key: 'sort',
          label: '序号',
          width: 'w-16',
          sortable: false,
          render: (a) =>
            a.picked ? (
              <input
                className="ctl w-12 text-center"
                inputMode="numeric"
                defaultValue={String(positionOf(a.vod_id))}
                key={`${a.vod_id}-${a.sort}`}
                aria-label={`${a.vod_name} 的展示顺序`}
                onBlur={(e) => {
                  const pos = Number(e.target.value);
                  if (Number.isFinite(pos) && pos > 0) onPosition(a.vod_id, pos);
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') (e.target as HTMLInputElement).blur();
                }}
              />
            ) : (
              <span className="text-fg3">—</span>
            ),
        },
        { key: 'vod_name', label: '影片', strong: true },
        { key: 'vod_year', label: '年份', width: 'w-16', numeric: true },
        {
          key: 'cutout',
          label: '透明主视觉',
          sortable: false,
          render: (a) =>
            a.cutout ? (
              <span className="badge badge-ok">已上传</span>
            ) : (
              <span className="badge">未上传</span>
            ),
        },
      ]}
      actions={(a) => (
        <div className="inline-flex items-center gap-1">
          {a.picked ? (
            <>
              <button
                type="button"
                className="rounded-chip px-1.5 py-1 text-mini text-fg2 hover:bg-tile2"
                aria-label={`${a.vod_name} 上移`}
                onClick={() => onMove(a.vod_id, -1)}
              >
                ↑
              </button>
              <button
                type="button"
                className="rounded-chip px-1.5 py-1 text-mini text-fg2 hover:bg-tile2"
                aria-label={`${a.vod_name} 下移`}
                onClick={() => onMove(a.vod_id, 1)}
              >
                ↓
              </button>
            </>
          ) : null}
          <label
            htmlFor={`trailer-upload-${a.vod_id}`}
            title={mattingOn ? '上传透明 PNG' : '切换到「透明主视觉」后可上传'}
            className={`rounded-chip px-2 py-1 text-mini ${
              mattingOn ? 'cursor-pointer hover:bg-tile2' : 'pointer-events-none opacity-40'
            }`}
          >
            上传
            <input
              id={`trailer-upload-${a.vod_id}`}
              type="file"
              accept="image/png"
              disabled={!mattingOn}
              className="hidden"
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = '';
                if (file) onUpload(a.vod_id, file);
              }}
            />
          </label>
          {a.cutout ? (
            <button
              type="button"
              className="btn-danger rounded-chip px-2 py-1 text-mini"
              onClick={() => onClear(a.vod_id)}
            >
              清除
            </button>
          ) : null}
        </div>
      )}
    />
  );
}
