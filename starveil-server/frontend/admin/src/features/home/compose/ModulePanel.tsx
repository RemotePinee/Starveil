/**
 * 编排页左栏：首页模块开关/排序 + 底栏栏位配置。
 *
 * 拆出来的原因：这一块有拖拽排序、展开编辑、会员锁定三套状态，
 * 和中间的预览、右边的片库放在同一个文件里会把 ComposePage 撑到 700 行。
 */
import { useState } from 'react';
import { Info } from '@phosphor-icons/react';
import { Select } from '@/components/ui/Select';
import { Tooltip } from '@/components/ui/Tooltip';
import { MODULE_LABELS } from '../preview-labels';
import { TAB_ICON_LABELS, TabIcon } from '../TabIcon';
import {
  DOCK_HINT,
  ICONS,
  MODE_LABELS,
  MODES,
  MODULE_HINTS,
  TAB_IDS,
  TAB_ID_LABELS,
  type DockTab,
  type Module,
} from './model';

export function ModulePanel({
  modules,
  dock,
  dockIcons,
  current,
  memberOff,
  saving,
  onPick,
  onToggleModule,
  onReorder,
  onDockChange,
  onToggleIcons,
}: {
  modules: Module[];
  dock: DockTab[];
  dockIcons: boolean;
  current: string;
  memberOff: boolean;
  saving: boolean;
  onPick: (key: string) => void;
  onToggleModule: (key: string) => void;
  onReorder: (from: number, to: number) => void;
  onDockChange: (dock: DockTab[]) => void;
  onToggleIcons: () => void;
}) {
  // 底栏哪一行处于展开编辑状态；默认全收起，列表才干净
  const [openDock, setOpenDock] = useState<string | null>(null);
  // 拖拽排序：dragFrom 是被拖的行，dragOver 是当前悬停的目标行
  const [dragFrom, setDragFrom] = useState<number | null>(null);
  const [dragOver, setDragOver] = useState<number | null>(null);
  // 底栏单独一套拖拽状态：模块与 dock 的数组互不影响
  const [dockFrom, setDockFrom] = useState<number | null>(null);
  const [dockOver, setDockOver] = useState<number | null>(null);

  const enabled = modules.filter((m) => m.on);
  const visibleDock = dock.filter((t) => !(memberOff && t.id === 'member'));

  /** patchDock 改某一栏后用新数组整体上抛（保存由上层串行化）。 */
  const patchDock = (index: number, patch: Partial<DockTab>) => {
    onDockChange(dock.map((t, i) => (i === index ? { ...t, ...patch } : t)));
  };

  /** 把 from 栏移到 to 位置；顺序即写入 bottom_tabs 的 order。 */
  const moveDock = (from: number, to: number) => {
    if (from === to) return;
    const next = [...dock];
    const [row] = next.splice(from, 1);
    if (!row) return;
    next.splice(to, 0, row);
    onDockChange(next);
  };

  return (
    /*
     * 小屏（单列堆叠）给列表一个高度上限，免得它把配置面板顶到屏幕外；
     * md 以上进入栅格，高度由 grid 行决定，必须解除上限并撑满整列。
     *
     * 原来解除上限写的是 mid:max-h-none —— 项目里没有 mid 这个断点，
     * 那条规则从未生成，于是宽屏下列表永远停在大约 7 项高，下面留一片空白。
     */
    <section className="scroll-stable flex h-full min-h-0 flex-col overflow-auto rounded-tile bg-tile px-2.5 py-3 max-md:max-h-(--sf-compose-list-h) md:max-h-none">
      <div className="flex items-baseline gap-2 px-2 pb-2">
        <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">首页模块</b>
        <em className="ml-auto font-mono text-kicker not-italic text-fg3">{enabled.length}</em>
      </div>

      <div className="flex flex-col gap-0.5">
        {modules.map((m, i) => (
          <div
            key={m.key}
            draggable={!saving}
            onDragStart={(e) => {
              setDragFrom(i);
              e.dataTransfer.effectAllowed = 'move';
            }}
            onDragOver={(e) => {
              e.preventDefault();
              setDragOver(i);
            }}
            onDragEnd={() => {
              setDragFrom(null);
              setDragOver(null);
            }}
            onDrop={(e) => {
              e.preventDefault();
              if (dragFrom !== null && dragFrom !== i) onReorder(dragFrom, i);
              setDragFrom(null);
              setDragOver(null);
            }}
            className={`group flex cursor-grab items-center gap-1.5 rounded-control px-1.5 py-1 transition-colors hover:bg-tile2 ${
              current === m.key ? 'bg-tile2' : ''
            } ${m.on ? '' : 'opacity-40'} ${dragOver === i ? 'bg-tile' : ''}`}
          >
            <span aria-hidden className="w-3 text-center text-kicker text-fg3">
              ⠿
            </span>
            <span className="w-3.5 font-mono text-kicker text-fg3">{String(i + 1).padStart(2, '0')}</span>
            <div className="flex min-w-0 flex-1 items-center gap-1">
              <button
                type="button"
                onClick={() => onPick(m.key)}
                className={`min-w-0 truncate text-left text-mini font-semibold text-fg ${
                  MODULE_HINTS[m.key] ? '' : 'flex-1'
                }`}
              >
                {MODULE_LABELS[m.key]}
              </button>
              {MODULE_HINTS[m.key] ? (
                <>
                  <Tooltip text={MODULE_HINTS[m.key] ?? ''}>
                    <button
                      type="button"
                      aria-label={`${MODULE_LABELS[m.key]}说明`}
                      className="grid size-4 shrink-0 place-items-center rounded-full text-fg3 transition-colors hover:text-fg"
                    >
                      <Info className="size-3.5" aria-hidden />
                    </button>
                  </Tooltip>
                  <button
                    type="button"
                    aria-label={`选择${MODULE_LABELS[m.key]}`}
                    tabIndex={-1}
                    onClick={() => onPick(m.key)}
                    className="h-4 min-w-0 flex-1"
                  />
                </>
              ) : null}
            </div>
            <button
              type="button"
              aria-label={m.on ? '隐藏该模块' : '显示该模块'}
              aria-pressed={m.on}
              disabled={saving}
              onClick={() => onToggleModule(m.key)}
              className={`h-3 w-3 shrink-0 rounded-pill disabled:opacity-50 ${m.on ? 'bg-lime' : 'bg-soft'}`}
            />
          </div>
        ))}
      </div>

      <div className="my-2 h-px bg-soft" />

      <div className="flex items-center gap-2 px-2 pb-1.5">
        <span className="text-mini font-semibold text-fg2">底栏图标</span>
        <span className="ml-auto text-kicker text-fg3">{dockIcons ? '显示' : '仅文字'}</span>
        <button
          type="button"
          role="switch"
          aria-checked={dockIcons}
          aria-label="底栏是否显示图标"
          disabled={saving}
          onClick={onToggleIcons}
          className={`h-3.5 w-6 shrink-0 rounded-pill disabled:opacity-50 ${dockIcons ? 'bg-lime' : 'bg-tile2'}`}
        >
          <span
            className={`block h-2.5 w-2.5 rounded-pill bg-canvas transition-transform ${
              dockIcons ? 'translate-x-3' : 'translate-x-0.5'
            }`}
          />
        </button>
      </div>

      {/* 栏位标题行：左边说明 + 生效范围提示，右边计数 + 一个安静的「+」 */}
      <div className="flex items-center gap-1.5 px-2 pb-1">
        <span className="font-mono text-kicker uppercase tracking-[0.18em] text-fg3">Dock</span>
        <Tooltip text={DOCK_HINT}>
          <button
            type="button"
            aria-label="Dock 生效说明"
            className="grid size-4 shrink-0 place-items-center rounded-full text-fg3 transition-colors hover:text-fg"
          >
            <Info className="size-3.5" aria-hidden />
          </button>
        </Tooltip>
        <span className="ml-auto font-mono text-kicker text-fg3">{visibleDock.length}/5</span>
        <button
          type="button"
          aria-label="增加栏位"
          disabled={saving || visibleDock.length >= 5}
          onClick={() => {
            const unused = TAB_IDS.find((id) => !dock.some((t) => t.id === id));
            if (!unused) return;
            onDockChange([
              ...dock,
              {
                id: unused,
                label: TAB_ID_LABELS[unused] ?? '新栏位',
                icon: unused === 'second' ? 'topic' : unused,
                mode: unused === 'member' ? 'vip' : unused === 'mine' ? 'user' : unused,
                visible: true,
              },
            ]);
          }}
          className="grid h-5 w-5 shrink-0 place-items-center rounded-pill bg-tile2 text-mini text-fg2 transition-colors hover:bg-tile hover:text-fg disabled:opacity-30"
        >
          +
        </button>
      </div>

      <div className="flex flex-col gap-1 px-1">
        {dock.map((t, i) => {
          // 会员体系关闭时，会员行整行锁定（跟插件一样：改名称/图标/去向都不生效）
          const locked = memberOff && t.id === 'member';
          const canDrag = !locked && !saving && openDock !== t.id;
          return (
            <div
              key={t.id}
              data-dock-row={t.id}
              draggable={canDrag}
              onDragStart={(e) => {
                setDockFrom(i);
                e.dataTransfer.effectAllowed = 'move';
              }}
              onDragOver={(e) => {
                if (!canDrag) return;
                e.preventDefault();
                setDockOver(i);
              }}
              onDragEnd={() => {
                setDockFrom(null);
                setDockOver(null);
              }}
              onDrop={(e) => {
                e.preventDefault();
                if (dockFrom !== null && dockFrom !== i) moveDock(dockFrom, i);
                setDockFrom(null);
                setDockOver(null);
              }}
              className={`rounded-control transition-colors ${
                locked ? 'opacity-40' : ''
              } ${dockFrom === i ? 'opacity-50' : ''} ${dockOver === i ? 'bg-tile2' : ''}`}
            >
              <div
                className={`flex items-center gap-2 rounded-control px-1.5 py-1.5 transition-colors ${
                  locked ? '' : 'hover:bg-tile2'
                } ${openDock === t.id && !locked ? 'bg-tile2' : ''}`}
              >
                <span
                  aria-hidden
                  className={`w-3 shrink-0 text-center text-kicker text-fg3 ${
                    canDrag ? 'cursor-grab' : 'opacity-30'
                  }`}
                >
                  ⠿
                </span>
                <span
                  className={`grid h-4 w-4 shrink-0 place-items-center rounded-tiny ${
                    t.visible && !locked ? 'bg-lime text-ink' : 'bg-tile2 text-fg3'
                  }`}
                >
                  <TabIcon icon={t.icon} className="h-3 w-3" />
                </span>
                <button
                  type="button"
                  disabled={locked}
                  onClick={() => setOpenDock(openDock === t.id ? null : t.id)}
                  className="flex min-w-0 flex-1 items-baseline gap-1.5 text-left"
                  aria-expanded={openDock === t.id}
                >
                  <span className="truncate text-mini font-semibold text-fg">{t.label}</span>
                  <span className="shrink-0 text-kicker text-fg3">
                    {locked ? '会员体系已关闭' : `→ ${MODE_LABELS[t.mode] ?? t.mode}`}
                  </span>
                </button>
                <button
                  type="button"
                  aria-label={t.visible ? '隐藏该栏' : '显示该栏'}
                  aria-pressed={t.visible && !locked}
                  disabled={locked || saving}
                  onClick={() => patchDock(i, { visible: !t.visible })}
                  className={`h-2.5 w-2.5 shrink-0 rounded-pill disabled:opacity-50 ${
                    t.visible && !locked ? 'bg-lime' : 'bg-soft'
                  }`}
                />
                <button
                  type="button"
                  aria-label={`删除 ${t.label}`}
                  disabled={locked || saving || dock.length <= 1}
                  onClick={() => onDockChange(dock.filter((_, idx) => idx !== i))}
                  className="grid h-5 w-5 shrink-0 place-items-center rounded-full bg-tile2 text-mini text-fg3 hover:bg-tile3 hover:text-tomato disabled:opacity-30"
                >
                  ×
                </button>
              </div>

              {openDock === t.id && !locked ? (
                <div className="flex flex-col gap-1 px-1.5 pb-2 pt-1">
                  <label className="flex items-center gap-2 text-kicker text-fg3" htmlFor={`dock-label-${t.id}`}>
                    名称
                    <input
                      value={t.label}
                      disabled={saving}
                      onChange={(e) => patchDock(i, { label: e.target.value })}
                      className="ctl h-6 flex-1 text-mini"
                      aria-label="按钮名称" id={`dock-label-${t.id}`}
                    />
                  </label>
                  <div className="flex items-center gap-2 text-kicker text-fg3">
                    图标
                    <Select
                      className="flex-1"
                      compact
                      value={t.icon}
                      ariaLabel="图标"
                      options={ICONS.map((k) => ({
                        value: k,
                        label: TAB_ICON_LABELS[k as keyof typeof TAB_ICON_LABELS],
                      }))}
                      onChange={(v) => patchDock(i, { icon: v })}
                    />
                  </div>
                  <div className="flex items-center gap-2 text-kicker text-fg3">
                    去向
                    <Select
                      className="flex-1"
                      compact
                      value={t.mode}
                      ariaLabel="去向"
                      options={MODES.map((k) => ({ value: k, label: MODE_LABELS[k] ?? k }))}
                      onChange={(v) => patchDock(i, { mode: v })}
                    />
                  </div>
                </div>
              ) : null}
            </div>
          );
        })}
      </div>
    </section>
  );
}
