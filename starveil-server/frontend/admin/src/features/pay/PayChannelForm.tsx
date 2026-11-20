/**
 * 支付通道表单（右栏）。
 *
 * 从 PayPage 拆出来：那个文件已经贴着 450 行的硬上限，而这块是纯表单、不持有状态
 * （form / busy / 保存回调都由父组件给），拆出来之后两边的改动互不影响。
 *
 * 图标字段用 [ImageField]：输入框可直接粘外链，右侧「选图」打开全局 [MediaPicker]，
 * 走的是同一套 `/admin/api/upload`（服务端会缩到长边 1600、剥 EXIF、PNG 保透明），
 * 不用为渠道图标另做一条上传链路。
 */
import { ImageField } from '@/features/settings/ImageField';
import { Select } from '@/components/ui/Select';
import type { Form } from './pay-form';

const DRIVERS = [{ value: 'epay', label: '易支付（epay）' }];

const METHODS = [
  { value: 'alipay', label: '支付宝' },
  { value: 'wxpay', label: '微信支付' },
];

const STATUS_OPTIONS = [
  { value: 'published', label: '启用' },
  { value: 'offline', label: '停用' },
];

export function PayChannelForm({
  form,
  hasSavedKey,
  busy,
  patch,
  onReset,
  onSave,
}: {
  form: Form;
  /** 库里已存密钥：占位文案据此提示"留空沿用"。 */
  hasSavedKey: boolean;
  busy: boolean;
  patch: (part: Partial<Form>) => void;
  onReset: () => void;
  onSave: () => void;
}) {
  return (
    <section className="pane">
      <div className="pane-head">
        <h3 className="text-sm font-semibold text-fg">
          {form.id === 0 ? '新增通道' : `编辑 #${form.id}`}
        </h3>
        <span className="flex-1" />
        {form.id !== 0 ? (
          <button type="button" className="btn btn-ghost" onClick={onReset}>
            新建
          </button>
        ) : null}
      </div>
      <div className="pane-body">
        <div className="flex flex-col gap-3 p-4">
          <label className="flex flex-col gap-1.5" htmlFor="pay-code">
            <span className="text-xs text-fg3">标识（小写字母 / 数字 / 下划线）</span>
            <input
              className="ctl"
              id="pay-code"
              value={form.code}
              placeholder="epay"
              onChange={(e) => patch({ code: e.target.value })}
            />
          </label>
          <label className="flex flex-col gap-1.5" htmlFor="pay-name">
            <span className="text-xs text-fg3">名称</span>
            <input
              className="ctl"
              id="pay-name"
              value={form.name}
              placeholder="易支付"
              onChange={(e) => patch({ name: e.target.value })}
            />
          </label>
          <div className="flex flex-col gap-1.5">
            <span className="text-xs text-fg3">渠道图标</span>
            <ImageField value={form.icon} onChange={(v) => patch({ icon: v })} ariaLabel="渠道图标" />
            <span className="text-mini text-fg3">
              点「选图」从图库挑或上传（上传自动压到长边 1600、剥掉 EXIF），也可直接粘外链；
              留空时客户端用内置钱包图标。
            </span>
          </div>
          <label className="flex flex-col gap-1.5" htmlFor="pay-driver">
            <span className="text-xs text-fg3">驱动</span>
            <Select
              value={form.driver}
              options={DRIVERS}
              onChange={(v) => patch({ driver: v })}
              ariaLabel="支付驱动"
              id="pay-driver"
            />
          </label>
          <label className="flex flex-col gap-1.5" htmlFor="pay-url">
            <span className="text-xs text-fg3">网关地址</span>
            <input
              className="ctl"
              id="pay-url"
              value={form.url}
              placeholder="https://pay.example.com/"
              onChange={(e) => patch({ url: e.target.value })}
            />
          </label>
          <label className="flex flex-col gap-1.5" htmlFor="pay-pid">
            <span className="text-xs text-fg3">商户号 PID</span>
            <input
              className="ctl"
              id="pay-pid"
              value={form.pid}
              placeholder="1001"
              onChange={(e) => patch({ pid: e.target.value })}
            />
          </label>
          <label className="flex flex-col gap-1.5" htmlFor="pay-key">
            <span className="text-xs text-fg3">商户密钥 KEY</span>
            <input
              className="ctl"
              id="pay-key"
              type="password"
              value={form.key}
              placeholder={hasSavedKey ? '已保存，留空则沿用' : '易支付商户密钥'}
              onChange={(e) => patch({ key: e.target.value })}
            />
          </label>
          <label className="flex flex-col gap-1.5" htmlFor="pay-method">
            <span className="text-xs text-fg3">支付方式</span>
            <Select
              value={form.type}
              options={METHODS}
              onChange={(v) => patch({ type: v })}
              ariaLabel="支付方式"
              id="pay-method"
            />
          </label>
          <div className="flex gap-3">
            <label className="flex flex-1 flex-col gap-1.5" htmlFor="pay-sort">
              <span className="text-xs text-fg3">排序</span>
              <input
                className="ctl"
                id="pay-sort"
                inputMode="numeric"
                value={form.sort}
                onChange={(e) => patch({ sort: e.target.value })}
              />
            </label>
            <label className="flex flex-1 flex-col gap-1.5" htmlFor="pay-status">
              <span className="text-xs text-fg3">状态</span>
              <Select
                value={form.status}
                options={STATUS_OPTIONS}
                onChange={(v) => patch({ status: v })}
                ariaLabel="通道状态"
                id="pay-status"
              />
            </label>
          </div>
          <p className="text-mini leading-relaxed text-fg3">
            密钥只回显掩码；留空保存表示沿用库里已存的那一份，不会把密钥清空。
          </p>
        </div>
      </div>
      <div className="pane-foot">
        <span className="flex-1" />
        <button type="button" className="btn btn-primary" disabled={busy} onClick={onSave}>
          {busy ? '保存中…' : form.id === 0 ? '新增' : '保存'}
        </button>
      </div>
    </section>
  );
}
