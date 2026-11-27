import { useEffect, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { Switch } from '@/components/ui/Switch';
import { Select } from '@/components/ui/Select';
import { VodPicker } from '@/components/ui/VodPicker';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { TrailerAssetTable } from './TrailerAssetTable';

/**
 * 新片预告：板块专属配置 + 每部片的透明主视觉。
 *
 * 两种展示模式决定 Web 首页怎么画这一块：
 * - plain（不透明展映）：使用片库自带剧照/海报，以「影院特映台」视觉呈现
 *   （全幅模糊氛围底幕 + 左侧视频 + 右侧影片档案与胶片选片条）。
 * - matting（透明主视觉）：1:1 复刻参考站透明主视觉布局（无预约按钮），
 *   人物/主视觉从背景中浮出，依赖下方每部片上传的透明 PNG cutout。
 *
 * 上传的图必须是透明 PNG：服务端按 PNG 重新编码（带 alpha），长边压到 1600，
 * 有损格式会把 alpha 边缘压脏，所以这里不转 WebP/JPEG。
 */
type Mode = 'plain' | 'matting';

type Config = {
  mode: Mode;
  provider: string;
  access_key: string;
  has_secret: boolean;
  endpoint: string;
  type_ids: number[];
};

type Asset = {
  vod_id: number;
  vod_name: string;
  vod_year: string;
  type_name: string;
  backdrop: string;
  cutout: string;
  /** 是否已加入「上首页清单」；只有清单里的片会出现在首页。 */
  picked: boolean;
  sort: number;
};

const EMPTY_CONFIG: Config = {
  mode: 'plain',
  provider: '',
  access_key: '',
  has_secret: false,
  endpoint: '',
  type_ids: [],
};
const EMPTY_ASSETS: Asset[] = [];

function sortAssets(list: Asset[]): Asset[] {
  // 已上首页的排前面（按 sort），其余按片名：运营一眼看到的就是首页顺序
  return [...list].sort((a, b) => {
    if (a.picked !== b.picked) return a.picked ? -1 : 1;
    if (a.picked && a.sort !== b.sort) return a.sort - b.sort;
    return a.vod_name.localeCompare(b.vod_name, 'zh');
  });
}

/** 服务商列表刻意留一个空值：先不接 API，只支持人工上传透明图。 */
const PROVIDERS = [
  { value: '', label: '暂不接入（仅人工上传）' },
  { value: 'aliyun', label: '阿里云视觉智能（待接入）' },
  { value: 'photoroom', label: 'PhotoRoom（待接入）' },
  { value: 'volcengine', label: '火山引擎（待接入）' },
  { value: 'rembg', label: '自建 rembg（待接入）' },
];

export function TrailerPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  useAuthGuard(authed);
  const toast = useToast();
  const [config, setConfig] = useState<Config>(EMPTY_CONFIG);
  const [secret, setSecret] = useState('');
  const [busy, setBusy] = useState(false);
  const uploading = useRef<number>(0);
  /** 选片弹层与"待上传的片子"：选完片才弹文件框，避免传完不知道绑给谁。 */
  const [pickerOpen, setPickerOpen] = useState(false);
  const [pendingVod, setPendingVod] = useState<{ vod_id: number; vod_name: string } | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const configQuery = useQuery({
    queryKey: ['trailer', 'config'],
    queryFn: () => api.get<Config>('trailer/config'),
    enabled: authed,
  });

  const assetsQuery = useQuery({
    queryKey: ['trailer', 'assets'],
    queryFn: async () => sortAssets((await api.get<{ list: Asset[] }>('trailer/assets')).list ?? EMPTY_ASSETS),
    enabled: authed,
  });

  const seededConfig = useRef(false);
  useEffect(() => {
    if (!configQuery.data) return;
    if (!seededConfig.current) {
      seededConfig.current = true;
      setConfig(configQuery.data);
    }
  }, [configQuery.data]);

  useEffect(() => {
    const err = configQuery.error ?? assetsQuery.error;
    if (!err) return;
    if (err instanceof AuthError) {
      setAuthed(false);
      return;
    }
    toast.error(errorText(err, '读取预告配置失败'));
  }, [configQuery.error, assetsQuery.error, toast]);

  const assets = assetsQuery.data ?? EMPTY_ASSETS;
  const loading = assetsQuery.isLoading;
  const load = () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ['trailer', 'assets'] }),
    queryClient.invalidateQueries({ queryKey: ['compose'] }),
  ]);

  async function save() {
    setBusy(true);
    try {
      const next = await api.post<Config>('trailer/config', {
        mode: config.mode,
        provider: config.provider,
        access_key: config.access_key,
        secret,
        endpoint: config.endpoint,
      });
      setConfig(next);
      queryClient.setQueryData(['trailer', 'config'], next);
      void queryClient.invalidateQueries({ queryKey: ['compose'] });
      setSecret('');
      toast.success('已保存');
    } catch (err) {
      toast.error(errorText(err, '保存失败'));
    } finally {
      setBusy(false);
    }
  }

  /** 上传透明 PNG 并绑定到某一部片。 */
  async function upload(vodId: number, file: File) {
    uploading.current = vodId;
    try {
      const form = new FormData();
      form.append('file', file);
      const up = await api.upload<{ url: string; width: string; height: string }>('upload', form);
      await api.post('trailer/cutout', {
        vod_id: vodId,
        url: up.url,
        width: Number(up.width) || 0,
        height: Number(up.height) || 0,
      });
      await load();
      toast.success('已绑定透明主视觉');
    } catch (err) {
      toast.error(errorText(err, '上传失败'));
    } finally {
      uploading.current = 0;
    }
  }

  async function clearCutout(vodId: number) {
    try {
      await api.post('trailer/cutout', { vod_id: vodId, clear: true });
      queryClient.setQueryData<Asset[]>(
        ['trailer', 'assets'],
        (prev) => (prev ?? EMPTY_ASSETS).map((a) => (a.vod_id === vodId ? { ...a, cutout: '' } : a)),
      );
      void queryClient.invalidateQueries({ queryKey: ['compose'] });
      toast.success('已清除');
    } catch (err) {
      toast.error(errorText(err, '清除失败'));
    }
  }


  /** 已上首页的片，顺序就是首页顺序。 */
  const pickedRows = assets.filter((a) => a.picked);

  /** 上/下首页，或拖不动时直接改序号：都落到同一个接口。 */
  async function setPicked(vodID: number, picked: boolean) {
    try {
      await api.post('trailer/pick', { vod_id: vodID, picked });
      await load();
    } catch (err) {
      toast.error(errorText(err, '更新展示状态失败'));
    }
  }

  /** 按给定 id 顺序保存排序；ids 是"首页最终顺序"。 */
  async function persistOrder(ids: number[]) {
    try {
      await api.post('trailer/reorder', { ids });
      await load();
    } catch (err) {
      toast.error(errorText(err, '保存顺序失败'));
    }
  }

  /** 上移/下移一格。 */
  function move(vodID: number, delta: number) {
    const ids = pickedRows.map((a) => a.vod_id);
    const from = ids.indexOf(vodID);
    const to = from + delta;
    if (from < 0 || to < 0 || to >= ids.length) return;
    const next = [...ids];
    next.splice(from, 1);
    next.splice(to, 0, vodID);
    void persistOrder(next);
  }

  /** 直接指定第几：把这一条插到目标位置，其余顺延。 */
  function setPosition(vodID: number, position: number) {
    const ids = pickedRows.map((a) => a.vod_id);
    const from = ids.indexOf(vodID);
    if (from < 0) return;
    const to = Math.min(Math.max(position, 1), ids.length) - 1;
    if (to === from) return;
    const next = [...ids];
    next.splice(from, 1);
    next.splice(to, 0, vodID);
    void persistOrder(next);
  }
  return (
    // 与版本页/推送页同一套骨架：左侧列表 + 分隔条 + 右侧表单，
    // 直接返回两个 pane 会因为没有 flex/grid 父级而上下堆叠、各自出滚动条。
    <div className="workbench with-list">
      <section className="pane">
        <div className="pane-head">
          <h3 className="text-sm font-semibold text-fg">
            预告片（分类 {config.type_ids.join('、') || '未配置'}）
          </h3>
          <span className="text-micro text-fg3">共 {assets.length} 部</span>
          <div className="ml-auto flex items-center gap-2">
            {/* 选片上传：不依赖"预告分类里有没有片"，空列表时也能给任意一部配透明图 */}
            <button
              type="button"
              className="btn btn-sm btn-primary"
              disabled={config.mode !== 'matting'}
              title={config.mode === 'matting' ? '选一部片并上传透明 PNG' : '切换到「透明主视觉」后可上传'}
              onClick={() => setPickerOpen(true)}
            >
              选片上传
            </button>
            <input
              ref={fileRef}
              type="file"
              accept="image/png"
              className="hidden"
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = '';
                if (file && pendingVod) void upload(pendingVod.vod_id, file);
              }}
            />
          </div>
        </div>
        <div className="pane-body">
          <TrailerAssetTable
            assets={assets}
            loading={loading}
            mattingOn={config.mode === 'matting'}
            onToggle={(id, on) => void setPicked(id, on)}
            onMove={move}
            onPosition={setPosition}
            onUpload={(id, file) => void upload(id, file)}
            onClear={(id) => void clearCutout(id)}
          />
        </div>
        <div className="pane-foot">
          <span className="text-micro text-fg3">
            只接受透明 PNG：服务端按 PNG 重编码并压到长边 1600，保留 alpha 通道（支持人物主体抠图或 1750×650 全幅透明主视觉）
          </span>
        </div>
      </section>

      <SplitHandle target="list" />

      <section className="pane">
        <div className="pane-head">
          <h3 className="text-sm font-semibold text-fg">展示与抠图服务</h3>
          <span className={config.mode === 'matting' ? 'badge badge-ok' : 'badge'}>
            {config.mode === 'matting' ? '透明主视觉' : '不透明展映'}
          </span>
        </div>
        <div className="pane-body">
          <div className="grid gap-3 p-4">
            <Field
              label="展示模式"
              hint="开启=透明主视觉模式（1:1 复刻参考站预告舞台，需上传透明 PNG）；关闭=不透明展映模式（全幅剧照融幕剧场：左视频 + 右剧照消融背景、片名简介与横版缩略条）"
            >
              <div className="flex items-center gap-3">
                <Switch
                  checked={config.mode === 'matting'}
                  onChange={(on) => setConfig({ ...config, mode: on ? 'matting' : 'plain' })}
                  label="透明主视觉模式"
                />
                <span className="text-mini text-fg2">
                  {config.mode === 'matting' ? '透明主视觉模式（需上传透明图）' : '不透明展映模式（全幅剧照融幕剧场）'}
                </span>
              </div>
            </Field>

            {/* 关闭抠图后，下面整组是"暂时用不上的配置"：灰置但不隐藏，
                运营能看见它们存在，也不会误点保存出一份没用的密钥。 */}
            <div className={config.mode === 'matting' ? 'grid gap-3' : 'grid gap-3 opacity-40'}>
              <Field
                label="抠图服务商"
                hint={
                  config.mode === 'matting'
                    ? '先留空：当前只支持人工上传透明图，接入 API 后再选'
                    : '开启抠图展示后才可配置'
                }
              >
                <div className={config.mode === 'matting' ? '' : 'pointer-events-none'}>
                  <Select
                    value={config.provider}
                    options={PROVIDERS}
                    onChange={(v) => setConfig({ ...config, provider: v })}
                    ariaLabel="抠图服务商"
                  />
                </div>
              </Field>

              <Field label="AccessKey" hint="服务商侧的应用标识；密钥只回显是否已配置">
                <input
                  className="ctl"
                  disabled={config.mode !== 'matting'}
                  value={config.access_key}
                  onChange={(e) => setConfig({ ...config, access_key: e.target.value })}
                />
              </Field>

              <Field
                label="Secret"
                hint={config.has_secret ? '已配置：留空表示不修改' : '尚未配置'}
              >
                <input
                  className="ctl"
                  type="password"
                  disabled={config.mode !== 'matting'}
                  placeholder={config.has_secret ? '••••••••' : ''}
                  value={secret}
                  onChange={(e) => setSecret(e.target.value)}
                />
              </Field>

              {/* 接口地址同属"只服务抠图"的配置：放进同一组灰置，
                  否则前者变灰、它独自亮着，看起来像漏改 */}
              <Field label="接口地址" hint="留空用服务商默认区域地址">
                <input
                  className="ctl"
                  disabled={config.mode !== 'matting'}
                  value={config.endpoint}
                  onChange={(e) => setConfig({ ...config, endpoint: e.target.value })}
                />
              </Field>
            </div>

            <div>
              <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>
                {busy ? '保存中…' : '保存配置'}
              </button>
            </div>
          </div>
        </div>
        <div className="pane-foot">
          <span className="text-micro text-fg3">
            {'Web 首页 GET v1.main/trailer 会拿到 {mode, cutouts: {vod_id: url}}，前端按 id 覆盖到列表上'}
          </span>
        </div>
      </section>

      <VodPicker
        open={pickerOpen}
        onClose={() => setPickerOpen(false)}
        picked={assets.map((a) => a.vod_id)}
        onPick={(vod) => {
          setPickerOpen(false);
          setPendingVod({ vod_id: vod.vod_id, vod_name: vod.vod_name });
          // 选完片立刻弹文件框：这一步不弹，运营会以为"选完就传好了"
          fileRef.current?.click();
        }}
      />
    </div>
  );
}

/** 表单一行：标题 + 提示 + 控件。与版本页保持同一套排版。 */
function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <div className="grid gap-1">
      <span className="text-mini text-fg2">{label}</span>
      {children}
      {hint ? <span className="text-micro text-fg3">{hint}</span> : null}
    </div>
  );
}
