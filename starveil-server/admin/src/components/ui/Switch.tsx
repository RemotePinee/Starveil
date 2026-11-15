/**
 * Switch：全站统一的开关。
 *
 * 之前用「tile2 胶囊 + 白圆点」拼的，关闭态在浅色下就是一块灰底，
 * 看不出可点；统一成固定尺寸 + 明确的两态：关=soft 底、开=lime 底，
 * 圆点始终是白色带一点投影，落在两种底色上都清楚。
 */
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
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative h-5 w-9 shrink-0 rounded-pill transition-colors ${
        disabled ? 'opacity-40' : ''
      } ${checked ? 'bg-lime' : 'bg-soft'}`}
    >
      <span
        className={`absolute left-0.5 top-0.5 h-4 w-4 rounded-pill bg-tile shadow-sm transition-transform ${
          checked ? 'translate-x-4' : 'translate-x-0'
        }`}
      />
    </button>
  );
}
