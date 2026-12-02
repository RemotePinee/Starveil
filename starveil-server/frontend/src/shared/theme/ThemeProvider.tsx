import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';

/**
 * 主题：明暗切换（默认深色，仅在用户主动切换时保存；强调色固定黑白极简，不跟随后台 app_theme_ui）。
 */

export type ThemeMode = 'light' | 'dark';
export type ResolvedTheme = 'light' | 'dark';

type ThemeContextValue = {
  mode: ThemeMode;
  resolved: ResolvedTheme;
  setMode: (mode: ThemeMode) => void;
  toggle: () => void;
};

const STORAGE_KEY = 'starveil.web.theme';
const ThemeContext = createContext<ThemeContextValue | null>(null);

function readMode(): ThemeMode {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    if (stored === 'light') return 'light';
  } catch {
    // 隐私模式下 localStorage 可能抛异常：仍按影视站默认深色处理。
  }
  return 'dark';
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [mode, setModeState] = useState<ThemeMode>(readMode);
  const resolved: ResolvedTheme = mode;

  useEffect(() => {
    const root = document.documentElement;
    // 先禁过渡再改变量：按钮/下拉框的 transition 会把主题色从旧值动画到新值，
    // 看起来就是"闪一下白 / 闪一下黑"。
    root.classList.add('theme-switch');
    root.dataset.theme = resolved;
    delete root.dataset.skin;
    const frame = requestAnimationFrame(() => {
      requestAnimationFrame(() => root.classList.remove('theme-switch'));
    });
    return () => cancelAnimationFrame(frame);
  }, [resolved]);

  useEffect(() => {
    try {
      localStorage.setItem(STORAGE_KEY, mode);
    } catch {
      // 存不了就只在本次会话生效。
    }
  }, [mode]);

  const value = useMemo<ThemeContextValue>(
    () => ({
      mode,
      resolved,
      setMode: setModeState,
      toggle: () => setModeState(mode === 'dark' ? 'light' : 'dark'),
    }),
    [mode, resolved],
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeContextValue {
  const context = useContext(ThemeContext);
  if (!context) throw new Error('useTheme 必须在 ThemeProvider 内使用');
  return context;
}
