import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Go API upstream in dev (same-origin /api proxy like enmaas-patternfly).
const apiTarget = process.env.API_TARGET ?? 'http://127.0.0.1:8081'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    host: '127.0.0.1',
    proxy: {
      '/api': {
        target: apiTarget,
        changeOrigin: true,
      },
    },
  },
  build: {
    sourcemap: true,
  },
})
