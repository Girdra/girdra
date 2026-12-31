import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { mockGitHub } from './support/github'
import { baseItem, mockApp, type Item } from './support/lists'

const items: Item[] = [
  {
    ...baseItem,
    id: 'p',
    title: 'Renovate the kitchen',
    status: 'To do',
    order: 1024,
    version: 1,
    isParent: true,
  },
  {
    ...baseItem,
    id: 'c',
    title: 'Choose the furniture',
    status: 'In progress',
    order: 2048,
    version: 1,
    parentId: 'p',
    depth: 1,
  },
  {
    ...baseItem,
    id: 'o',
    title: 'Call the plumber',
    status: 'Done',
    order: 3072,
    version: 1,
  },
]

/** Critical or serious violations: this is the acceptance threshold. */
async function violations(page: Page, skip: string[] = []) {
  const result = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .disableRules(skip)
    .analyze()
  return result.violations
    .filter((violation) => violation.impact === 'critical' || violation.impact === 'serious')
    .map((violation) => ({
      id: violation.id,
      impact: violation.impact,
      help: violation.help,
      nodes: violation.nodes.slice(0, 4).map(
        (node) =>
          `${node.target.join(' ')} :: ${node.html.slice(0, 160)} :: ${node.any
            .map((c) => c.message)
            .join(' | ')
            .slice(0, 220)}`,
      ),
    }))
}

const VIEW_DOMAIN = 'follow_up_list'

const SCREENS: Array<{
  name: string
  path: string
  ready: string
  skip?: string[]
  open?: (page: Page) => Promise<void>
}> = [
  { name: 'list', path: '/lists?listId=list-1', ready: 'Renovate the kitchen' },
  {
    name: 'item panel',
    path: '/lists?listId=list-1',
    ready: 'Renovate the kitchen',
    open: async (page) => {
      await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
      await page.getByRole('dialog', { name: 'Item details' }).waitFor()
    },
  },
  ...['board', 'table'].map((kind) => ({
    name: `${kind} view`,
    path: `/lists?listId=list-1&view=builtin:${kind}:list-1`,
    ready: 'Renovate the kitchen',
  })),
  ...['calendar', 'cards'].map((kind) => ({
    name: `${kind} view`,
    path: `/lists?listId=list-1&view=saved-${kind}`,
    ready: 'Renovate the kitchen',
  })),
  {
    name: 'item creation',
    path: '/lists?listId=list-1',
    ready: 'Renovate the kitchen',
    open: async (page) => {
      await page
        .getByRole('button', { name: /New item/ })
        .first()
        .click()
      await page.getByRole('dialog', { name: 'New item' }).waitFor()
    },
  },
  {
    name: 'choice of the parent',
    path: '/lists?listId=list-1',
    ready: 'Renovate the kitchen',
    open: async (page) => {
      await page.getByRole('button', { name: 'Actions for Call the plumber' }).click()
      await page.getByRole('menuitem', { name: 'Set the parent…' }).click()
      await page.getByRole('dialog', { name: /Parent of/ }).waitFor()
    },
  },
  {
    name: 'actions menu',
    // reka-ui hides the rest of the page (aria-hidden) and traps the focus while the menu is open
    skip: ['aria-hidden-focus'],
    path: '/lists?listId=list-1',
    ready: 'Renovate the kitchen',
    open: async (page) => {
      await page.getByRole('button', { name: 'Actions for Call the plumber' }).click()
      await page.getByRole('menu').waitFor()
    },
  },
  {
    name: 'recurrence editor',
    path: '/lists?listId=list-1',
    ready: 'Renovate the kitchen',
    open: async (page) => {
      await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
      await page.getByRole('button', { name: 'Repeat' }).click()
      await page.getByRole('dialog', { name: 'Repeat this item' }).waitFor()
    },
  },
  { name: 'item types', path: '/settings/types', ready: 'Item types' },
  { name: 'item templates', path: '/settings/templates', ready: 'Item templates' },
  { name: 'Inbox', path: '/notifications', ready: 'unread' },
  { name: 'GitHub repositories', path: '/apps/github/connector', ready: 'acme/mobile' },
  {
    name: 'automations of a GitHub repository',
    path: '/apps/github/connector',
    ready: 'acme/mobile',
    open: async (page) => {
      await page.getByRole('button', { name: 'Edit acme/mobile' }).click()
      await page.getByRole('dialog', { name: 'acme/mobile' }).waitFor()
    },
  },
]

for (const scheme of ['light', 'dark'] as const) {
  for (const screen of SCREENS) {
    test(
      `accessibility: ${screen.name} (${scheme})`,
      { tag: scheme === 'dark' ? '@desktop' : [] },
      async ({ page }) => {
        // the dark theme does not change the structure: it is not replayed on a phone, to save time
        await page.emulateMedia({ colorScheme: scheme })
        await mockApp(
          page,
          items.map((entry) => ({ ...entry })),
        )
        if (screen.path.startsWith('/apps/github')) await mockGitHub(page)
        // saved Calendar and Cards views: they are not among the built-in views
        await page.route('**/api/v1/saved-views', (route) =>
          route.fulfill({
            json: ['calendar', 'cards'].map((kind) => ({
              id: `saved-${kind}`,
              ownerId: 'e2e',
              name: kind,
              domain: VIEW_DOMAIN,
              filters: {},
              sort: '',
              groupBy: '',
              density: 'confortable',
              configuration: { kind, listIds: ['list-1'] },
              location: { level: 'list', id: 'list-1' },
              pinned: true,
              version: 1,
            })),
          }),
        )
        await page.goto(screen.path)
        await expect(page.getByText(screen.ready, { exact: false }).first()).toBeVisible()
        await screen.open?.(page)
        // loading and color transitions are over: axe reads stable states
        await page.waitForLoadState('networkidle')
        await page.waitForTimeout(400)
        const found = await violations(page, screen.skip)
        if (found.length) console.log('AXE', screen.name, scheme, JSON.stringify(found))
        expect(found).toEqual([])
      },
    )
  }
}
