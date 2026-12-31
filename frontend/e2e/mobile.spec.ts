import { expect, test } from '@playwright/test'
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
]

test.describe('phone', { tag: '@mobile' }, () => {
  test('the bottom navigation leads to the Inbox, the search and the drawer of the lists', async ({
    page,
  }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/lists?listId=list-1')
    // The first navigation closes the drawer once it ends: wait for the page before opening it.
    await expect(page.getByRole('heading', { level: 2, name: /^Home —/ })).toBeVisible()
    const nav = page.getByRole('navigation', { name: 'Mobile navigation' })
    for (const name of ['Lists', 'Inbox', 'Search', 'Me']) await expect(nav).toContainText(name)
    // stuck to the bottom of the screen, within reach of the thumb
    const box = (await nav.boundingBox())!
    expect(box.y + box.height).toBeGreaterThan((page.viewportSize()?.height ?? 0) - 2)

    await nav.getByRole('button', { name: /Lists/ }).click()
    await expect(page.getByRole('dialog', { name: 'Main menu' })).toBeVisible()
    await page.keyboard.press('Escape')

    await nav.getByRole('button', { name: /Search/ }).click()
    await expect(page.getByRole('dialog').first()).toBeVisible()
    await page.keyboard.press('Escape')

    await nav.getByRole('link', { name: /Inbox/ }).click()
    await expect(page).toHaveURL(/\/notifications/)
    await expect(nav.getByRole('link', { name: /Inbox/ })).toHaveAttribute('aria-current', 'page')
  })

  test('the floating button creates an item', async ({ page }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'New item' }).click()
    await expect(page.getByRole('dialog', { name: 'New item' })).toBeVisible()
  })

  test('a table becomes readable cards', async ({ page }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/lists?listId=list-1&view=builtin:table:list-1')
    await expect(page.getByRole('table')).toHaveCount(0)
    await expect(page.getByText('Renovate the kitchen')).toBeVisible()
    await expect(page.getByText('Choose the furniture')).toBeVisible()
  })

  test('the “⋯” menu opens as a sheet at the bottom of the screen', async ({ page }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Actions for Renovate the kitchen' }).click()
    const menu = page.getByRole('menu', { name: 'Actions for Renovate the kitchen' })
    await expect(menu).toBeVisible()
    const box = (await menu.boundingBox())!
    const { width, height } = page.viewportSize()!
    expect(box.width).toBeGreaterThanOrEqual(width - 2)
    expect(box.y + box.height).toBeGreaterThan(height - 2)
  })

  test('an item opens in full screen', async ({ page }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
    const panel = page.getByRole('dialog', { name: 'Item details' })
    await expect(panel).toBeVisible()
    const box = (await panel.boundingBox())!
    const { width, height } = page.viewportSize()!
    expect(box.width).toBeGreaterThanOrEqual(width - 2)
    expect(box.height).toBeGreaterThanOrEqual(height - 2)
  })
})
