import { selectDropdown } from './support/dropdown'
import { expect, test, type Page } from '@playwright/test'

type Notice = Record<string, unknown>
const notice = (id: string, extra: Notice = {}): Notice => ({
  id,
  type: 'task.assigned',
  severity: 'info',
  title: `Task ${id}`,
  body: `Check ${id}`,
  itemId: 'item-1',
  createdAt: '2026-08-20T10:00:00Z',
  context: { itemTitle: 'Smoke detector' },
  ...extra,
})

/** Simulated Inbox API: each notification lives in a tab, the actions move it. */
async function mockInbox(page: Page, initial: Notice[]) {
  const state = new Map<string, { notice: Notice; tab: string; read: boolean }>(
    initial.map((entry) => [String(entry.id), { notice: entry, tab: 'primary', read: false }]),
  )
  const calls: string[] = []
  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const { pathname, search } = new URL(request.url())
    if (!pathname.startsWith('/api/')) return route.continue()
    if (pathname === '/api/auth/refresh')
      return route.fulfill({ json: { accessToken: 'e2e-token' } })
    if (pathname === '/api/auth/session')
      return route.fulfill({ json: { authenticated: true, email: 'inbox@girdra.test' } })
    if (pathname === '/api/v1/notification-subscriptions') return route.fulfill({ json: [] })
    if (pathname === '/api/v1/items/item-1')
      return route.fulfill({
        json: {
          id: 'item-1',
          listId: 'list-1',
          type: 'task',
          title: 'Smoke detector',
          description: 'Replace the battery and test the alarm',
          status: 'In progress',
          order: 1,
          version: 1,
        },
      })
    if (pathname === '/api/v1/items/missing')
      return route.fulfill({ status: 404, json: { title: 'x' } })
    if (pathname === '/api/v1/notifications' && request.method() === 'GET') {
      calls.push(search)
      const tab = new URLSearchParams(search).get('tab')
      const rows = [...state.values()]
        .filter((entry) => tab === 'all' || entry.tab === tab)
        .map((entry) => ({
          ...entry.notice,
          ...(entry.read ? { readAt: '2026-08-21T10:00:00Z' } : {}),
        }))
      return route.fulfill({ json: rows })
    }
    const action = pathname.match(
      /^\/api\/v1\/notifications\/([^/]+)\/(read|unread|snooze|archive|restore)$/,
    )
    if (action) {
      calls.push(`${action[2]}:${action[1]}`)
      const entry = state.get(action[1]!)!
      if (action[2] === 'read') entry.read = true
      if (action[2] === 'unread') entry.read = false
      if (action[2] === 'snooze') entry.tab = 'later'
      if (action[2] === 'archive') entry.tab = 'cleared'
      if (action[2] === 'restore') entry.tab = 'primary'
      return route.fulfill({ json: {} })
    }
    if (pathname === '/api/v1/notifications/read-all') return route.fulfill({ json: [] })
    return route.fulfill({ status: 200, json: [] })
  })
  return calls
}

const isMobile = (page: Page) => (page.viewportSize()?.width ?? 1280) < 1024

test.describe('Inbox', () => {
  test('shows accessible tabs, the unread ones', async ({ page }) => {
    const calls = await mockInbox(page, [notice('a')])
    await page.goto('/notifications')
    await expect(page.getByRole('heading', { level: 1, name: 'Inbox' })).toBeVisible()
    const tabs = page.getByRole('tablist', { name: 'Inbox tabs' })
    for (const name of ['Primary', 'Other', 'Later', 'Cleared', 'All'])
      await expect(tabs.getByRole('tab', { name })).toBeVisible()
    await expect(tabs.getByRole('tab', { name: 'Primary' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    const row = page.getByRole('listitem').filter({ hasText: 'Task a' })
    await expect(row).toHaveAttribute('data-unread', 'true')
    await expect(row.getByText('Unread')).toBeAttached()
    expect(calls).toContain('?tab=primary')

    await page.getByRole('button', { name: 'Display' }).click()
    await selectDropdown(page.getByLabel('Sort'), 'oldest')
    await page.keyboard.press('Escape')
    await page.reload()
    await page.getByRole('button', { name: 'Display' }).click()
    await expect(page.getByLabel('Sort')).toHaveText('Oldest first')
  })

  test('opens the item next to the list and marks the notification as read', async ({ page }) => {
    const calls = await mockInbox(page, [notice('a')])
    await page.goto('/notifications')
    await page
      .getByRole('button', { name: /Task a/ })
      .first()
      .click()
    const context = page.getByRole('region', { name: 'Item context' })
    await expect(context).toBeVisible()
    await expect(context.getByRole('article', { name: 'Item' })).toContainText('Smoke detector')
    await expect(context).toContainText('Replace the battery and test the alarm')
    await expect(context.getByRole('link', { name: 'Open the item' })).toBeVisible()
    expect(calls).toContain('read:a')
    // on a large screen the list stays visible next to the pane
    if (!isMobile(page))
      await expect(page.getByRole('listitem').filter({ hasText: 'Task a' })).toBeVisible()
    await context.getByRole('button', { name: 'Close the pane' }).click()
    await expect(context).toBeHidden()
  })

  test(
    'handles the notifications while keeping the context: snooze, clear, restore',
    { tag: '@desktop' },
    async ({ page }) => {
      const calls = await mockInbox(page, [
        notice('a', { createdAt: '2026-08-20T12:00:00Z' }),
        notice('b', { createdAt: '2026-08-20T11:00:00Z' }),
        notice('c', { createdAt: '2026-08-20T10:00:00Z' }),
      ])
      await page.goto('/notifications')
      const tabs = page.getByRole('tablist', { name: 'Inbox tabs' })
      const context = page.getByRole('region', { name: 'Item context' })
      await page
        .getByRole('button', { name: /Task a/ })
        .first()
        .click()
      await expect(context).toContainText('Task a')

      // snooze the open notification: the next one takes its place in the pane
      await page.getByRole('button', { name: 'Actions for the notification: Task a' }).click()
      await page.getByRole('menuitem', { name: 'Later' }).click()
      await page.getByRole('menuitemcheckbox', { name: 'Tomorrow morning' }).click()
      await expect(page.getByRole('listitem').filter({ hasText: 'Task a' })).toHaveCount(0)
      await expect(context).toContainText('Task b')
      expect(calls).toContain('snooze:a')

      // clear the next one
      await page.getByRole('button', { name: 'Clear: Task b' }).click()
      await expect(context).toContainText('Task c')
      expect(calls).toContain('archive:b')

      await tabs.getByRole('tab', { name: 'Later' }).click()
      await expect(page.getByRole('listitem').filter({ hasText: 'Task a' })).toBeVisible()
      await tabs.getByRole('tab', { name: 'Cleared' }).click()
      await page.getByRole('button', { name: 'Restore: Task b' }).click()
      await expect(page.getByText('No notifications', { exact: true })).toBeVisible()
      expect(calls).toContain('restore:b')
    },
  )

  test('marks as unread', async ({ page }) => {
    await mockInbox(page, [notice('a', { itemId: 'missing' })])
    await page.goto('/notifications')
    await page
      .getByRole('button', { name: /Task a/ })
      .first()
      .click()
    await expect(page.getByText('Item not found')).toBeVisible()
    // on a phone the pane is a dialog: close it to come back to the list
    await page.getByRole('button', { name: 'Close the pane' }).click()
    const row = page.getByRole('listitem').filter({ hasText: 'Task a' })
    await expect(row).toHaveAttribute('data-unread', 'false')
    if (test.info().project.name === 'mobile') {
      // On a touch screen, the quick actions are in the menu: a single target per row.
      await expect(row.getByRole('button', { name: /Mark as unread/ })).toBeHidden()
      await row.getByRole('button', { name: /Actions for the notification/ }).click()
      await page.getByRole('menuitem', { name: /Mark as unread/ }).click()
    } else {
      await row.getByRole('button', { name: /Mark as unread/ }).click({ force: true })
    }
    await expect(row).toHaveAttribute('data-unread', 'true')
  })

  test('works with the keyboard: arrows between the tabs and between the notifications', async ({
    page,
  }) => {
    await mockInbox(page, [notice('a'), notice('b', { createdAt: '2026-08-19T10:00:00Z' })])
    await page.goto('/notifications')
    const tabs = page.getByRole('tablist', { name: 'Inbox tabs' })
    await tabs.getByRole('tab', { name: 'Primary' }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(tabs.getByRole('tab', { name: 'Other' })).toBeFocused()
    await expect(tabs.getByRole('tab', { name: 'Other' })).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('ArrowLeft')
    // the Main tab reloads: wait until both notifications are back
    await expect(page.getByRole('button', { name: /Task b/ }).first()).toBeVisible()
    await expect(page.getByRole('button', { name: /Task a/ }).first()).toBeVisible()
    // the reload can replace the rows right after: repeat the gesture until it holds
    await expect(async () => {
      await page
        .getByRole('button', { name: /Task a/ })
        .first()
        .focus()
      await page.keyboard.press('ArrowDown')
      await expect(page.getByRole('button', { name: /Task b/ }).first()).toBeFocused({
        timeout: 1_000,
      })
    }).toPass()
  })
})
