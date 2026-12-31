import './vue-compiler.ts'
import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

export default defineConfig({
  cacheDir: 'node_modules/.vite',
  plugins: [vue(), tailwindcss()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  build: {
    reportCompressedSize: false,
    sourcemap: false,
    target: 'es2022',
  },
  server: {
    // Playwright exercises the SPA with route-level API mocks. Keeping the
    // proxy disabled in that mode avoids misleading ECONNREFUSED noise when
    // no API service is part of the frontend-only CI job.
    ...(process.env.E2E_MOCK_API === '1'
      ? {}
      : { proxy: { '/api': { target: 'http://127.0.0.1:8080', changeOrigin: true } } }),
  },
})
