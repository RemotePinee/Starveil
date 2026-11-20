import { useEffect, useState } from 'react';
import { Moon, Sun } from '@phosphor-icons/react';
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
        <Sun className="h-3.5 w-3.5" aria-hidden />
      ) : (
        <Moon className="h-3.5 w-3.5" aria-hidden />
      )}
    </button>
  );
}
