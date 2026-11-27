import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { fileURLToPath, URL } from 'node:url';

/*
 * 后台入口：同一 package 里的第二个 Vite 工程，产物落在 dist/admin/。
 *
 * 与 C 端共用一份 package.json / node_modules / 锁文件，但保留自己的
 * index.html、路由与设计令牌——后台是运营台，不需要跟着 C 端做首屏预算，
 * 也不该把 16k 行运营代码塞进 C 端 chunk。
 */

// 与 Go 的 ADMIN_BASE、nginx 的 location 同源；构建期注入，默认 /admin/。
// 每次构建只认一个值：路径很少变，运行期可配会把缓存与 cookie Path 一起搅乱。
const adminBase = (() => {
  const raw = (process.env.ADMIN_BASE ?? '/admin/').trim();
  const normalized = `/${raw.replace(/^\/+|\/+$/g, '')}/`;
  return normalized === '//' ? '/admin/' : normalized;
})();

const root = fileURLToPath(new URL('.', import.meta.url));
// 开发期代理：changeOrigin 必须保持 false。后台写接口会校验 Origin 与 Host 同源，
// 改成 true 会把 Host 换成 127.0.0.1:8080，浏览器发来的 localhost:5174 就被判成跨站。
const backend = { target: 'http://127.0.0.1:8080', changeOrigin: false };

export default defineConfig({
  root,
  // 与 Web 端（vite.config.ts）隔离预构建缓存目录，避免双端同时运行时互冲 deps 触发 504。
  cacheDir: fileURLToPath(new URL('../node_modules/.vite-admin', import.meta.url)),
  // 后台挂在 nginx 的 /admin/ 下（alias 到 <应用根>/dist/admin/），
  // 产物里的资源路径必须以 /admin/ 为基：不设 base 时 vite 生成 /assets/*.js，
  // 而根下的 /assets/ 是 C 端的，后台会白屏。
  base: adminBase,
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    // C 端 dev 占 5173；后台单独跑，避免两个 Vite 抢端口。
    port: 5174,
    proxy: { '/api': backend, [`${adminBase}api`]: backend, '/uploads': backend },
  },
  preview: {
    // C 端 preview 占 4174；后台换一个端口，避免两个 dist 抢同一个入口。
    port: 4176,
    proxy: { '/api': backend, [`${adminBase}api`]: backend, '/uploads': backend },
  },
  build: {
    // 从 frontend/ 构建时写进同一个 dist；emptyOutDir 只清 dist/admin，
    // 不会碰 C 端的 dist/assets（顺序上 C 端先构建）。
    outDir: fileURLToPath(new URL('../dist/admin', import.meta.url)),
    emptyOutDir: true,
    sourcemap: false,
    rollupOptions: {
      output: {
        // 把稳定的运行时/图表/图标拆成独立 chunk，提升跨版本缓存命中率并压小路由首包。
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined;
          if (id.includes('recharts') || id.includes('d3-')) return 'vendor-recharts';
          if (id.includes('cobe')) return 'vendor-cobe';
          if (id.includes('@phosphor-icons')) return 'vendor-icons';
          if (id.includes('@tanstack/react-router') || id.includes('@tanstack/react-query')) return 'vendor-tanstack';
          if (id.includes('/react-dom/') || id.includes('/react/') || id.includes('scheduler')) return 'vendor-react';
          return undefined;
        },
      },
    },
  },
});
