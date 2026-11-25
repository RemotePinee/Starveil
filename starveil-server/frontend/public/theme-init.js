/*
 * 首帧前定主题：Web 端默认深色，不跟随系统；仅当用户主动切换过浅色时才进浅色。
 * 独立文件而不是内联脚本：生产 nginx 的 CSP 只允许 script-src 'self'。
 * 键名必须与 React ThemeProvider 一致。
 */
(function () {
  try {
    var mode = localStorage.getItem('starveil.web.theme');
    document.documentElement.dataset.theme = mode === 'light' ? 'light' : 'dark';
    document.documentElement.dataset.skin = localStorage.getItem('starveil.web.skin') || '0';
  } catch (e) {
    document.documentElement.dataset.theme = 'dark';
  }
})();
