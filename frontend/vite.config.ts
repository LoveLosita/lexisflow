import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// https://vite.dev/config/
// server.proxy：把 /api 请求转发到后端，本地开发用。
// 端口与 backend 默认值（8081）对齐；生产由 nginx 反代，无需 proxy。
// optimizeDeps.include：显式预构建 vditor（CJS 包，内部含大量动态 import，
// Vite 默认扫描可能漏掉，导致运行时 net::ERR_ABORTED）。
export default defineConfig({
  plugins: [react()],
  optimizeDeps: {
    include: ['vditor'],
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:8081',
        changeOrigin: true,
      },
    },
  },
})
