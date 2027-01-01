import { expect, test, type Page } from '@playwright/test'

/** Members: invitation, shared access and refusal of an address that is not allowed. */
type Session = { role: string; email: string; name: string; picture?: string }

/** Routes a member can call: the mirror of `memberRoutes` on the server. */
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

const space = { id: 's1', name: 'Home', slug: '', order: 0, version: 1 }
const list = {
  id: 'l1',
  name: 'Groceries',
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
  title: 'Milk',
  description: '',
  status: 'To do',
  order: 0,
  depth: 0,
  isParent: false,
  fields: {},
  version: 1,
}

const savedView = {
  id: 'v1',
  name: 'To buy',
  domain: 'personal',
  filters: {},
  sort: '',
  groupBy: '',
  density: 'comfortable',
  configuration: {
    kind: 'list',
    listIds: ['l1'],
    columns: [{ field: 'title' }],
    filters: [{ field: 'status', operator: 'in', values: ['To do'] }],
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
    // The pattern also catches the Vite modules of `src/lib/api/`: only the API calls are
    // simulated.
    if (!pathname.startsWith('/api/')) return route.continue()
    if (pathname === '/api/auth/refresh') return route.fulfill({ json: { accessToken: 'e2e' } })
    if (pathname === '/api/auth/session')
      return route.fulfill({ json: { authenticated: true, ...session } })
    // The public routes answer anyone, members included.
    if (pathname === '/api/public/v1/host') return route.fulfill({ json: { portal: false } })
    if (!admin && !MEMBER_ROUTES.some((pattern) => pattern.test(call))) {
      forbidden.push(call)
      return route.fulfill({ status: 403, json: { detail: 'Forbidden' } })
    }
    const access = admin ? {} : { access: shared.access }
    // A view shared on its own opens its items as read only.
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
        json: { member, mailSent: true, link: 'https://girdra.test/login' },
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

test('the owner invites a member @desktop', async ({ page }) => {
  await mockHousehold(page, { role: 'owner', email: 'owner@girdra.test', name: 'Alex' })
  await page.goto('/settings/members')
  await expect(page.getByRole('heading', { level: 1, name: 'Members' })).toBeVisible()
  await expect(page.getByTestId('user-entry')).toHaveCount(1)

  await page.getByRole('button', { name: 'Invite a member' }).click()
  const dialog = page.getByRole('dialog', { name: 'Invite a member' })
  await dialog.getByLabel('Email address').fill('camille@girdra.test')
  await dialog.getByRole('button', { name: 'Invite' }).click()

  await expect(page.getByText('Invitation sent to camille@girdra.test.')).toBeVisible()
  await expect(page.getByTestId('user-entry')).toHaveCount(2)
  await expect(page.getByTestId('user-entry').nth(1)).toContainText('Invited')
})

test('a member without any share sees no list and triggers no refused call', async ({ page }) => {
  const { forbidden } = await mockHousehold(page, {
    role: 'member',
    email: 'camille@girdra.test',
    name: 'Camille',
  })
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'To do today' })).toBeVisible()
  await expect(page.getByTestId('member-nothing-shared').first()).toBeAttached()
  await expect(page.getByRole('link', { name: 'Dashboards' })).toHaveCount(0)
  expect(forbidden).toEqual([])
})

test('a read-only member opens the shared list without being able to change it @desktop', async ({
  page,
}) => {
  const { forbidden } = await mockHousehold(
    page,
    { role: 'member', email: 'camille@girdra.test', name: 'Camille' },
    { access: 'read' },
  )
  await page.goto('/spaces/s1/l1')
  await expect(page.getByRole('treeitem', { name: 'Groceries' })).toBeVisible()
  await expect(page.getByText('Milk').first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Edit the list' })).toHaveCount(0)
  await expect(page.getByPlaceholder('+ Add an item...')).toHaveCount(0)

  await page.goto('/spaces/s1/l1?item=HS-1')
  await expect(page.getByRole('heading', { name: 'Description' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Attachments' })).toHaveCount(0)
  expect(forbidden).toEqual([])
})

test('the owner shares a list with a member @desktop', async ({ page }) => {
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
  await page.goto('/spaces/s1/l1')
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  await page.getByRole('button', { name: 'Share with a member…' }).click()

  const dialog = page.getByTestId('share-dialog')
  await expect(page.getByRole('dialog', { name: 'Share “Groceries”' })).toContainText(
    'The member sees the whole list',
  )
  await dialog.getByRole('combobox', { name: 'Member' }).click()
  await page.getByRole('option', { name: 'Camille' }).click()
  await dialog.getByRole('combobox', { name: 'Permission' }).click()
  await page.getByRole('option', { name: 'Can edit' }).click()
  await dialog.getByRole('button', { name: 'Share' }).click()

  await expect(dialog.getByTestId('share-grant')).toHaveCount(1)
  await expect(dialog.getByTestId('share-grant')).toContainText('Camille')
})

test('a member who is given a single view sees nothing else @desktop', async ({ page }) => {
  const { forbidden } = await mockHousehold(
    page,
    { role: 'member', email: 'camille@girdra.test', name: 'Camille' },
    { access: 'views' },
  )
  await page.goto('/spaces/s1/l1')
  const tabs = page.getByRole('tablist', { name: 'List views' }).getByRole('tab')
  await expect(tabs).toHaveCount(1)
  await expect(tabs.first()).toContainText('To buy')
  await expect(page.getByText('Milk').first()).toBeVisible()
  await expect(page.getByPlaceholder('+ Add an item...')).toHaveCount(0)
  expect(forbidden).toEqual([])
})

test('the owner shares a single view with a member @desktop', async ({ page }) => {
  await mockHousehold(page, { role: 'owner', email: 'owner@girdra.test', name: 'Alex' })
  await page.goto('/spaces/s1/l1')
  await page
    .getByRole('tablist', { name: 'List views' })
    .getByRole('tab', { name: 'To buy' })
    .click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Share with a member…' }).click()
  await expect(page.getByRole('dialog', { name: 'Share “To buy”' })).toContainText(
    'only sees this view',
  )
})

test('the owner shares an item with a member and assigns it to them @desktop', async ({ page }) => {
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
  await page.goto('/spaces/s1/l1?item=HS-1')
  await page.getByRole('button', { name: 'Assigned to: Nobody' }).click()
  const picker = page.getByTestId('assignee-picker')
  await expect(picker).toContainText('No access to the item')
  await picker.getByRole('button', { name: 'Share the item and assign' }).click()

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

test('a comment mentions a member who sees the item @desktop', async ({ page }) => {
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
  await page.goto('/spaces/s1/l1?item=HS-1')
  await page
    .getByRole('tab', { name: 'Comments' })
    .or(page.getByRole('button', { name: 'Comments' }))
    .first()
    .click()

  const editor = page.getByRole('textbox', { name: 'Add a Markdown comment' })
  await editor.click()
  await page.keyboard.type('Thanks @')
  const suggestions = page.getByTestId('mention-suggestions')
  // Lea does not see the item: she is not offered.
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
  await page.keyboard.type('for the milk')
  await page.getByRole('button', { name: 'Comment' }).click()

  await expect
    .poll(() => comments.at(-1)?.body)
    .toBe('Thanks @[Camille](member:camille) for the milk')
  const mention = page.getByRole('textbox', { name: 'Comment', exact: true }).getByTestId('mention')
  await expect(mention).toHaveText(/@Camille/)
})

test('an address that is not invited sees why the sign-in failed', async ({ page }) => {
  await page.route('**/api/**', (route) =>
    new URL(route.request().url()).pathname.startsWith('/api/')
      ? route.fulfill({ status: 401, json: {} })
      : route.continue(),
  )
  await page.goto('/login?error=not-invited')
  await expect(page.getByTestId('login-not-invited')).toContainText(
    'This address does not have access to Girdra.',
  )
})
