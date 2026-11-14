import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { fileURLToPath, URL } from 'node:url';

// 后台与 Go 后端分开部署：开发期把 /icciu_api.php 与 /admin/api 代理到本地后端，避免跨域。
const backend = { target: 'http://127.0.0.1:8080', changeOrigin: true };

export default defineConfig({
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
