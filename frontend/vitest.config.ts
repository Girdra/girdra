import './vue-compiler.ts'
import { fileURLToPath, URL } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

// Worker threads copy the environment when they start: a test cannot change the time zone of the process.
process.env.TZ = 'Europe/Paris'

export default defineConfig({
  plugins: [vue()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  test: {
    environment: 'jsdom',
    setupFiles: ['./tests/setup.ts'],
    include: ['src/**/*.test.ts'],
    pool: 'threads',
    fileParallelism: true,
    // Large DOM tests exceed the 5 s default when the backend checks run at the same time.
    // A shared CI runner is slower still.
    testTimeout: process.env.CI ? 60_000 : 20_000,
  },
})
