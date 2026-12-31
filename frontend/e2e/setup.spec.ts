import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

const CODE = 'SETUPCODE'
const PASSWORD = 'a long enough password'

/** Simulated production instance, empty until its setup. */
async function mockInstance(page: Page, installed = false) {
  const state = { installed, signedIn: false, setup: null as Record<string, unknown> | null }
  await page.route('**/api/**', (route) => {
    const request = route.request()
    const { pathname } = new URL(request.url())
    if (!pathname.startsWith('/api/')) return route.continue()

    if (pathname === '/api/setup') {
      if (request.method() === 'GET') return route.fulfill({ json: { required: !state.installed } })
      const body = request.postDataJSON() as Record<string, unknown>
      if (state.installed) return route.fulfill({ status: 410, json: {} })
      if (body.code !== CODE) return route.fulfill({ status: 403, json: {} })
      state.setup = body
      state.installed = true
      return route.fulfill({ status: 204 })
    }
    if (!state.installed) return route.fulfill({ status: 503, json: {} })

    switch (pathname) {
      case '/api/auth/refresh':
        return state.signedIn
          ? route.fulfill({ json: { accessToken: 'e2e-access-token' } })
          : route.fulfill({ status: 401, json: {} })
      case '/api/auth/session':
        return route.fulfill({
          json: state.signedIn
            ? { authenticated: true, email: 'owner@girdra.test', role: 'owner' }
            : { authenticated: false },
        })
      case '/api/auth/password/login':
        state.signedIn = (request.postDataJSON() as { password: string }).password === PASSWORD
        return route.fulfill({ status: state.signedIn ? 200 : 401, json: { authenticated: true } })
      default:
        return route.fulfill({ json: [] })
    }
  })
  return state
}

async function fill(page: Page, code: string) {
  await page.getByLabel('Setup code').fill(code)
  await page.getByLabel('E-mail address').fill('owner@girdra.test')
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByLabel('Confirm the password').fill(PASSWORD)
}

test('an empty instance opens its setup, then the owner is signed in', async ({
  page,
  baseURL,
}) => {
  const state = await mockInstance(page)
  await page.goto('/listes')
  await expect(page).toHaveURL(/\/setup$/)
  await expect(page.getByLabel('Public address')).toHaveValue(baseURL ?? '')

  await fill(page, 'WRONG')
  await page.getByRole('button', { name: 'Create the owner account' }).click()
  await expect(page.getByTestId('setup-error')).toContainText('not the one in the API log')

  await page.getByLabel('Setup code').fill(CODE)
  await page.getByLabel('Add example items').click()
  await page.getByRole('button', { name: 'Create the owner account' }).click()
  await expect(page.getByRole('heading', { name: 'À faire aujourd’hui' })).toBeVisible()
  expect(state.setup).toEqual({
    code: CODE,
    email: 'owner@girdra.test',
    password: PASSWORD,
    publicAddress: baseURL,
    sampleData: true,
  })

  await page.goto('/setup')
  await expect(page).toHaveURL(/\/$/)
})

test('another public address leads to its own sign-in page', async ({ page }) => {
  await mockInstance(page)
  await page.route('https://tasks.example/**', (route) =>
    route.fulfill({ contentType: 'text/html', body: 'Sign-in page' }),
  )
  await page.goto('/')
  await fill(page, CODE)
  await page.getByLabel('Public address').fill('https://tasks.example')
  await expect(page.getByTestId('setup-other-address')).toBeVisible()
  await page.getByRole('button', { name: 'Create the owner account' }).click()
  await page.getByRole('button', { name: 'Go to sign-in' }).click()
  await expect(page).toHaveURL('https://tasks.example/connexion')
})

test('an installed instance has no setup screen', async ({ page }) => {
  await mockInstance(page, true)
  await page.goto('/setup')
  await expect(page).toHaveURL(/\/connexion$/)
})

test('the setup screen is accessible and fits the screen', async ({ page }) => {
  await mockInstance(page)
  await page.goto('/')
  await expect(page.getByRole('button', { name: 'Create the owner account' })).toBeVisible()
  const result = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .analyze()
  expect(result.violations.map(({ id, nodes }) => ({ id, html: nodes[0]?.html }))).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  )
})
