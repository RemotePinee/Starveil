import { useEffect, useState } from 'react';
import { applyTheme, resolveInitialTheme, toggleTheme, type Theme } from '@/lib/theme';

/** 主题按钮：26px 圆形，与拍板稿一致（无边框、靠背景提亮）。 */
export function ThemeToggle() {
  const [theme, setTheme] = useState<Theme>(() => resolveInitialTheme());

  useEffect(() => {
    applyTheme(theme);
  }, [theme]);

  return (
    <button
      type="button"
      aria-label={theme === 'dark' ? '切换到浅色' : '切换到深色'}
      onClick={() => setTheme(toggleTheme(theme))}
      className="grid h-7 w-7 place-items-center rounded-pill bg-tile text-fg2 transition-colors duration-150 hover:bg-tile2 hover:text-fg"
    >
      {theme === 'dark' ? (
        <svg viewBox="0 0 24 24" className="h-3.5 w-3.5" aria-hidden>
          <circle cx="12" cy="12" r="4" fill="none" stroke="currentColor" strokeWidth="1.8" />
          <path d="M12 3v2M12 19v2M3 12h2M19 12h2" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
        </svg>
      ) : (
        <svg viewBox="0 0 24 24" className="h-3.5 w-3.5" aria-hidden>
          <path
            d="M20 14a8 8 0 11-10-10 7 7 0 1010 10z"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.8"
            strokeLinejoin="round"
          />
        </svg>
      )}
    </button>
  );
}
