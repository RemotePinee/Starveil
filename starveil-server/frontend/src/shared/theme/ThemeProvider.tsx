import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useStartup } from '@/shared/api/config';

/**
 * 主题：后台皮肤（app_theme_ui 1-5）× 明暗（默认深色，由用户手动切换）。
 *
 * - `data-skin` 写在 <html> 上，tokens.css 里每组皮肤只覆盖 `--sf-accent`；
 * - `data-theme` 控制中性阶梯（Ink ↔ Paper），默认深色不跟随系统，仅在用户主动切换时保存；
 * - 皮肤来自启动配置，明暗偏好存本地；后台改皮肤后自动跟随，不需要重新发版。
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
  const startup = useStartup();
  const skin = (startup.data?.app_theme_ui ?? '').trim();
  const [mode, setModeState] = useState<ThemeMode>(readMode);
  const resolved: ResolvedTheme = mode;

  useEffect(() => {
    const skinCode = skin && /^[1-5]$/.test(skin) ? skin : '0';
    const root = document.documentElement;
    // 先禁过渡再改变量：按钮/下拉框的 transition 会把主题色从旧值动画到新值，
    // 看起来就是"闪一下白 / 闪一下黑"。
    root.classList.add('theme-switch');
    root.dataset.theme = resolved;
    root.dataset.skin = skinCode;
    const frame = requestAnimationFrame(() => {
      requestAnimationFrame(() => root.classList.remove('theme-switch'));
    });
    try {
      // 缓存皮肤号只为下一次首帧不闪：真正的值仍以服务端为准。
      localStorage.setItem('starveil.web.skin', skinCode);
    } catch {
      // 存不了不影响主题。
    }
    return () => cancelAnimationFrame(frame);
  }, [resolved, skin]);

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
