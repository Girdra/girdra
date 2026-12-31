import { defineConfig, devices } from '@playwright/test'

const e2ePort = process.env.E2E_PORT ?? '4173'

export default defineConfig({
  testDir: './e2e',
  // Captures de référence : hors de la validation courante, lancées par `pnpm test:visual`.
  testIgnore: process.env.E2E_VISUAL ? [] : ['**/visual.spec.ts'],
  // Vite compiles on first load and other checks run at the same time: a slow page is not a broken one.
  timeout: 60_000,
  expect: { timeout: 20_000 },
  // En CI : un résultat par test (les échecs restent lisibles si le temps imparti est dépassé) et une
  // nouvelle tentative, la machine étant bien plus lente que celle d'un développeur.
  reporter: process.env.CI ? 'list' : 'dot',
  retries: process.env.CI ? 1 : 0,
  // reducedMotion : les animations d'ouverture des fenêtres ne doivent pas fausser les mesures de position.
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
    // Les tests mockent l'API par routes : le proxy vers le backend (absent) doit rester désactivé,
    // quelle que soit la façon dont Playwright est lancé.
    env: { E2E_MOCK_API: '1' },
  },
  projects: [
    // Les tests propres à un type d'écran portent @bureau ou @mobile : ils ne sont pas lancés ailleurs.
    { name: 'bureau', grepInvert: /@mobile/, use: { ...devices['Desktop Chrome'] } },
    { name: 'mobile', grepInvert: /@bureau/, use: { ...devices['Pixel 7'] } },
  ],
})
