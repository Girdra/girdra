import { expect, test, type Page } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

/**
 * Reference screenshots of the design system. They depend on the platform and the fonts: they only
 * run on demand (`pnpm test:visual`) and their references are stored per platform. After an
 * intended change: `pnpm test:visual --update-snapshots`.
 */
const items: Item[] = [
  {
    ...baseItem,
    id: 'p',
    title: 'Renovate the kitchen',
    status: 'To do',
    order: 1024,
    version: 1,
    isParent: true,
    dueAt: '2026-11-20T00:00:00Z',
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
    title: 'Call the plumber with a very long title that must be cut off neatly',
    status: 'Done',
    order: 3072,
    version: 1,
  },
]
const notices = [
  {
    id: 'a',
    type: 'comment.reply',
    severity: 'info',
    title: 'Marie replied',
    body: 'Thanks, I will come on Thursday',
    itemId: 'p',
    createdAt: '2026-11-15T09:30:00Z',
    context: { itemTitle: 'Renovate the kitchen' },
  },
  {
    id: 'b',
    type: 'task.assigned',
    severity: 'info',
    title: 'Assigned task',
    body: 'Check the detector',
    itemId: 'p',
    createdAt: '2026-11-14T09:30:00Z',
    readAt: '2026-11-14T10:00:00Z',
  },
]

const SCREENS: Array<{ name: string; path: string; open?: (page: Page) => Promise<void> }> = [
  { name: 'list', path: '/lists?listId=list-1' },
  { name: 'board', path: '/lists?listId=list-1&view=builtin:board:list-1' },
  { name: 'tableau', path: '/lists?listId=list-1&view=builtin:table:list-1' },
  {
    name: 'panneau',
    path: '/lists?listId=list-1',
    open: async (page) => {
      await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
      await page.getByRole('dialog', { name: 'Item details' }).waitFor()
    },
  },
  { name: 'types', path: '/settings/types' },
  { name: 'modeles', path: '/settings/templates' },
  { name: 'inbox', path: '/notifications' },
]

for (const scheme of ['light', 'dark'] as const) {
  for (const screen of SCREENS) {
    test(`capture : ${screen.name} (${scheme})`, async ({ page }) => {
      await page.clock.setFixedTime(new Date('2026-11-15T10:00:00Z'))
      await page.emulateMedia({ colorScheme: scheme })
      await mockApp(
        page,
        items.map((entry) => ({ ...entry })),
      )
      await page.route('**/api/v1/notifications**', (route) =>
        route.request().method() === 'GET' ? route.fulfill({ json: notices }) : route.fallback(),
      )
      await page.goto(screen.path)
      await page.waitForLoadState('networkidle')
      await screen.open?.(page)
      await page.waitForTimeout(500)
      await expect(page).toHaveScreenshot(`${screen.name}-${scheme}.png`, {
        animations: 'disabled',
        maxDiffPixelRatio: 0.01,
      })
    })
  }
}
