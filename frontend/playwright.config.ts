import { defineConfig, devices } from '@playwright/test'

const e2ePort = process.env.E2E_PORT ?? '4173'

export default defineConfig({
  testDir: './e2e',
  // Reference screenshots: outside the usual validation, run by `pnpm test:visual`.
  testIgnore: process.env.E2E_VISUAL ? [] : ['**/visual.spec.ts'],
  // Vite compiles on first load and other checks run at the same time: a slow page is not a broken one.
  timeout: 60_000,
  expect: { timeout: 20_000 },
  // In CI: one result per test (failures stay readable if the time limit is exceeded) and one
  // retry, since the machine is much slower than that of a developer.
  reporter: process.env.CI ? 'list' : 'dot',
  retries: process.env.CI ? 1 : 0,
  // reducedMotion: the opening animations of dialogs must not distort position measurements.
  use: {
    baseURL: `http://127.0.0.1:${e2ePort}`,
    trace: 'on-first-retry',
    reducedMotion: 'reduce',
    // PWVIDEO=1 records a local browser run without adding video files to the repository.
    video: process.env.PWVIDEO === '1' ? 'on' : 'off',
  },
  webServer: {
    command: `pnpm dev --host 127.0.0.1 --port ${e2ePort}`,
    url: `http://127.0.0.1:${e2ePort}`,
    timeout: 60_000,
    reuseExistingServer: false,
    // The tests mock the API with routes: the proxy to the (absent) backend must stay off, however
    // Playwright is started.
    env: { E2E_MOCK_API: '1' },
  },
  projects: [
    // Tests made for one kind of screen are tagged @desktop or @mobile: they do not run elsewhere.
    { name: 'desktop', grepInvert: /@mobile/, use: { ...devices['Desktop Chrome'] } },
    { name: 'mobile', grepInvert: /@desktop/, use: { ...devices['Pixel 7'] } },
  ],
})
