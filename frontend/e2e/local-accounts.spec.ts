import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

const PASSWORD = 'a long enough password'

/** Instance simulée, sans fournisseur OIDC ni serveur d'e-mails. */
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
                  mailDetail: 'Aucun serveur d’envoi d’e-mails n’est configuré.',
                  link: 'https://girdra.test/mot-de-passe#invitation',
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
  await page.getByLabel('Adresse e-mail').fill('owner@girdra.test')
  await page.getByLabel('Mot de passe').fill(password)
  await page.getByRole('button', { name: 'Se connecter' }).click()
}

test('connecte avec un mot de passe, sans fournisseur externe', async ({ page }) => {
  await mockInstance(page)
  await page.goto('/connexion')

  await signIn(page, 'wrong password')
  await expect(page.getByRole('alert')).toContainText('Adresse e-mail ou mot de passe incorrect.')
  await expect(page).toHaveURL(/\/connexion$/)
  await expect(page.getByRole('button', { name: /Google/ })).toHaveCount(0)

  await signIn(page, PASSWORD)
  await expect(page.getByRole('heading', { name: 'À faire aujourd’hui' })).toBeVisible()
})

test('reprend l’autorisation d’une application après le mot de passe', async ({ page }) => {
  const returnTo = '/oauth/authorize?client_id=assistant&state=abc'
  // La session existe déjà : sans fournisseur, la page demande quand même de s'identifier.
  const state = await mockInstance(page, { signedIn: true, redirectTo: returnTo })
  await page.route('**/oauth/authorize**', (route) =>
    route.fulfill({ status: 200, contentType: 'text/html', body: 'Autorisation prête.' }),
  )
  await page.goto(`/connexion?returnTo=${encodeURIComponent(returnTo)}`)
  await signIn(page, PASSWORD)

  await expect(page).toHaveURL(/\/oauth\/authorize\?client_id=assistant&state=abc$/)
  expect(state.calls.find(({ path }) => path.endsWith('/login'))?.body).toMatchObject({ returnTo })
})

test('choisit un mot de passe depuis un lien personnel', async ({ page }) => {
  const state = await mockInstance(page)
  await page.goto('/mot-de-passe#secret-token')
  await expect(page.getByLabel('Adresse e-mail')).toHaveValue('owner@girdra.test')
  await expect(page).toHaveURL(/\/mot-de-passe$/)

  await page.getByLabel('Nouveau mot de passe').fill('another long password')
  await page.getByLabel('Confirmer le mot de passe').fill('another long password')
  await page.getByRole('button', { name: 'Enregistrer et se connecter' }).click()
  await expect(page.getByRole('heading', { name: 'À faire aujourd’hui' })).toBeVisible()
  expect(state.calls.find(({ path }) => path.endsWith('/redeem'))?.body).toEqual({
    token: 'secret-token',
    password: 'another long password',
  })

  await page.goto('/mot-de-passe#secret-token')
  await expect(page.getByTestId('password-link-invalid')).toBeVisible()
})

test('change le mot de passe depuis « Mon compte »', async ({ page }) => {
  const state = await mockInstance(page, { signedIn: true })
  await page.goto('/parametres/compte')
  await expect(page.getByRole('heading', { level: 1, name: 'Mon compte' })).toBeVisible()

  await page.getByLabel('Mot de passe actuel').fill(PASSWORD)
  await page.getByLabel('Nouveau mot de passe', { exact: true }).fill('another long password')
  await page.getByLabel('Confirmer le nouveau mot de passe').fill('another long password')
  await page.getByRole('button', { name: 'Changer le mot de passe' }).click()
  await expect(page.getByText('Vos autres sessions sont fermées.')).toBeVisible()
  expect(state.password).toBe('another long password')
})

test('donne un lien d’invitation à copier sans serveur d’e-mails @bureau', async ({
  page,
  context,
}) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await mockInstance(page, { signedIn: true })
  await page.goto('/parametres/utilisateurs')
  await page.getByRole('button', { name: 'Inviter un utilisateur' }).click()
  const dialog = page.getByRole('dialog', { name: 'Inviter un utilisateur' })
  await dialog.getByLabel('Adresse e-mail').fill('camille@girdra.test')
  await dialog.getByRole('button', { name: 'Inviter' }).click()

  const notice = page.getByTestId('password-link')
  await expect(notice).toContainText('camille@girdra.test')
  await notice.getByRole('button', { name: 'Copier le lien' }).click()
  await expect(notice.getByText('Lien copié')).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(
    'https://girdra.test/mot-de-passe#invitation',
  )
})

for (const [path, ready] of [
  ['/connexion', 'Se connecter'],
  ['/mot-de-passe#secret-token', 'Enregistrer et se connecter'],
  ['/parametres/compte', 'Changer le mot de passe'],
] as const) {
  test(`accessibilité de ${path.split('#')[0]}`, async ({ page }) => {
    await mockInstance(page, { signedIn: path.startsWith('/parametres') })
    await page.goto(path)
    await expect(page.getByRole('button', { name: ready })).toBeVisible()
    const result = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
      .analyze()
    expect(result.violations.map(({ id, nodes }) => ({ id, html: nodes[0]?.html }))).toEqual([])
  })
}
