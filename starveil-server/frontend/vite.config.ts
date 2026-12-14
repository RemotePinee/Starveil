import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import path from 'node:path';

// C 端与 Go 同源：生产走 /api/，开发由 Vite 代理到本机后端。
// 不把后端地址编译进产物，避免出现第二套环境配置。
const proxyTarget = process.env.VITE_PROXY_TARGET ?? 'http://127.0.0.1:8080';
const isLocalTarget = /^https?:\/\/(?:127\.0\.0\.1|localhost)(?::\d+)?(?:\/|$)/i.test(proxyTarget);
// 本地 Go 写接口会校验同源，所以连本机时保持 changeOrigin: false；
// 代理到远程 HTTPS 生产/测试域名时必须切为 true，否则上游 Nginx 会因 Host 不匹配拒收。
const backend = { target: proxyTarget, changeOrigin: !isLocalTarget } as const;

export default defineConfig({
  // 与 admin/vite.config.ts 隔离预构建缓存：两套 Vite 同时跑在 5173/5174 时共享
  // node_modules/.vite 会互相覆盖 _metadata.json，导致 504 Outdated Optimize Dep 白屏。
  cacheDir: 'node_modules/.vite-web',
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': path.resolve(import.meta.dirname, 'src') },
  },
  optimizeDeps: {
    // web-vitals 是入口的静态依赖，但 Vite 6 的扫描缓存偶尔会漏掉它，
    // 浏览器随后拿到 504 Outdated Optimize Dep，入口脚本直接不执行（白屏）。
    include: ['web-vitals'],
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
    rollupOptions: {
      output: {
        // 拆出稳定的运行时与重依赖（播放器/二维码），用精确包名正则避免误吸
        // `@phosphor-icons/react` 等带 `/react/` 片段的图标库；shader 交由动态 import
        // 自行 tree-shake，避免把未用到的着色器全部打进同一 chunk。
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined;
          if (/[\\/]node_modules[\\/](?:xgplayer|xgplayer-hls|xgplayer-transmuxer|xgplayer-streaming-shared)[\\/]/.test(id)) {
            return 'vendor-player';
          }
          if (/[\\/]node_modules[\\/]qrcode[\\/]/.test(id)) return 'vendor-qrcode';
          if (/[\\/]node_modules[\\/]@tanstack[\\/](?:react-router|react-query|router-core|query-core)[\\/]/.test(id)) {
            return 'vendor-tanstack';
          }
          if (/[\\/]node_modules[\\/](?:react|react-dom|scheduler)[\\/]/.test(id)) {
            return 'vendor-react';
          }
          return undefined;
        },
      },
    },
  },
});
