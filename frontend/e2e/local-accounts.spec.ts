import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

const PASSWORD = 'a long enough password'

/** Simulated instance, without an OIDC provider or an email server. */
async function mockInstance(page: Page, options: { signedIn?: boolean; redirectTo?: string } = {}) {
  const state = {
    signedIn: options.signedIn ?? false,
    password: PASSWORD,
    linkUsed: false,
    calls: [] as { path: string; body: Record<string, unknown> }[],
  }
  await page.route('**/api/**', (route) => {
    const request = route.request()
    const { pathname } = new URL(request.url())
    if (!pathname.startsWith('/api/')) return route.continue()
    const body = (request.method() === 'POST' ? (request.postDataJSON() ?? {}) : {}) as Record<
      string,
      unknown
    >
    if (request.method() === 'POST') state.calls.push({ path: pathname, body })

    switch (pathname) {
      case '/api/auth/refresh':
        return state.signedIn
          ? route.fulfill({ json: { accessToken: 'e2e-access-token' } })
          : route.fulfill({ status: 401, json: {} })
      case '/api/auth/session':
        return route.fulfill({
          json: state.signedIn
            ? { authenticated: true, email: 'owner@girdra.test', name: 'Alex', role: 'owner' }
            : { authenticated: false },
        })
      case '/api/auth/methods':
        return route.fulfill({
          json: {
            password: true,
            passkey: true,
            oidc: { enabled: false },
            passwordRecovery: false,
          },
        })
      case '/api/auth/password/login':
        if (body.password !== state.password) return route.fulfill({ status: 401, json: {} })
        state.signedIn = true
        return route.fulfill({
          json: options.redirectTo ? { redirectTo: options.redirectTo } : { authenticated: true },
        })
      case '/api/auth/password/link':
        return state.linkUsed
          ? route.fulfill({ status: 404, json: {} })
          : route.fulfill({
              json: {
                email: 'owner@girdra.test',
                purpose: 'recovery',
                expiresAt: '2027-01-01T10:00:00Z',
              },
            })
      case '/api/auth/password/redeem':
        state.linkUsed = true
        state.password = String(body.password)
        return route.fulfill({ status: 204 })
      case '/api/auth/password':
        if (request.method() === 'GET') return route.fulfill({ json: { configured: true } })
        state.password = String(body.newPassword)
        return route.fulfill({ status: 204 })
      case '/api/auth/passkeys':
        return route.fulfill({ json: { credentials: [] } })
      case '/api/v1/household/applications':
        return route.fulfill({ json: { applications: [] } })
      case '/api/v1/household/members':
        return route.fulfill({
          json:
            request.method() === 'POST'
              ? {
                  member: {
                    id: 'camille',
                    email: body.email,
                    name: 'camille',
                    role: 'member',
                    status: 'invited',
                    invitedAt: '2026-12-01T09:00:00Z',
                    version: 1,
                  },
                  mailSent: false,
                  mailDetail: 'No email server is configured.',
                  link: 'https://girdra.test/set-password#invitation',
                  linkExpiresAt: '2026-12-08T09:00:00Z',
                }
              : { members: [] },
        })
      default:
        return route.fulfill({ json: [] })
    }
  })
  return state
}

async function signIn(page: Page, password: string) {
  await page.getByLabel('Email address').fill('owner@girdra.test')
  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

test('signs in with a password, without an external provider', async ({ page }) => {
  await mockInstance(page)
  await page.goto('/login')

  await signIn(page, 'wrong password')
  await expect(page.getByRole('alert')).toContainText('Wrong email address or password.')
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByRole('button', { name: /Google/ })).toHaveCount(0)

  await signIn(page, PASSWORD)
  await expect(page.getByRole('heading', { name: 'To do today' })).toBeVisible()
})

test('resumes the authorization of an application after the password', async ({ page }) => {
  const returnTo = '/oauth/authorize?client_id=assistant&state=abc'
  // The session already exists: without a provider, the page still asks to sign in.
  const state = await mockInstance(page, { signedIn: true, redirectTo: returnTo })
  await page.route('**/oauth/authorize**', (route) =>
    route.fulfill({ status: 200, contentType: 'text/html', body: 'Authorization ready.' }),
  )
  await page.goto(`/login?returnTo=${encodeURIComponent(returnTo)}`)
  await signIn(page, PASSWORD)

  await expect(page).toHaveURL(/\/oauth\/authorize\?client_id=assistant&state=abc$/)
  expect(state.calls.find(({ path }) => path.endsWith('/login'))?.body).toMatchObject({ returnTo })
})

test('chooses a password from a personal link', async ({ page }) => {
  const state = await mockInstance(page)
  await page.goto('/set-password#secret-token')
  await expect(page.getByLabel('Email address')).toHaveValue('owner@girdra.test')
  await expect(page).toHaveURL(/\/set-password$/)

  await page.getByLabel('New password').fill('another long password')
  await page.getByLabel('Confirm the password').fill('another long password')
  await page.getByRole('button', { name: 'Save and sign in' }).click()
  await expect(page.getByRole('heading', { name: 'To do today' })).toBeVisible()
  expect(state.calls.find(({ path }) => path.endsWith('/redeem'))?.body).toEqual({
    token: 'secret-token',
    password: 'another long password',
  })

  await page.goto('/set-password#secret-token')
  await expect(page.getByTestId('password-link-invalid')).toBeVisible()
})

test('changes the password from “My account”', async ({ page }) => {
  const state = await mockInstance(page, { signedIn: true })
  await page.goto('/settings/account')
  await expect(page.getByRole('heading', { level: 1, name: 'My account' })).toBeVisible()

  await page.getByLabel('Current password').fill(PASSWORD)
  await page.getByLabel('New password', { exact: true }).fill('another long password')
  await page.getByLabel('Confirm the new password').fill('another long password')
  await page.getByRole('button', { name: 'Change the password' }).click()
  await expect(page.getByText('Your other sessions are closed.')).toBeVisible()
  expect(state.password).toBe('another long password')
})

test('gives an invitation link to copy without an email server @desktop', async ({
  page,
  context,
}) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await mockInstance(page, { signedIn: true })
  await page.goto('/settings/members')
  await page.getByRole('button', { name: 'Invite a member' }).click()
  const dialog = page.getByRole('dialog', { name: 'Invite a member' })
  await dialog.getByLabel('Email address').fill('camille@girdra.test')
  await dialog.getByRole('button', { name: 'Invite' }).click()

  const notice = page.getByTestId('password-link')
  await expect(notice).toContainText('camille@girdra.test')
  await notice.getByRole('button', { name: 'Copy the link' }).click()
  await expect(notice.getByText('Link copied')).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(
    'https://girdra.test/set-password#invitation',
  )
})

for (const [path, ready] of [
  ['/login', 'Sign in'],
  ['/set-password#secret-token', 'Save and sign in'],
  ['/settings/account', 'Change the password'],
] as const) {
  test(`accessibility of ${path.split('#')[0]}`, async ({ page }) => {
    await mockInstance(page, { signedIn: path.startsWith('/settings') })
    await page.goto(path)
    await expect(page.getByRole('button', { name: ready })).toBeVisible()
    const result = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
      .analyze()
    expect(result.violations.map(({ id, nodes }) => ({ id, html: nodes[0]?.html }))).toEqual([])
  })
}
