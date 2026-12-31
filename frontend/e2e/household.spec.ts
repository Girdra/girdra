import { expect, test, type Page } from '@playwright/test'

/** Utilisateurs : invitation, accès partagé et refus d'une adresse non autorisée. */
type Session = { role: string; email: string; name: string; picture?: string }

/** Routes qu'un membre peut appeler : le reflet de `memberRoutes` côté serveur. */
const MEMBER_ROUTES = [
  /^GET \/api\/v1\/(spaces|folders|lists|fields|saved-views|task-types|search|items|item-prefixes)$/,
  /^GET \/api\/v1\/(spaces|folders)\/[^/]+$/,
  /^(GET|PUT) \/api\/v1\/items\/[^/]+$/,
  /^POST \/api\/v1\/items$/,
  /^GET \/api\/v1\/items\/by-public-id\/[^/]+$/,
  /^POST \/api\/v1\/items\/[^/]+\/(complete|archive|restore|comments)$/,
  /^GET \/api\/v1\/items\/[^/]+\/(comments|assignees)$/,
  /^GET \/api\/v1\/household\/members$/,
  /^(GET|PUT) \/api\/v1\/(apps|inbox)\/preferences$/,
  /^GET \/api\/v1\/notifications$/,
  /^POST \/api\/v1\/notifications\//,
  /^(GET|POST) \/api\/v1\/notification-subscriptions/,
]

const space = { id: 's1', name: 'Maison', slug: '', order: 0, version: 1 }
const list = {
  id: 'l1',
  name: 'Courses',
  slug: '',
  ownerId: 'owner@girdra.test',
  description: '',
  domain: 'personal',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  capability: 'managed',
  statuses: [],
  spaceId: 's1',
  folderId: '',
  order: 0,
  version: 1,
}
const item = {
  id: 'i1',
  publicId: 'HS-1',
  listId: 'l1',
  type: 'task',
  title: 'Lait',
  description: '',
  status: 'À faire',
  order: 0,
  depth: 0,
  isParent: false,
  fields: {},
  version: 1,
}

const savedView = {
  id: 'v1',
  name: 'À acheter',
  domain: 'personal',
  filters: {},
  sort: '',
  groupBy: '',
  density: 'comfortable',
  configuration: {
    kind: 'list',
    listIds: ['l1'],
    columns: [{ field: 'title' }],
    filters: [{ field: 'status', operator: 'in', values: ['À faire'] }],
    sorts: [],
    density: 'comfortable',
  },
  location: { level: 'list', id: 'l1' },
  pinned: true,
  protected: false,
  default: false,
  icon: '',
  order: 0,
  version: 1,
}

async function mockHousehold(
  page: Page,
  session: Session,
  shared: { access?: 'read' | 'edit' | 'views' } = {},
) {
  const members = [
    {
      id: 'owner',
      email: 'owner@girdra.test',
      name: 'Alex',
      role: 'owner',
      status: 'active',
      invitedAt: '2026-11-30T10:00:00Z',
      version: 1,
    },
  ]
  const grants: Record<string, unknown>[] = []
  const saved: Record<string, unknown>[] = []
  const comments: Record<string, unknown>[] = []
  const admin = session.role === 'owner' || session.role === 'admin'
  const sees = admin || Boolean(shared.access)
  const forbidden: string[] = []
  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const { pathname } = new URL(request.url())
    const call = `${request.method()} ${pathname}`
    // Le motif attrape aussi les modules Vite de `src/lib/api/` : seuls les appels d'API sont simulés.
    if (!pathname.startsWith('/api/')) return route.continue()
    if (pathname === '/api/auth/refresh') return route.fulfill({ json: { accessToken: 'e2e' } })
    if (pathname === '/api/auth/session')
      return route.fulfill({ json: { authenticated: true, ...session } })
    if (!admin && !MEMBER_ROUTES.some((pattern) => pattern.test(call))) {
      forbidden.push(call)
      return route.fulfill({ status: 403, json: { detail: 'Interdit' } })
    }
    const access = admin ? {} : { access: shared.access }
    // Une vue partagée seule ouvre ses éléments en lecture.
    const itemAccess = shared.access === 'views' ? { access: 'read' } : access
    if (pathname === '/api/v1/spaces') return route.fulfill({ json: sees ? [space] : [] })
    if (pathname === '/api/v1/lists')
      return route.fulfill({ json: sees ? [{ ...list, ...access }] : [] })
    if (pathname === '/api/v1/item-prefixes') return route.fulfill({ json: ['HS'] })
    if (pathname === '/api/v1/items')
      return route.fulfill({ json: sees ? [{ ...item, ...itemAccess }] : [] })
    if (pathname === '/api/v1/items/i1' && request.method() === 'PUT') {
      const body = request.postDataJSON() as Record<string, unknown>
      saved.push(body)
      return route.fulfill({
        json: { ...item, ...body, version: Number(body.version ?? 1) + 1, ...itemAccess },
      })
    }
    if (pathname === '/api/v1/items/i1/assignees')
      return route.fulfill({
        json: {
          candidates: [
            { memberId: 'owner', access: true },
            ...members
              .filter((member) => member.id !== 'owner')
              .map((member) => ({
                memberId: member.id,
                access: grants.some((grant) => grant.memberId === member.id),
              })),
          ],
        },
      })
    if (pathname === '/api/v1/items/i1/comments' && request.method() === 'GET')
      return route.fulfill({ json: { items: comments } })
    if (pathname === '/api/v1/items/i1/comments' && request.method() === 'POST') {
      const comment = {
        id: `c${comments.length + 1}`,
        itemId: 'i1',
        ownerId: 'owner@girdra.test',
        author: session.email,
        body: (request.postDataJSON() as { body: string }).body,
        version: 1,
        createdAt: '2026-12-03T09:00:00Z',
        updatedAt: '2026-12-03T09:00:00Z',
      }
      comments.push(comment)
      return route.fulfill({ json: comment })
    }
    if (pathname === '/api/v1/items/by-public-id/HS-1' || pathname === '/api/v1/items/i1')
      return route.fulfill({ json: { ...item, ...itemAccess } })
    if (pathname === '/api/v1/saved-views') return route.fulfill({ json: sees ? [savedView] : [] })
    if (pathname === '/api/v1/household/members' && request.method() === 'GET')
      return route.fulfill({ json: { members } })
    if (pathname === '/api/v1/household/members' && request.method() === 'POST') {
      const body = request.postDataJSON() as { email: string; role: string }
      const member = {
        id: `m${members.length}`,
        email: body.email,
        name: body.email.split('@')[0]!,
        role: body.role,
        status: 'invited',
        invitedAt: '2026-11-30T11:00:00Z',
        version: 1,
      }
      members.push(member)
      return route.fulfill({
        json: { member, mailSent: true, link: 'https://girdra.test/connexion' },
      })
    }
    if (pathname === '/api/v1/access/grants' && request.method() === 'GET')
      return route.fulfill({ json: { grants } })
    if (pathname === '/api/v1/access/grants' && request.method() === 'POST') {
      const grant = {
        id: `g${grants.length + 1}`,
        ...(request.postDataJSON() as Record<string, unknown>),
        inherited: false,
        version: 1,
        createdAt: '2026-12-01T09:00:00Z',
        updatedAt: '2026-12-01T09:00:00Z',
      }
      grants.push(grant)
      return route.fulfill({ json: grant })
    }
    if (pathname.startsWith('/api/v1/')) return route.fulfill({ json: [] })
    return route.fulfill({ json: {} })
  })
  return { forbidden, members, grants, saved, comments }
}

test('le propriétaire invite un utilisateur @bureau', async ({ page }) => {
  await mockHousehold(page, { role: 'owner', email: 'owner@girdra.test', name: 'Alex' })
  await page.goto('/parametres/utilisateurs')
  await expect(page.getByRole('heading', { level: 1, name: 'Utilisateurs' })).toBeVisible()
  await expect(page.getByTestId('user-entry')).toHaveCount(1)

  await page.getByRole('button', { name: 'Inviter un utilisateur' }).click()
  const dialog = page.getByRole('dialog', { name: 'Inviter un utilisateur' })
  await dialog.getByLabel('Adresse Google').fill('camille@girdra.test')
  await dialog.getByRole('button', { name: 'Inviter' }).click()

  await expect(page.getByText('Invitation envoyée à camille@girdra.test.')).toBeVisible()
  await expect(page.getByTestId('user-entry')).toHaveCount(2)
  await expect(page.getByTestId('user-entry').nth(1)).toContainText('Invité')
})

test('un utilisateur sans partage ne voit aucune liste et ne génère pas d’appel refusé', async ({
  page,
}) => {
  const { forbidden } = await mockHousehold(page, {
    role: 'member',
    email: 'camille@girdra.test',
    name: 'Camille',
  })
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'À faire aujourd’hui' })).toBeVisible()
  await expect(page.getByTestId('member-nothing-shared').first()).toBeAttached()
  await expect(page.getByRole('link', { name: 'Tableaux de bord' })).toHaveCount(0)
  expect(forbidden).toEqual([])
})

test('un membre en lecture seule consulte la liste partagée sans pouvoir la modifier @bureau', async ({
  page,
}) => {
  const { forbidden } = await mockHousehold(
    page,
    { role: 'member', email: 'camille@girdra.test', name: 'Camille' },
    { access: 'read' },
  )
  await page.goto('/espaces/s1/l1')
  await expect(page.getByRole('treeitem', { name: 'Courses' })).toBeVisible()
  await expect(page.getByText('Lait').first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Modifier la liste' })).toHaveCount(0)
  await expect(page.getByPlaceholder('+ Ajouter un élément...')).toHaveCount(0)

  await page.goto('/espaces/s1/l1?item=HS-1')
  await expect(page.getByRole('heading', { name: 'Description' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Pièces jointes' })).toHaveCount(0)
  expect(forbidden).toEqual([])
})

test('le propriétaire partage une liste avec un membre @bureau', async ({ page }) => {
  const { members } = await mockHousehold(page, {
    role: 'owner',
    email: 'owner@girdra.test',
    name: 'Alex',
  })
  members.push({
    id: 'camille',
    email: 'camille@girdra.test',
    name: 'Camille',
    role: 'member',
    status: 'active',
    invitedAt: '2026-11-30T11:00:00Z',
    version: 1,
  })
  await page.goto('/espaces/s1/l1')
  await page.getByRole('button', { name: 'Partager', exact: true }).click()
  await page.getByRole('button', { name: 'Partager avec un utilisateur…' }).click()

  const dialog = page.getByTestId('share-dialog')
  await expect(page.getByRole('dialog', { name: 'Partager « Courses »' })).toContainText(
    'Le membre voit toute la liste',
  )
  await dialog.getByRole('combobox', { name: 'Utilisateur' }).click()
  await page.getByRole('option', { name: 'Camille' }).click()
  await dialog.getByRole('combobox', { name: 'Droit' }).click()
  await page.getByRole('option', { name: 'Modification' }).click()
  await dialog.getByRole('button', { name: 'Partager' }).click()

  await expect(dialog.getByTestId('share-grant')).toHaveCount(1)
  await expect(dialog.getByTestId('share-grant')).toContainText('Camille')
})

test('un membre à qui seule une vue est partagée ne voit qu’elle @bureau', async ({ page }) => {
  const { forbidden } = await mockHousehold(
    page,
    { role: 'member', email: 'camille@girdra.test', name: 'Camille' },
    { access: 'views' },
  )
  await page.goto('/espaces/s1/l1')
  const tabs = page.getByRole('tablist', { name: 'Vues de la liste' }).getByRole('tab')
  await expect(tabs).toHaveCount(1)
  await expect(tabs.first()).toContainText('À acheter')
  await expect(page.getByText('Lait').first()).toBeVisible()
  await expect(page.getByPlaceholder('+ Ajouter un élément...')).toHaveCount(0)
  expect(forbidden).toEqual([])
})

test('le propriétaire partage une seule vue avec un membre @bureau', async ({ page }) => {
  await mockHousehold(page, { role: 'owner', email: 'owner@girdra.test', name: 'Alex' })
  await page.goto('/espaces/s1/l1')
  await page
    .getByRole('tablist', { name: 'Vues de la liste' })
    .getByRole('tab', { name: 'À acheter' })
    .click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Partager avec un utilisateur…' }).click()
  await expect(page.getByRole('dialog', { name: 'Partager « À acheter »' })).toContainText(
    'cette vue seule',
  )
})

test('le propriétaire partage un élément à un membre et le lui assigne @bureau', async ({
  page,
}) => {
  const { members, grants, saved } = await mockHousehold(page, {
    role: 'owner',
    email: 'owner@girdra.test',
    name: 'Alex',
  })
  members.push({
    id: 'camille',
    email: 'camille@girdra.test',
    name: 'Camille',
    role: 'member',
    status: 'active',
    invitedAt: '2026-11-30T11:00:00Z',
    version: 1,
  })
  await page.goto('/espaces/s1/l1?item=HS-1')
  await page.getByRole('button', { name: 'Assigné à : Personne' }).click()
  const picker = page.getByTestId('assignee-picker')
  await expect(picker).toContainText('Sans accès à l’élément')
  await picker.getByRole('button', { name: 'Partager l’élément et assigner' }).click()

  await expect(picker.getByRole('menuitemcheckbox', { name: 'Camille' })).toHaveAttribute(
    'aria-checked',
    'true',
  )
  expect(grants).toEqual([
    expect.objectContaining({
      memberId: 'camille',
      level: 'item',
      resourceId: 'i1',
      permission: 'edit',
    }),
  ])
  await expect.poll(() => saved.at(-1)?.assignees).toEqual(['camille'])
})

test('un commentaire mentionne un membre qui voit l’élément @bureau', async ({ page }) => {
  const { members, grants, comments } = await mockHousehold(page, {
    role: 'owner',
    email: 'owner@girdra.test',
    name: 'Alex',
  })
  const member = (id: string, name: string) => ({
    id,
    email: `${id}@girdra.test`,
    name,
    role: 'member',
    status: 'active',
    invitedAt: '2026-11-30T11:00:00Z',
    version: 1,
  })
  members.push(member('camille', 'Camille'), member('lea', 'Léa'))
  grants.push({ id: 'g1', memberId: 'camille', level: 'item', resourceId: 'i1' })
  await page.goto('/espaces/s1/l1?item=HS-1')
  await page
    .getByRole('tab', { name: 'Commentaires' })
    .or(page.getByRole('button', { name: 'Commentaires' }))
    .first()
    .click()

  const editor = page.getByRole('textbox', { name: 'Ajouter un commentaire Markdown' })
  await editor.click()
  await page.keyboard.type('Merci @')
  const suggestions = page.getByTestId('mention-suggestions')
  // Léa ne voit pas l'élément : elle n'est pas proposée.
  await expect(suggestions.getByRole('option')).toHaveCount(2)
  await expect(suggestions.getByRole('option', { name: 'Alex' })).toBeVisible()
  await expect(suggestions.getByRole('option', { name: 'Léa' })).toHaveCount(0)
  await page.keyboard.type('ca')
  await expect(suggestions.getByRole('option')).toHaveCount(1)
  await expect(suggestions.getByRole('option', { name: 'Camille' })).toHaveAttribute(
    'aria-selected',
    'true',
  )
  await expect(editor).toHaveAttribute('aria-activedescendant', /-0$/)
  await page.keyboard.press('Enter')
  await expect(suggestions).toBeHidden()
  await page.keyboard.type('pour le lait')
  await page.getByRole('button', { name: 'Commenter' }).click()

  await expect
    .poll(() => comments.at(-1)?.body)
    .toBe('Merci @[Camille](member:camille) pour le lait')
  const mention = page
    .getByRole('textbox', { name: 'Commentaire', exact: true })
    .getByTestId('mention')
  await expect(mention).toHaveText(/@Camille/)
})

test('une adresse non invitée voit pourquoi la connexion a échoué', async ({ page }) => {
  await page.route('**/api/**', (route) =>
    new URL(route.request().url()).pathname.startsWith('/api/')
      ? route.fulfill({ status: 401, json: {} })
      : route.continue(),
  )
  await page.goto('/connexion?erreur=non-invite')
  await expect(page.getByTestId('login-not-invited')).toContainText(
    'Cette adresse Google n’a pas accès à Girdra.',
  )
})
