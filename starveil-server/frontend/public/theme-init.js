/*
 * 首帧前定主题，避免深色用户看到一瞬白屏。
 * 独立文件而不是内联脚本：生产 nginx 的 CSP 只允许 script-src 'self'。
 * 键名必须与 React ThemeProvider 一致。
 */
(function () {
  try {
    var mode = localStorage.getItem('starveil.web.theme') || 'system';
    var dark =
      mode === 'dark' ||
      (mode !== 'light' &&
        window.matchMedia &&
        window.matchMedia('(prefers-color-scheme: dark)').matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    document.documentElement.dataset.skin = localStorage.getItem('starveil.web.skin') || '0';
  } catch (e) {
    document.documentElement.dataset.theme = 'dark';
  }
})();
