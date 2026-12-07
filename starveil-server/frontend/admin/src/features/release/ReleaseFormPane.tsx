import type { ReactNode } from 'react';
import { FieldLabel } from '@/components/ui/Tooltip';
import {
  getIOSModeSpec,
  IOS_MODE_OPTIONS,
  isValidVersionSHA256,
  isValidVersionURL,
  type IOSInstallMode,
  type VersionForm,
  type VersionPlatform,
} from './releaseTypes';
import { formatInspectBytes, type VersionInspectResult } from './useVersionInspect';

type Props = {
  form: VersionForm;
  busy: boolean;
  inspecting: boolean;
  inspectStatus: VersionInspectResult | null;
  inspectError: string;
  onChangeForm: (updater: (prev: VersionForm) => VersionForm) => void;
  onUrlChange: (url: string) => void;
  onUrlBlur: (url: string) => void;
  onRunInspect: (url: string) => void;
  onClear: () => void;
  onSave: () => void;
};

/** 版本发布/编辑右栏表单：支持 Android APK 与 iOS 三种分发模式（软件源 IPA / 证书站分发页 / OTA 直装）。 */
export function ReleaseFormPane({
  form,
  busy,
  inspecting,
  inspectStatus,
  inspectError,
  onChangeForm,
  onUrlChange,
  onUrlBlur,
  onRunInspect,
  onClear,
  onSave,
}: Props) {
  const isIOS = form.platform === 'ios';
  const modeSpec = getIOSModeSpec(form.install_mode);
  const codeValue = Number(form.code);
  const badCode = form.code.trim() === '' || !Number.isInteger(codeValue) || codeValue <= 0;
  const badURL = !isValidVersionURL(form);
  const badSHA = !isValidVersionSHA256(form);
  const canInspect = /^https:\/\/.+/i.test(form.url.trim()) && (!isIOS || form.install_mode !== 'cert_site');

  function setPlatform(platform: VersionPlatform) {
    onChangeForm((prev) => ({
      ...prev,
      platform,
      install_mode: platform === 'ios' ? prev.install_mode : 'ipa_source',
    }));
  }

  function setIOSMode(install_mode: IOSInstallMode) {
    onChangeForm((prev) => ({ ...prev, install_mode }));
  }

  return (
    <section className="pane">
      <div className="pane-head">
        <h3 className="text-sm font-semibold text-fg">
          {form.id ? `编辑版本 #${form.id}` : '新增版本'}
        </h3>
        <span className="badge">{isIOS ? 'iOS' : 'Android'}</span>
        {form.force ? <span className="badge badge-warn">强制更新</span> : null}
      </div>

      <div className="pane-body">
        <div className="grid grid-cols-2 gap-3 p-4">
          <div className="col-span-2">
            <Field label="目标平台">
              <div className="flex gap-2">
                {(['android', 'ios'] as const).map((plat) => (
                  <button
                    key={plat}
                    type="button"
                    className={`btn ${form.platform === plat ? 'btn-primary' : 'btn-ghost'}`}
                    onClick={() => setPlatform(plat)}
                  >
                    {plat === 'android' ? 'Android' : 'iOS'}
                  </button>
                ))}
              </div>
            </Field>
          </div>

          {isIOS ? (
            <div className="col-span-2">
              <Field label="iOS 分发模式" hint={modeSpec.hint}>
                <div className="flex flex-wrap gap-2">
                  {IOS_MODE_OPTIONS.map((opt) => (
                    <button
                      key={opt.value}
                      type="button"
                      className={`btn ${form.install_mode === opt.value ? 'btn-primary' : 'btn-ghost'}`}
                      onClick={() => setIOSMode(opt.value)}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              </Field>
            </div>
          ) : null}

          <Field
            label="版本号 code"
            hint={isIOS ? '正整数，与 iOS CFBundleVersion 比较；大才提示更新' : '正整数，与客户端 VERSION_CODE 比较；大才提示更新'}
          >
            <input
              className="ctl"
              inputMode="numeric"
              value={form.code}
              onChange={(e) => onChangeForm((prev) => ({ ...prev, code: e.target.value }))}
            />
            {form.code.trim() !== '' && badCode ? (
              <span className="text-micro text-tomato">版本号必须是正整数</span>
            ) : null}
          </Field>

          <Field label="版本名 name" hint="展示给用户看的版本，例如 1.4.0">
            <input
              className="ctl"
              value={form.name}
              onChange={(e) => onChangeForm((prev) => ({ ...prev, name: e.target.value }))}
            />
          </Field>

          <div className="col-span-2">
            <Field
              label="下载地址 url"
              hint={
                isIOS
                  ? modeSpec.urlHint
                  : '填入公网 https 安装包直链后自动校验并回填 code / name / sha256；支持手动点右侧按钮重算'
              }
            >
              <div className="flex items-center gap-2">
                <input
                  className="ctl flex-1"
                  value={form.url}
                  placeholder={isIOS ? modeSpec.urlPlaceholder : 'https://...'}
                  onChange={(e) => {
                    const next = e.target.value;
                    onChangeForm((prev) => ({ ...prev, url: next }));
                    if (!isIOS || form.install_mode !== 'cert_site') {
                      onUrlChange(next);
                    }
                  }}
                  onBlur={() => {
                    if (!isIOS || form.install_mode !== 'cert_site') {
                      onUrlBlur(form.url);
                    }
                  }}
                />
                {!isIOS || form.install_mode !== 'cert_site' ? (
                  <button
                    type="button"
                    className="btn btn-ghost shrink-0"
                    disabled={inspecting || !canInspect}
                    onClick={() => onRunInspect(form.url)}
                  >
                    {inspecting ? '校验中…' : '自动识别'}
                  </button>
                ) : null}
              </div>
              <InspectFeedback
                url={form.url}
                badURL={badURL}
                isOTA={isIOS && form.install_mode === 'ota'}
                inspectError={inspectError}
                inspectStatus={inspectStatus}
              />
            </Field>
          </div>

          <div className="col-span-2">
            <Field
              label={isIOS ? '安装包 sha256（可选）' : '安装包 sha256'}
              hint={
                isIOS
                  ? 'iOS 可留空；若填入了 .ipa 直链点自动识别会自动回填，仅作归档记录'
                  : '64 位小写十六进制，客户端下载完逐位校验；与服务端不一致就拒绝安装'
              }
            >
              <input
                className="ctl font-mono text-mini"
                value={form.sha256}
                placeholder={isIOS ? '可选（留空即可）' : ''}
                onChange={(e) => onChangeForm((prev) => ({ ...prev, sha256: e.target.value }))}
              />
              {form.sha256.trim() !== '' ? (
                <span className={`text-micro ${badSHA ? 'text-tomato' : 'text-success'}`}>
                  {badSHA ? `当前 ${form.sha256.trim().length} 位，需要 64 位小写 hex` : '格式正确'}
                </span>
              ) : null}
            </Field>
          </div>

          <div className="col-span-2">
            <Field label="更新说明 changelog" hint="一行一条，客户端按行渲染；空行会被丢掉">
              <textarea
                className="ctl"
                rows={5}
                value={form.changelog}
                onChange={(e) => onChangeForm((prev) => ({ ...prev, changelog: e.target.value }))}
              />
            </Field>
          </div>

          <Toggle
            label="强制更新"
            hint="开启后客户端更新弹窗无法关闭，必须更新后才能继续使用"
            on={form.force}
            onChange={(v) => onChangeForm((prev) => ({ ...prev, force: v }))}
          />
        </div>
      </div>

      <div className="pane-foot">
        <span className="text-micro text-fg3">保存即发布，客户端下次启动检查时生效</span>
        <span className="flex-1" />
        <button type="button" className="btn btn-ghost" onClick={onClear}>
          清空
        </button>
        <button
          type="button"
          className="btn btn-primary"
          disabled={busy || form.name.trim() === '' || badCode || badURL || badSHA}
          onClick={onSave}
        >
          {busy ? '保存中…' : '保存并发布'}
        </button>
      </div>
    </section>
  );
}

function InspectFeedback({
  url,
  badURL,
  isOTA,
  inspectError,
  inspectStatus,
}: {
  url: string;
  badURL: boolean;
  isOTA: boolean;
  inspectError: string;
  inspectStatus: VersionInspectResult | null;
}) {
  if (url.trim() !== '' && badURL) {
    return (
      <span className="text-micro text-tomato">
        {isOTA ? '需以 https:// 或 itms-services://?action=download-manifest&url=https:// 开头' : '下载地址必须以 https:// 开头'}
      </span>
    );
  }
  if (inspectError) return <span className="text-micro text-tomato">{inspectError}</span>;
  if (inspectStatus?.status === 'running') {
    return (
      <span className="text-micro text-fg2">
        正在下载校验安装包…
        {inspectStatus.downloaded > 0
          ? ` ${formatInspectBytes(inspectStatus.downloaded)}${
              inspectStatus.total > 0 ? ` / ${formatInspectBytes(inspectStatus.total)}` : ''
            }`
          : ''}
      </span>
    );
  }
  if (inspectStatus?.status === 'done') {
    return (
      <span className="text-micro text-success">
        已校验：{inspectStatus.package || '安装包'} · code {inspectStatus.code} · {inspectStatus.name}（
        {formatInspectBytes(inspectStatus.downloaded)}）
        {!inspectStatus.has_content_length ? '；提示：响应头缺 Content-Length，客户端进度条不显示百分比' : ''}
      </span>
    );
  }
  return null;
}

function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <FieldLabel label={label} hint={hint} />
      {children}
    </div>
  );
}

function Toggle({
  label,
  hint,
  on,
  onChange,
}: {
  label: string;
  hint?: string;
  on: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <div className="col-span-2 flex items-center justify-between">
      <FieldLabel label={label} hint={hint} />
      <button
        type="button"
        role="switch"
        aria-checked={on}
        onClick={() => onChange(!on)}
        className={`h-5 w-9 shrink-0 rounded-pill transition-colors ${on ? 'bg-lime' : 'bg-tile2'}`}
      >
        <span
          className={`block h-4 w-4 rounded-pill bg-canvas transition-transform ${
            on ? 'translate-x-4' : 'translate-x-0.5'
          }`}
        />
      </button>
    </div>
  );
}
