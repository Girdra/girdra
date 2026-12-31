import { expect, test } from '@playwright/test'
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

test.describe('parent/child hierarchy', () => {
  test('refuses a cycle in the choice of the parent and links to another item', async ({
    page,
  }) => {
    const requests = await mockApp(page, tree)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Actions for Renovate the kitchen' }).click()
    await page.getByRole('menuitem', { name: 'Set the parent…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Parent of Renovate the kitchen' })
    // its own sub-item cannot become its parent
    await expect(dialog.getByRole('radio', { name: /Choose the furniture/ })).toBeDisabled()
    await expect(dialog).toContainText('would create a cycle')

    await dialog.getByText('Call the plumber').click()
    await expect(dialog.getByRole('status')).toContainText('Level 1 with 1 sub-item')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'PUT' && r.path.endsWith('/items/p/parent') && r.body?.parentId === 'o',
        ),
      )
      .toBe(true)
  })

  test('detaches a child and goes up to the parent from the menu', async ({ page }) => {
    const requests = await mockApp(page, tree)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Actions for Choose the furniture' }).click()
    await page.getByRole('menuitem', { name: 'Go to the parent' }).click()
    await expect(page).toHaveURL(/item=p/)
    await page.keyboard.press('Escape')

    await page.getByRole('button', { name: 'Actions for Choose the furniture' }).click()
    await page.getByRole('menuitem', { name: 'Detach from the parent' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'PUT' && r.path.endsWith('/items/c/parent') && r.body?.parentId === '',
        ),
      )
      .toBe(true)
  })

  test('moves an item up among its siblings', async ({ page }) => {
    const requests = await mockApp(page, [
      item('a', 'Premier', { order: 1024 }),
      item('b', 'Second', { order: 2048 }),
    ])
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Actions for Second' }).click()
    await expect(page.getByRole('menuitem', { name: 'Move down' })).toBeDisabled()
    await page.getByRole('menuitem', { name: 'Move up' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'POST' &&
            r.path.endsWith('/items/bulk-update') &&
            Array.isArray(r.body?.items) &&
            (r.body.items as Array<{ id: string; order?: number }>).some(
              (target) =>
                target.id === 'b' && typeof target.order === 'number' && target.order < 1024,
            ),
        ),
      )
      .toBe(true)
  })
})
