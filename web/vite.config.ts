import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const api = 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [vue()],
  server: {
    proxy: {
      '/healthz': api,
      '/readyz': api,
      // Preserve the browser-facing Host for the API's same-origin check.
      '/api/': { target: api, changeOrigin: false },
    },
  },
})
