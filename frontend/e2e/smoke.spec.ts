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

test('redirige une session absente vers la connexion', async ({ page }) => {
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
    return json(route, { detail: `Route E2E non simulée : ${pathname}` }, 501)
  })

  await page.goto('/')

  await expect.poll(() => refreshRequests).toBe(1)
  await expect.poll(() => sessionRequests).toBe(1)
  await expect(page).toHaveURL(/\/connexion$/)
  await expect(page.getByRole('heading', { name: 'Bienvenue' })).toBeVisible()
  await expect(page.getByLabel('Adresse e-mail')).toBeVisible()
  await expect(page.getByLabel('Mot de passe')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Continuer avec une clé d’accès' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Continuer avec Google' })).toHaveCount(0)
  await expect(page.locator('html')).toHaveAttribute('lang', 'fr')
})

test('connecte par passkey puis reprend le retour OIDC de Chores', async ({ page }) => {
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
    route.fulfill({ status: 200, contentType: 'text/html', body: 'Autorisation OIDC prête.' }),
  )

  await page.goto(`/connexion?returnTo=${encodeURIComponent(returnTo)}`)
  await page.getByRole('button', { name: 'Continuer avec une clé d’accès' }).click()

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

test('conserve le retour OIDC quand la personne choisit Google', async ({ page }) => {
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
      body: 'Redirection Google simulée.',
    })
  })

  await page.goto(`/connexion?returnTo=${encodeURIComponent(returnTo)}`)
  await page.getByRole('button', { name: 'Continuer avec Google' }).click()

  await expect(page).toHaveURL(/\/api\/auth\/login\?returnTo=/)
  expect(new URL(loginURL).searchParams.get('returnTo')).toBe(returnTo)
})

test('redirige après un 401 protégé et un refresh refusé sans boucler', async ({ page }) => {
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
    return json(route, { detail: `Route E2E non simulée : ${pathname}` }, 501)
  })

  await page.goto('/listes?listId=list-1')

  await expect.poll(() => listRequests).toBe(1)
  await expect.poll(() => refreshRequests).toBe(2)
  await expect(page).toHaveURL(/\/connexion\?returnTo=\/$/)
  await expect(page.getByRole('heading', { name: 'Bienvenue' })).toBeVisible()
})

test('navigue vers les listes depuis l’accueil et la palette', async ({ page }) => {
  await mockApp(page)
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'À faire aujourd’hui' })).toBeVisible()
  await page
    .getByRole('button', { name: /palette de commandes|Rechercher ou commander/ })
    .last()
    .click()
  const palette = page.getByRole('dialog', { name: 'Rechercher une action' })
  await palette.getByLabel('Rechercher une action').fill('espaces et listes')
  await palette.getByRole('option', { name: /Espaces et listes/ }).click()
  await expect(page).toHaveURL(/\/listes/)
})

test('charge les commandes génériques persistées par liste dans la palette', async ({ page }) => {
  await mockApp(page)
  await page.route('**/api/v1/lists**', (route) =>
    json(route, [
      {
        id: 'list-commandes',
        ownerId: 'e2e@girdra.test',
        name: 'Liste configurée',
        domain: 'tasks',
        visibility: 'private',
        version: 3,
        commands: [{ id: 'ouvrir', label: 'Ouvrir ma liste configurée', kind: 'open-list' }],
      },
    ]),
  )
  await page.goto('/')
  await page
    .getByRole('button', { name: /palette de commandes|Rechercher ou commander/ })
    .last()
    .click()
  const palette = page.getByRole('dialog', { name: 'Rechercher une action' })
  await expect(palette.getByRole('option', { name: /Ouvrir ma liste configurée/ })).toBeVisible()
  await palette.getByRole('option', { name: /Ouvrir ma liste configurée/ }).click()
  await expect(page).toHaveURL(/\/listes\?listId=list-commandes(?:&|$)/)
})

test('configure, désactive et archive une commande générique avec son raccourci', async ({
  page,
}) => {
  await mockApp(page)
  let version = 2
  let commands: Array<Record<string, unknown>> = []
  const list = () => ({
    id: 'list-config',
    ownerId: 'e2e@girdra.test',
    name: 'Liste configurée',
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
      if (body.version !== version) return json(route, { detail: 'version périmée' }, 409)
      commands = body.commands
      version++
      return json(route, list())
    }
    return json(route, [list()])
  })
  await page.goto('/listes')
  await page.getByRole('button', { name: 'Réglages' }).click()
  await page.getByRole('button', { name: 'Ajouter une commande' }).click()
  const form = page.getByRole('form', { name: 'Configurer une commande' })
  await form.getByLabel('Nom de la commande').fill('Ouvrir cette liste')
  await selectDropdown(form.getByLabel('Action autorisée'), 'open-list')
  await form.getByLabel('Raccourci (facultatif)').fill('Alt+L')
  await form.getByRole('button', { name: 'Enregistrer la commande' }).click()
  await expect(page.getByText('Ouvrir cette liste')).toBeVisible()
  await expect(page.getByText(/alt\+l/)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: 'Réglages de la liste' })).toBeHidden()
  await page
    .getByRole('button', { name: /palette de commandes|Rechercher ou commander/ })
    .last()
    .click()
  const palette = page.getByRole('dialog', { name: 'Rechercher une action' })
  await palette.getByLabel('Rechercher une action').fill('ouvrir cette liste')
  await palette.getByRole('option', { name: /Ouvrir cette liste/ }).click()
  await expect(page).toHaveURL(/\/listes\?listId=list-config/)
  await page.goBack()
  await page.getByRole('button', { name: 'Réglages' }).click()
  await expect(page.getByRole('button', { name: 'Désactiver' })).toBeVisible()
  await page.getByRole('button', { name: 'Désactiver' }).click()
  await expect(page.getByText(/Désactivée/)).toBeVisible()
  await page.getByRole('button', { name: 'Activer', exact: true }).click()
  await page.getByRole('button', { name: 'Supprimer' }).click()
  await expect(page.getByText(/Désactivée/)).toBeVisible()
  expect(commands).toEqual([
    expect.objectContaining({
      id: expect.any(String),
      label: 'Ouvrir cette liste',
      kind: 'open-list',
      shortcut: 'alt+l',
      archived: true,
    }),
  ])
})

test('ne propose pas dans la barre de vues une vue multi-listes héritée', async ({ page }) => {
  await mockApp(page)
  await page.route('**/api/v1/lists**', (route) =>
    json(route, [
      {
        id: 'list-one',
        ownerId: 'e2e@girdra.test',
        name: 'Liste une',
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
        name: 'Vue multi-listes historique',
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
  await page.goto('/listes')
  const tabs = page.getByRole('tablist', { name: 'Vues de la liste' })
  await expect(tabs.getByRole('tab')).toHaveText(['Liste', 'Board', 'Tableau'])
})
