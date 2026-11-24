import { useCallback, useEffect, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { useToast } from '@/components/ui/Toast';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { Switch } from '@/components/ui/Switch';
import { Select } from '@/components/ui/Select';
import { VodPicker } from '@/components/ui/VodPicker';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

/**
 * 新片预告：板块专属配置 + 每部片的透明主视觉。
 *
 * 两种展示模式决定 Web 首页怎么画这一块：
 * - plain（不抠图）：没有透明素材，前端用电影感底纹（整幅剧照 + 渐变压暗），
 *   靠压暗与渐变避免"照片硬边贴在卡片里"。
 * - matting（抠图）：素材是已分离背景的透明 PNG，前端只做边缘羽化，
 *   观感是人物从暗背景里浮出来——这一项依赖下面每部片上传的 cutout。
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
};

const EMPTY_CONFIG: Config = {
  mode: 'plain',
  provider: '',
  access_key: '',
  has_secret: false,
  endpoint: '',
  type_ids: [],
};

/** 服务商列表刻意留一个空值：先不接 API，只支持人工上传透明图。 */
const PROVIDERS = [
  { value: '', label: '暂不接入（仅人工上传）' },
  { value: 'aliyun', label: '阿里云视觉智能（待接入）' },
  { value: 'photoroom', label: 'PhotoRoom（待接入）' },
  { value: 'volcengine', label: '火山引擎（待接入）' },
  { value: 'rembg', label: '自建 rembg（待接入）' },
];

export function TrailerPage() {
  const [authed, setAuthed] = useState(true);
  useAuthGuard(authed);
  const toast = useToast();
  const [config, setConfig] = useState<Config>(EMPTY_CONFIG);
  const [secret, setSecret] = useState('');
  const [assets, setAssets] = useState<Asset[]>([]);
  const [busy, setBusy] = useState(false);
  const uploading = useRef<number>(0);
  /** 选片弹层与"待上传的片子"：选完片才弹文件框，避免传完不知道绑给谁。 */
  const [pickerOpen, setPickerOpen] = useState(false);
  const [pendingVod, setPendingVod] = useState<{ vod_id: number; vod_name: string } | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const load = useCallback(async () => {
    const [cfg, list] = await Promise.all([
      api.get<Config>('trailer/config'),
      api.get<{ list: Asset[] }>('trailer/assets'),
    ]);
    setConfig(cfg);
    setAssets(list.list ?? []);
  }, []);

  useEffect(() => {
    if (!authed) return;
    void load().catch((err) => {
      if (err instanceof AuthError) {
        setAuthed(false);
        return;
      }
      toast.error(errorText(err, '读取预告配置失败'));
    });
  }, [authed, load, toast]);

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
      // 选片上传的片子可能还不在列表里：整页重拉一次，
      // 只改本地 state 会让"刚传的那条"凭空消失。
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
      setAssets((prev) => prev.map((a) => (a.vod_id === vodId ? { ...a, cutout: '' } : a)));
      toast.success('已清除');
    } catch (err) {
      toast.error(errorText(err, '清除失败'));
    }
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
              title={config.mode === 'matting' ? '选一部片并上传透明 PNG' : '先开启「抠图展示」'}
              onClick={() => setPickerOpen(true)}
            >
              选片上传
            </button>
            <input
              ref={fileRef}
              type="file"
              accept="image/png,image/webp"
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
          <table className="tbl">
            <thead>
              <tr>
                <th>影片</th>
                <th>年份</th>
                <th>透明主视觉</th>
                <th className="w-40">操作</th>
              </tr>
            </thead>
            <tbody>
              {assets.map((a) => (
                <tr key={a.vod_id}>
                  <td className="max-w-52 truncate" title={a.vod_name}>
                    {a.vod_name}
                  </td>
                  <td className="text-fg3">{a.vod_year}</td>
                  <td>
                    {a.cutout ? (
                      <span className="badge badge-ok">已上传</span>
                    ) : (
                      <span className="badge">未上传</span>
                    )}
                  </td>
                  <td>
                    <div className="inline-flex items-center gap-1">
                      <label
                        htmlFor={`trailer-upload-${a.vod_id}`}
                        title={config.mode === 'matting' ? '上传透明 PNG' : '先开启"抠图展示"'}
                        className={`rounded-chip px-2 py-1 text-mini ${
                          config.mode === 'matting'
                            ? 'cursor-pointer hover:bg-tile2'
                            : 'pointer-events-none opacity-40'
                        }`}
                      >
                        上传
                        <input
                          id={`trailer-upload-${a.vod_id}`}
                          type="file"
                          accept="image/png,image/webp"
                          disabled={config.mode !== 'matting'}
                          className="hidden"
                          onChange={(e) => {
                            const file = e.target.files?.[0];
                            e.target.value = '';
                            if (file) void upload(a.vod_id, file);
                          }}
                        />
                      </label>
                      {a.cutout ? (
                        <button
                          type="button"
                          className="btn-danger rounded-chip px-2 py-1 text-mini"
                          onClick={() => void clearCutout(a.vod_id)}
                        >
                          清除
                        </button>
                      ) : null}
                    </div>
                  </td>
                </tr>
              ))}
              {assets.length === 0 ? (
                <tr>
                  <td colSpan={4} className="text-fg3">
                    还没有影片：点右上角「选片上传」，选任意一部片传透明 PNG 即可；
                    想让板块默认列出某个分类，再去「设置 → 过滤分类」填分类 id
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>
        <div className="pane-foot">
          <span className="text-micro text-fg3">
            只接受透明 PNG/WebP：服务端按 PNG 重编码并压到长边 1600，alpha 不会被有损压缩弄脏
          </span>
        </div>
      </section>

      <SplitHandle target="list" />

      <section className="pane">
        <div className="pane-head">
          <h3 className="text-sm font-semibold text-fg">展示与抠图服务</h3>
          {config.mode === 'matting' ? <span className="badge badge-ok">抠图展示</span> : null}
        </div>
        <div className="pane-body">
          <div className="grid gap-3 p-4">
            <Field
              label="抠图展示"
              hint="开启=人物浮在暗底（需要每部片上传透明图）；关闭=整幅剧照 + 渐变压暗"
            >
              <div className="flex items-center gap-3">
                <Switch
                  checked={config.mode === 'matting'}
                  onChange={(on) => setConfig({ ...config, mode: on ? 'matting' : 'plain' })}
                  label="抠图展示"
                />
                <span className="text-mini text-fg2">
                  {config.mode === 'matting' ? '已开启：用透明主视觉' : '已关闭：用整幅剧照'}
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
