/**
 * Select：全站统一的下拉选择器。
 *
 * 原生 <select> 在深浅两套主题下都长得像系统控件（浅色是白底蓝高亮、
 * 深色是黑底白框），和后台的圆角/令牌体系完全不搭，所以这里自己实现：
 * 触发器是一个胶囊按钮，展开层用 tile2 面 + 阴影，键盘上下/回车/Esc 可用。
 *
 * 无障碍按 WAI-ARIA listbox 组合：
 * - 选项只是 role="option" 的 li，不可聚焦（listbox 里放可聚焦 button 是非法语义），
 *   当前项靠 listbox 上的 aria-activedescendant 指出来；
 * - 键盘操作时焦点在 listbox 上，所以 listbox 要可聚焦（tabIndex=-1）；
 * - 焦点只在展开状态翻转时搬一次，收起后还给触发器；
 * - 连续输入字符走 typeahead，同一字母连按在候选之间轮转。
 */
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react';
import { createPortal } from 'react-dom';

export type SelectOption = { value: string; label: string };

export type SelectProps = {
  value: string;
  options: SelectOption[];
  onChange: (value: string) => void;
  ariaLabel?: string;
  /** 与 <label htmlFor> 关联的 id：落在触发器按钮上（button 本身就是 labelable 元素） */
  id?: string;
  className?: string;
  placeholder?: string;
  /** 紧凑模式：28px，用于编排页那种密集列表；默认与输入框同高 34px */
  compact?: boolean;
};

/** 点到这些元素时不再把焦点抢回触发器：用户是要接着在那里输入。 */
const NATIVE_FOCUSABLE = 'input, textarea, select, button, a[href], [contenteditable="true"]';

/** 两次按键间隔超过这个时间就重新拼前缀（和系统下拉的行为一致）。 */
const TYPEAHEAD_RESET_MS = 500;

/** 展开层的最大高度：与原来的 max-h-56 一致。 */
const LIST_MAX_HEIGHT = 224;

/**
 * 展开层的位置（视口坐标）。
 *
 * 展开层用 portal 挂到 body、position: fixed：
 * 弹窗内容区是 overflow:auto、面板本身是 overflow:hidden，
 * 以前下拉用 absolute 挂在触发器里，选项一多就被裁掉半截——
 * 在「换分类」弹窗里最明显：列表直接消失在下边框。
 */
type ListBox = { left: number; width: number; top?: number; bottom?: number; maxHeight: number };

export function Select({ value, options, onChange, ariaLabel, id, className, placeholder, compact }: SelectProps) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const [boxRect, setBoxRect] = useState<ListBox | null>(null);
  const box = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLUListElement>(null);
  /** 展开过一次，收起时才需要归还焦点（首帧不该主动抢焦点）。 */
  const wasOpen = useRef(false);
  /** 关闭是因为点到别处 / Tab 走开：那时焦点已经属于对方，别抢回来。 */
  const keepOutsideFocus = useRef(false);
  const typed = useRef({ buffer: '', timer: 0 });
  const listId = useId();
  const current = options.find((o) => o.value === value);

  const optionId = (i: number) => `${listId}-opt-${i}`;

  /*
   * 展开层的定位：每次展开、滚动（含弹窗内的滚动容器）、窗口缩放都重新量一次。
   * 下方放不下 180px 且上方更宽裕时向上展开，避免贴到视口底边。
   */
  useEffect(() => {
    if (!open) {
      setBoxRect(null);
      return;
    }
    const measure = () => {
      const r = trigger.current?.getBoundingClientRect();
      if (!r) return;
      const below = window.innerHeight - r.bottom - 8;
      const above = r.top - 8;
      const up = below < 180 && above > below;
      const maxHeight = Math.max(120, Math.min(LIST_MAX_HEIGHT, up ? above : below));
      setBoxRect(
        up
          ? { left: r.left, width: r.width, bottom: window.innerHeight - r.top + 4, maxHeight }
          : { left: r.left, width: r.width, top: r.bottom + 4, maxHeight },
      );
    };
    measure();
    window.addEventListener('resize', measure);
    // capture：弹窗内容区自己滚，不冒泡到 window
    window.addEventListener('scroll', measure, true);
    return () => {
      window.removeEventListener('resize', measure);
      window.removeEventListener('scroll', measure, true);
    };
  }, [open]);

  // 焦点只在 open 翻转时搬一次；之前写成 ref={(el) => el?.focus()} 是每次渲染都抢
  useEffect(() => {
    if (open) {
      wasOpen.current = true;
      list.current?.focus();
      return;
    }
    if (!wasOpen.current) return;
    wasOpen.current = false;
    if (keepOutsideFocus.current) {
      keepOutsideFocus.current = false;
      return;
    }
    trigger.current?.focus();
  }, [open]);

  // 点外部收起：后台里下拉经常覆盖在表格上，不收起会挡住点击
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      const target = e.target instanceof Element ? e.target : null;
      if (box.current?.contains(target)) return;
      // 展开层已经 portal 到 body：点在选项上不算「点外部」
      if (list.current?.contains(target)) return;
      keepOutsideFocus.current = Boolean(target?.closest(NATIVE_FOCUSABLE));
      setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    return () => document.removeEventListener('mousedown', onDown);
  }, [open]);

  // 组件卸载时清掉 typeahead 的定时器
  useEffect(() => () => window.clearTimeout(typed.current.timer), []);

  const commit = (index: number) => {
    const opt = options[index];
    if (!opt) return;
    onChange(opt.value);
    setOpen(false);
  };

  /**
   * typeaheadIndex 找出以已输入串开头的选项，没有命中返回 -1。
   *
   * 同一字母连按是在候选间轮转（按 "a" 三次 = 第三个 a 开头的候选），
   * 换成别的字母则重新拼前缀（"s" "h" = "sh"）。
   */
  const typeaheadIndex = (key: string): number => {
    const letter = key.toLowerCase();
    const repeat = [...typed.current.buffer].every((ch) => ch === letter);
    typed.current.buffer = repeat ? letter : typed.current.buffer + letter;
    window.clearTimeout(typed.current.timer);
    typed.current.timer = window.setTimeout(() => {
      typed.current.buffer = '';
    }, TYPEAHEAD_RESET_MS);

    const from = repeat ? active + 1 : active;
    for (let n = 0; n < options.length; n += 1) {
      const i = (from + n) % options.length;
      if (options[i]?.label.toLowerCase().startsWith(typed.current.buffer)) return i;
    }
    return -1;
  };

  const onTriggerKey = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      // 键盘展开时停在当前选中项上，而不是永远停在第一项
      setActive(Math.max(0, options.findIndex((o) => o.value === value)));
      setOpen(true);
      return;
    }
    if (e.key.length !== 1 || e.ctrlKey || e.altKey || e.metaKey) return;
    const hit = typeaheadIndex(e.key);
    if (hit < 0) return;
    e.preventDefault();
    setActive(hit);
    setOpen(true);
  };

  const onListKey = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActive((i) => Math.min(options.length - 1, i + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActive((i) => Math.max(0, i - 1));
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      commit(active);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      setOpen(false);
    } else if (e.key === 'Tab') {
      // 不拦 Tab：焦点交给浏览器自然移动，只是别把下拉留在屏幕上
      keepOutsideFocus.current = true;
      setOpen(false);
    } else if (e.key.length === 1 && !e.ctrlKey && !e.altKey && !e.metaKey) {
      const hit = typeaheadIndex(e.key);
      if (hit < 0) return;
      e.preventDefault();
      setActive(hit);
    }
  };

  return (
    <div ref={box} className={`relative ${className ?? ''}`}>
      <button
        type="button"
        ref={trigger}
        id={id}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listId}
        aria-label={ariaLabel}
        onClick={() => {
          setActive(Math.max(0, options.findIndex((o) => o.value === value)));
          setOpen((v) => !v);
        }}
        onKeyDown={onTriggerKey}
        className={`flex w-full items-center gap-1.5 rounded-control bg-tile2 px-2.5 text-mini text-fg transition-colors hover:bg-soft ${
          compact ? 'h-7' : 'h-(--sf-control-height)'
        }`}
      >
        <span className={`min-w-0 flex-1 truncate text-left ${current ? '' : 'text-fg3'}`}>
          {current?.label ?? placeholder ?? '请选择'}
        </span>
        <span aria-hidden className={`text-kicker text-fg3 transition-transform ${open ? 'rotate-180' : ''}`}>
          ▾
        </span>
      </button>

      {open && boxRect
        ? createPortal(
        <ul
          role="listbox"
          id={listId}
          tabIndex={-1}
          aria-activedescendant={optionId(active)}
          aria-labelledby={id}
          aria-label={id ? undefined : ariaLabel}
          onKeyDown={onListKey}
          // 按下选项时不把焦点丢给 body，否则 listbox 的键盘上下文会断掉
          onMouseDown={(e) => e.preventDefault()}
          ref={list}
          style={{
            position: 'fixed',
            left: boxRect.left,
            width: boxRect.width,
            top: boxRect.top,
            bottom: boxRect.bottom,
            maxHeight: boxRect.maxHeight,
          }}
          className="z-[70] overflow-auto rounded-control bg-tile2 p-1 shadow-pop"
        >
          {options.map((o, i) => (
            // 选项不可聚焦是 listbox 的规范要求：键盘交互统一在 ul 上处理，
            // 这里的 click 只服务指针与读屏的「激活」事件（合成 click）。
            // oxlint-disable-next-line jsx-a11y/click-events-have-key-events
            <li
              key={o.value}
              role="option"
              id={optionId(i)}
              aria-selected={o.value === value}
              onMouseEnter={() => setActive(i)}
              /*
               * 用 mousedown 提交，不用 click。
               *
               * click 在 mousedown→mouseup→click 链路末端派发，中间任何一层重渲染
               * 都可能让 li 被卸载、事件派发到上层——实测症状就是「选中了但下拉不收起」
               * （触发器的 onClick toggle 把 open 又翻回 true）。
               * mousedown 在焦点转移之前、事件目标确定之后派发，最稳；
               * preventDefault 同时保住 listbox 的焦点上下文，键盘操作不受影响。
               */
              onMouseDown={(e) => {
                e.preventDefault();
                commit(i);
              }}
              className={`flex cursor-pointer items-center rounded-tiny px-2 py-1.5 text-left text-mini transition-colors ${
                i === active ? 'bg-tile text-fg' : 'text-fg2'
              } ${o.value === value ? 'font-semibold' : ''}`}
            >
              {o.label}
              {o.value === value ? <span className="ml-auto text-kicker text-lime">●</span> : null}
            </li>
          ))}
        </ul>,
          document.body,
        )
        : null}
    </div>
  );
}
