import { expect, test, type Page } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

const item = (id: string, title: string, extra: Partial<Item> = {}): Item => ({
  ...baseItem,
  id,
  title,
  status: 'To do',
  order: 1024,
  version: 1,
  ...extra,
})
const tree = [
  item('p', 'Renovate the kitchen', { isParent: true }),
  item('c', 'Choose the furniture', { parentId: 'p', depth: 1, order: 2048 }),
  item('o', 'Call the plumber', { order: 3072 }),
]

/** On a phone, columns and display are in “More”; elsewhere in “Customize”. */
async function openDisplayOptions(page: Page) {
  const customize = page.getByRole('button', { name: 'Customize' })
  const button = (await customize.isVisible())
    ? customize
    : page.getByRole('button', { name: 'More' })
  await button.click()
}

test.describe('List view', () => {
  test('shows the hierarchy as a tree that folds and as separate rows', async ({ page }) => {
    await mockApp(page, tree)
    await page.goto('/lists?listId=list-1')
    // separate rows by default: the child names its parent
    await expect(page.getByText('↳ Renovate the kitchen')).toBeVisible()
    await expect(page.getByLabel('1 sub-item', { exact: true })).toBeVisible()

    await openDisplayOptions(page)
    await page.getByLabel('Collapsible tree').check()
    await page.keyboard.press('Escape')
    const fold = page.getByRole('button', {
      name: 'Collapse the sub-items',
    })
    await expect(fold).toBeVisible()
    await expect(
      page.getByLabel('Title of Choose the furniture: Choose the furniture. Edit'),
    ).toBeVisible()
    await fold.click()
    await expect(
      page.getByLabel('Title of Choose the furniture: Choose the furniture. Edit'),
    ).toBeHidden()
    await expect(page.getByRole('button', { name: 'Expand the sub-items' })).toHaveAttribute(
      'aria-expanded',
      'false',
    )

    await openDisplayOptions(page)
    await page.getByLabel('Top-level items only').check()
    await page.keyboard.press('Escape')
    await expect(
      page.getByLabel('Title of Choose the furniture: Choose the furniture. Edit'),
    ).toBeHidden()
    await expect(page.getByText('View changed')).toBeVisible()
  })

  test('selects several items and archives them together', async ({ page }) => {
    const requests = await mockApp(page, tree)
    await page.goto('/lists?listId=list-1')
    await page.getByLabel('Select Call the plumber').check()
    // Shift + click: the whole range between the last checked item and this one
    await page.keyboard.down('Shift')
    await page.getByLabel('Select Renovate the kitchen').click()
    await page.keyboard.up('Shift')
    const bar = page.getByRole('region', { name: 'Bulk actions' })
    await expect(bar).toContainText('3 items selected')
    await bar.getByRole('button', { name: 'Archive' }).click()
    await expect.poll(() => requests.filter((r) => r.path.endsWith('/archive')).length).toBe(3)
    await expect(page.getByText('3 archived items.')).toBeVisible()
    await expect(page.getByRole('region', { name: 'Bulk actions' })).toBeHidden()
  })

  test('adds an item inline in a group, folds a group', async ({ page }) => {
    const requests = await mockApp(page, tree)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Add to To do' }).click()
    const input = page.getByLabel('Title of the new item in To do')
    await expect(input).toBeFocused()
    await input.fill('Order the worktop')
    await page.keyboard.press('Enter')
    await expect(
      page.getByLabel('Title of Order the worktop: Order the worktop. Edit'),
    ).toBeVisible()
    expect(requests.some((r) => r.method === 'POST' && r.body?.title === 'Order the worktop')).toBe(
      true,
    )

    await page
      .getByRole('button', { name: /^To do/ })
      .first()
      .click()
    await expect(page.getByLabel('Title of Call the plumber: Call the plumber. Edit')).toBeHidden()
  })

  test('shows a guided empty state for a list without items', async ({ page }) => {
    await mockApp(page, [])
    await page.goto('/lists?listId=list-1')
    await expect(page.getByText('This list is empty')).toBeVisible()
  })
})
