/** 主题切换：只认 'light' | 'dark'，持久化到 localStorage，首屏跟随系统。 */

export type Theme = 'light' | 'dark';

const STORAGE_KEY = 'starveil-admin-theme';

export function resolveInitialTheme(): Theme {
  if (typeof window === 'undefined') return 'dark';
  const saved = window.localStorage.getItem(STORAGE_KEY);
  if (saved === 'light' || saved === 'dark') return saved;
  // 与拍板稿一致：默认深色。浅色由用户主动切换，不跟随系统，
  // 避免同一套界面在不同机器上呈现出两套观感。
  return 'dark';
}

let switchTimer: number | undefined;

export function applyTheme(theme: Theme): void {
  const root = document.documentElement;
  // 换变量前先禁掉过渡：按钮/下拉框都有颜色过渡，不禁会从旧主题动画到新主题（肉眼是一帧白/黑）。
  root.classList.add('theme-switch');
  root.dataset.theme = theme;
  window.clearTimeout(switchTimer);
  switchTimer = window.setTimeout(() => root.classList.remove('theme-switch'), 200);
  window.localStorage.setItem(STORAGE_KEY, theme);
}

export function toggleTheme(current: Theme): Theme {
  const next: Theme = current === 'dark' ? 'light' : 'dark';
  applyTheme(next);
  return next;
}
