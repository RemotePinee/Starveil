import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { fileURLToPath, URL } from 'node:url';

// 后台与 Go 后端分开部署：开发期把 /api 与 `<ADMIN_BASE>api` 代理到本地后端，避免跨域。
const backend = { target: 'http://127.0.0.1:8080', changeOrigin: true };

// 与 Go 的 ADMIN_BASE、nginx 的 location 同源；构建期注入，默认 /admin/。
// 每次构建只认一个值：路径很少变，运行期可配会把缓存与 cookie Path 一起搅乱。
const adminBase = (() => {
  const raw = (process.env.ADMIN_BASE ?? '/admin/').trim();
  const normalized = `/${raw.replace(/^\/+|\/+$/g, '')}/`;
  return normalized === '//' ? '/admin/' : normalized;
})();

export default defineConfig({
  // 后台挂在 nginx 的 /admin/ 下（alias 到 <应用根>/admin/dist），
  // 所以产物里的资源路径必须以 /admin/ 为基：不设 base 时 vite 生成 /assets/*.js，
  // 而 nginx 根下没有 /assets/，浏览器只能拿到 index.html，页面白屏。
  // 选 /admin/ 而不是"改成根路径托管"：根路径要留给客户端接口（/api/）与上传目录，
  // 后台静态文件与接口前缀（/admin/api/）保持同一个命名空间，排查时一眼能对上。
  // 开发服务器地址随之变成 http://localhost:5173<ADMIN_BASE>。
  base: adminBase,
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5173,
    // /uploads 是后台上传目录：开发期后台跑在 5173/4175，图片是相对路径，
    // 不代理就会变成"后台能上传、缩略图全裂"。
    proxy: { '/api': backend, [`${adminBase}api`]: backend, '/uploads': backend },
  },
  preview: {
    port: 4173,
    // /uploads 是后台上传目录：开发期后台跑在 5173/4175，图片是相对路径，
    // 不代理就会变成"后台能上传、缩略图全裂"。
    proxy: { '/api': backend, [`${adminBase}api`]: backend, '/uploads': backend },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
  },
});
