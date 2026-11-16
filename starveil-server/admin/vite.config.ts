import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { fileURLToPath, URL } from 'node:url';

// 后台与 Go 后端分开部署：开发期把 /icciu_api.php 与 /admin/api 代理到本地后端，避免跨域。
const backend = { target: 'http://127.0.0.1:8080', changeOrigin: true };

export default defineConfig({
  // 后台挂在 nginx 的 /admin/ 下（alias 到 <应用根>/admin/dist），
  // 所以产物里的资源路径必须以 /admin/ 为基：不设 base 时 vite 生成 /assets/*.js，
  // 而 nginx 根下没有 /assets/，浏览器只能拿到 index.html，页面白屏。
  // 选 /admin/ 而不是"改成根路径托管"：根路径要留给客户端接口、/api.php/ 与上传目录，
  // 后台静态文件与接口前缀（/admin/api/）保持同一个命名空间，排查时一眼能对上。
  // 开发服务器地址随之变成 http://localhost:5173/admin/。
  base: '/admin/',
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5173,
    proxy: { '/icciu_api.php': backend, '/admin/api': backend },
  },
  preview: {
    port: 4173,
    proxy: { '/icciu_api.php': backend, '/admin/api': backend },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
  },
});
