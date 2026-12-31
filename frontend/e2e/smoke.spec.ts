import { selectDropdown } from './support/dropdown'
import { expect, test, type Route } from '@playwright/test'
import { mockApp } from './support/lists'

const signInMethods = (oidc: { enabled: boolean; name?: string }) => ({
  password: true,
  passkey: true,
  passwordRecovery: false,
  oidc,
})

const json = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })

test('redirects a missing session to the sign-in', async ({ page }) => {
  let refreshRequests = 0
  let sessionRequests = 0

  await page.route('**/api/**', async (route) => {
    const { pathname } = new URL(route.request().url())
    if (!pathname.startsWith('/api/')) return route.continue()
    if (pathname === '/api/auth/refresh') {
      refreshRequests++
      return json(route, {}, 401)
    }
    if (pathname === '/api/auth/session') {
      sessionRequests++
      return json(route, { authenticated: false }, 401)
    }
    if (pathname === '/api/auth/methods') return json(route, signInMethods({ enabled: false }))
    return json(route, { detail: `E2E route without a mock: ${pathname}` }, 501)
  })

  await page.goto('/')

  await expect.poll(() => refreshRequests).toBe(1)
  await expect.poll(() => sessionRequests).toBe(1)
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByRole('heading', { name: 'Welcome' })).toBeVisible()
  await expect(page.getByLabel('Email address')).toBeVisible()
  await expect(page.getByLabel('Password')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Continue with a passkey' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Continue with Google' })).toHaveCount(0)
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
})

test('signs in with a passkey then resumes the OIDC return of Chores', async ({ page }) => {
  const returnTo = '/oauth/oidc/authorize?client_id=chores&state=state-123'
  let loginPayload: Record<string, unknown> | undefined
  let assertionPayload: Record<string, unknown> | undefined
  await page.addInitScript(() => {
    const bytes = (...values: number[]) => Uint8Array.from(values).buffer
    Object.defineProperty(window, 'PublicKeyCredential', {
      configurable: true,
      value: class PublicKeyCredential {},
    })
    Object.defineProperty(navigator, 'credentials', {
      configurable: true,
      value: {
        get: async () => ({
          id: 'discoverable-credential',
          rawId: bytes(1, 2, 3),
          type: 'public-key',
          authenticatorAttachment: 'platform',
          response: {
            clientDataJSON: bytes(4, 5),
            authenticatorData: bytes(6, 7),
            signature: bytes(8, 9),
            userHandle: bytes(10, 11),
          },
          getClientExtensionResults: () => ({}),
        }),
      },
    })
  })
  await page.route('**/api/auth/passkeys/login/options', async (route) => {
    loginPayload = route.request().postDataJSON() as Record<string, unknown>
    return json(route, {
      challengeId: 'challenge-oidc',
      challenge: 'AQID',
      rpId: 'girdra.test',
      timeout: 60_000,
      userVerification: 'required',
    })
  })
  await page.route('**/api/auth/passkeys/login/verify', async (route) => {
    assertionPayload = route.request().postDataJSON() as Record<string, unknown>
    return json(route, { redirectTo: returnTo })
  })
  await page.route('**/oauth/oidc/authorize**', (route) =>
    route.fulfill({ status: 200, contentType: 'text/html', body: 'OIDC authorization ready.' }),
  )

  await page.goto(`/login?returnTo=${encodeURIComponent(returnTo)}`)
  await page.getByRole('button', { name: 'Continue with a passkey' }).click()

  await expect(page).toHaveURL(/\/oauth\/oidc\/authorize\?client_id=chores&state=state-123$/)
  expect(loginPayload).toEqual({ returnTo })
  expect(assertionPayload).toMatchObject({
    challengeId: 'challenge-oidc',
    credential: {
      rawId: 'AQID',
      response: {
        clientDataJSON: 'BAU',
        authenticatorData: 'Bgc',
        signature: 'CAk',
        userHandle: 'Cgs',
      },
    },
  })
})

test('keeps the OIDC return when the person chooses Google', async ({ page }) => {
  const returnTo = '/oauth/oidc/authorize?client_id=chores&state=google-state'
  let loginURL = ''
  await page.route('**/api/auth/methods', (route) =>
    json(route, signInMethods({ enabled: true, name: 'Google' })),
  )
  await page.route('**/api/auth/login**', async (route) => {
    loginURL = route.request().url()
    return route.fulfill({
      status: 200,
      contentType: 'text/html',
      body: 'Simulated Google redirect.',
    })
  })

  await page.goto(`/login?returnTo=${encodeURIComponent(returnTo)}`)
  await page.getByRole('button', { name: 'Continue with Google' }).click()

  await expect(page).toHaveURL(/\/api\/auth\/login\?returnTo=/)
  expect(new URL(loginURL).searchParams.get('returnTo')).toBe(returnTo)
})

test('redirects after a protected 401 and a refused refresh without looping', async ({ page }) => {
  let refreshRequests = 0
  let listRequests = 0

  await page.route('**/api/**', async (route) => {
    const { pathname } = new URL(route.request().url())
    if (!pathname.startsWith('/api/')) return route.continue()
    if (pathname === '/api/auth/refresh') {
      refreshRequests++
      return refreshRequests === 1
        ? json(route, { accessToken: 'e2e-access-token' })
        : json(route, {}, 401)
    }
    if (pathname === '/api/auth/session') {
      return json(route, { authenticated: true, email: 'e2e@girdra.test', name: 'E2E' })
    }
    if (pathname === '/api/v1/lists') {
      listRequests++
      return json(route, {}, 401)
    }
    return json(route, { detail: `E2E route without a mock: ${pathname}` }, 501)
  })

  await page.goto('/lists?listId=list-1')

  await expect.poll(() => listRequests).toBe(1)
  await expect.poll(() => refreshRequests).toBe(2)
  await expect(page).toHaveURL(/\/login\?returnTo=\/$/)
  await expect(page.getByRole('heading', { name: 'Welcome' })).toBeVisible()
})

test('goes to the lists from the home page and the palette', async ({ page }) => {
  await mockApp(page)
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'To do today' })).toBeVisible()
  await page
    .getByRole('button', { name: /command palette|Search or run/ })
    .last()
    .click()
  const palette = page.getByRole('dialog', { name: 'Search for an action' })
  await palette.getByLabel('Search for an action').fill('spaces and lists')
  await palette.getByRole('option', { name: /Spaces and lists/ }).click()
  await expect(page).toHaveURL(/\/lists/)
})

test('loads the generic commands persisted by list in the palette', async ({ page }) => {
  await mockApp(page)
  await page.route('**/api/v1/lists**', (route) =>
    json(route, [
      {
        id: 'list-orders',
        ownerId: 'e2e@girdra.test',
        name: 'Configured list',
        domain: 'tasks',
        visibility: 'private',
        version: 3,
        commands: [{ id: 'open', label: 'Open my configured list', kind: 'open-list' }],
      },
    ]),
  )
  await page.goto('/')
  await page
    .getByRole('button', { name: /command palette|Search or run/ })
    .last()
    .click()
  const palette = page.getByRole('dialog', { name: 'Search for an action' })
  await expect(palette.getByRole('option', { name: /Open my configured list/ })).toBeVisible()
  await palette.getByRole('option', { name: /Open my configured list/ }).click()
  await expect(page).toHaveURL(/\/lists\?listId=list-orders(?:&|$)/)
})

test('configures, disables and archives a generic command with its shortcut', async ({ page }) => {
  await mockApp(page)
  let version = 2
  let commands: Array<Record<string, unknown>> = []
  const list = () => ({
    id: 'list-config',
    ownerId: 'e2e@girdra.test',
    name: 'Configured list',
    domain: 'tasks',
    description: '',
    icon: '',
    color: '',
    visibility: 'private',
    version,
    commands,
  })
  await page.route('**/api/v1/lists**', async (route) => {
    if (route.request().method() === 'PUT') {
      const body = route.request().postDataJSON() as { version: number; commands: typeof commands }
      if (body.version !== version) return json(route, { detail: 'outdated version' }, 409)
      commands = body.commands
      version++
      return json(route, list())
    }
    return json(route, [list()])
  })
  await page.goto('/lists')
  await page.getByRole('button', { name: 'Settings' }).click()
  await page.getByRole('button', { name: 'Add a command' }).click()
  const form = page.getByRole('form', { name: 'Configure a command' })
  await form.getByLabel('Command name').fill('Open this list')
  await selectDropdown(form.getByLabel('Allowed action'), 'open-list')
  await form.getByLabel('Shortcut (optional)').fill('Alt+L')
  await form.getByRole('button', { name: 'Save the command' }).click()
  await expect(page.getByText('Open this list')).toBeVisible()
  await expect(page.getByText(/alt\+l/)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: 'List settings' })).toBeHidden()
  await page
    .getByRole('button', { name: /command palette|Search or run/ })
    .last()
    .click()
  const palette = page.getByRole('dialog', { name: 'Search for an action' })
  await palette.getByLabel('Search for an action').fill('open this list')
  await palette.getByRole('option', { name: /Open this list/ }).click()
  await expect(page).toHaveURL(/\/lists\?listId=list-config/)
  await page.goBack()
  await page.getByRole('button', { name: 'Settings' }).click()
  await expect(page.getByRole('button', { name: 'Turn off' })).toBeVisible()
  await page.getByRole('button', { name: 'Turn off' }).click()
  await expect(page.getByText(/· Off/)).toBeVisible()
  await page.getByRole('button', { name: 'Turn on', exact: true }).click()
  await page.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText(/· Off/)).toBeVisible()
  expect(commands).toEqual([
    expect.objectContaining({
      id: expect.any(String),
      label: 'Open this list',
      kind: 'open-list',
      shortcut: 'alt+l',
      archived: true,
    }),
  ])
})

test('does not offer an inherited multi-list view in the views bar', async ({ page }) => {
  await mockApp(page)
  await page.route('**/api/v1/lists**', (route) =>
    json(route, [
      {
        id: 'list-one',
        ownerId: 'e2e@girdra.test',
        name: 'List one',
        domain: 'tasks',
        visibility: 'private',
        version: 1,
      },
    ]),
  )
  await page.route('**/api/v1/items**', (route) => json(route, []))
  await page.route('**/api/v1/saved-views', (route) =>
    json(route, [
      {
        id: 'legacy-multi',
        name: 'Old multi-list view',
        configuration: {
          kind: 'table',
          listIds: ['list-one', 'list-two'],
          columns: [{ field: 'title' }],
          filters: [],
          sorts: [],
          density: 'comfortable',
        },
      },
    ]),
  )
  await page.route('**/api/v1/dashboards', (route) => json(route, []))
  await page.goto('/lists')
  const tabs = page.getByRole('tablist', { name: 'List views' })
  await expect(tabs.getByRole('tab')).toHaveText(['List', 'Board', 'Table'])
})
