import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import path from 'node:path';

// C 端与 Go 同源：生产走 /api/，开发由 Vite 代理到本机后端。
// 不把后端地址编译进产物，避免出现第二套环境配置。
const proxyTarget = process.env.VITE_PROXY_TARGET ?? 'http://127.0.0.1:8080';
const backend = { target: proxyTarget, changeOrigin: true } as const;

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': path.resolve(import.meta.dirname, 'src') },
  },
  server: {
    port: 5173,
    // 除 JSON 接口外，把 Go 渲染的详情/播放/SEO 入口也代理过去，
    // 否则开发环境点海报会落到 Vite 的 404。
    proxy: {
      '/api': backend,
      '/vod': backend,
      '/play': backend,
      '/play-static': backend,
      '/sitemap.xml': backend,
      '/robots.txt': backend,
      // 海报与头图是本地上传文件；不代理会 404，首页整屏变灰。
      '/uploads': backend,
      '/upload': backend,
    },
  },
  build: {
    target: 'es2022',
    // 未接 Sentry 前不产出 sourcemap：产物会原样由 nginx 公开，
    // .map 等于把源码一起发出去。接观测后改为 hidden 并只上传到 Sentry。
    sourcemap: false,
  },
});
