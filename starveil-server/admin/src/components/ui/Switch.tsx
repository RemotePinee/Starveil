/**
 * Switch：全站统一的开关。
 *
 * 之前用「tile2 胶囊 + 白圆点」拼的，关闭态在浅色下就是一块灰底，
 * 看不出可点；统一成固定尺寸 + 明确的两态：关=soft 底、开=lime 底，
 * 圆点始终是白色带一点投影，落在两种底色上都清楚。
 *
 * 控件本身是原生 checkbox（role="switch"）：Space 切换、读屏播报开/关、
 * 焦点环、禁用态都来自浏览器，不用手写模仿。轨道与圆点仍由 span 画，
 * 尺寸配色与改造前一致（只把外层 button 换成 label + input）。
 */
import { useId } from 'react';

export function Switch({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label?: string;
  disabled?: boolean;
}) {
  const id = useId();

  return (
    <label
      htmlFor={id}
      className={`relative block h-5 w-9 shrink-0 ${disabled ? 'opacity-40' : 'cursor-pointer'}`}
    >
      <input
        id={id}
        type="checkbox"
        role="switch"
        aria-label={label}
        className="peer sr-only"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span
        aria-hidden
        className={`absolute inset-0 rounded-pill transition-colors peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-lime ${
          checked ? 'bg-lime' : 'bg-soft'
        }`}
      />
      <span
        aria-hidden
        className={`absolute left-0.5 top-0.5 h-4 w-4 rounded-pill bg-tile shadow-sm transition-transform ${
          checked ? 'translate-x-4' : 'translate-x-0'
        }`}
      />
    </label>
  );
}
