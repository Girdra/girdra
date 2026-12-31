import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

const bug = {
  id: 'type-bug',
  name: 'Bug',
  singularName: 'Bug',
  pluralName: 'Bugs',
  icon: 'bug',
  color: 'red',
  description: '',
  order: 1,
  statuses: ['In progress'],
  fields: [],
  defaultForLists: false,
  active: true,
  version: 1,
}

test.describe('item types', () => {
  test('shows the configuration as soon as the API answers even when its arrays are null', async ({
    page,
  }) => {
    await mockApp(page, [], [], [{ ...bug, statuses: null, fields: null }])

    await page.goto('/settings/types')

    await expect(page.getByRole('heading', { level: 1, name: 'Item types' })).toBeVisible()
    await expect(page.getByRole('list', { name: 'Item types' })).toContainText('Bug')
    await expect(page.getByRole('button', { name: 'Edit Bug' })).toBeVisible()
  })

  test('creates, edits and retires a type by moving it to a target', async ({ page }) => {
    const requests = await mockApp(page, [], [], [{ ...bug }])
    await page.goto('/settings/types')
    await expect(page.getByRole('heading', { level: 1, name: 'Item types' })).toBeVisible()
    const list = page.getByRole('list', { name: 'Item types' })
    await expect(list).toContainText('Bug')

    await page.getByRole('button', { name: 'New type' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'New item type' })
    await dialog.getByLabel('Name', { exact: true }).fill('Milestone')
    await dialog.getByRole('button', { name: 'Milestone' }).first().click()
    await dialog.getByLabel('Green').check({ force: true })
    await expect(dialog.getByText('Preview')).toBeVisible()
    await dialog.getByRole('button', { name: 'Create the type' }).click()
    await expect(list).toContainText('Milestone')
    expect(
      requests.some(
        (r) => r.method === 'POST' && r.path === '/api/v1/task-types' && r.body?.color === 'green',
      ),
    ).toBe(true)

    await page.getByRole('button', { name: 'Edit Milestone' }).click()
    await page.getByRole('dialog').getByLabel('Description').fill('Key step of the works')
    await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
    await expect(list).toContainText('Key step of the works')

    await page.getByRole('button', { name: 'Remove Milestone' }).click()
    const retire = page.getByRole('dialog', { name: 'Remove the type “Milestone”' })
    await selectDropdown(retire.getByLabel('Replacement type'), 'type-bug')
    await retire.getByRole('button', { name: 'Transfer and remove' }).click()
    await expect(list).not.toContainText('Milestone')
    await expect(list).toContainText('Bug')
    expect(
      requests.some(
        (r) =>
          r.method === 'POST' &&
          r.path === '/api/v1/task-types/type-2/replace-and-archive' &&
          r.body?.targetTypeId === 'type-bug',
      ),
    ).toBe(true)
    await page.getByRole('button', { name: /Show the archived types/ }).click()
    await page.getByRole('button', { name: 'Restore Milestone' }).click()
    await expect(list).toContainText('Milestone')
  })

  test('maps the type of the base task and uses the target as the default type', async ({
    page,
  }) => {
    const requests = await mockApp(page, [], [], [{ ...bug }])
    await page.goto('/settings/types')
    await page.getByRole('button', { name: 'Map to a configured type' }).click()

    const dialog = page.getByRole('dialog', { name: 'Map the base value “task”' })
    await selectDropdown(dialog.getByLabel('Replacement type'), 'type-bug')
    await dialog.getByRole('button', { name: 'Map and replace' }).click()
    await expect(page.getByRole('list', { name: 'Item types' })).toContainText('default')
    expect(
      requests.some(
        (request) =>
          request.method === 'POST' &&
          request.path === '/api/v1/task-types/base-task/replace' &&
          request.body?.targetTypeId === 'type-bug' &&
          request.body?.version === 1,
      ),
    ).toBe(true)

    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'New item' }).first().click()
    await expect(page.getByRole('dialog', { name: 'New item' }).getByLabel('Type')).toContainText(
      'Bug',
    )
  })

  test('offers the configured types to change the type of an item', async ({ page }) => {
    const items: Item[] = [
      {
        ...baseItem,
        id: 'a',
        title: 'Fix the tap',
        status: 'To do',
        order: 1,
        version: 1,
      },
    ]
    await mockApp(page, items, [], [{ ...bug }])
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="a"]').click({ position: { x: 4, y: 4 } })
    const dialog = page.getByRole('dialog', { name: 'Item details' })
    const select = dialog.getByLabel('Type', { exact: true })
    await select.click()
    await expect(page.getByRole('option')).toHaveText(['Bug', 'task'])
    await page.keyboard.press('Escape')
    await selectDropdown(select, 'Bug')
    await expect(dialog.getByText('Saved')).toBeVisible()
    // the type chip comes from the configuration
    await expect(page.locator('[data-dnd-id="a"]')).toBeVisible()
  })

  test('creates an item of the chosen type with its default status', async ({ page }) => {
    const requests = await mockApp(page, [], [], [{ ...bug }])
    await page.goto('/lists?listId=list-1')
    await expect(page.getByRole('heading', { level: 2, name: /^Home —/ })).toBeVisible()
    await page.getByRole('button', { name: 'New item' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'New item' })
    await selectDropdown(dialog.getByLabel('Type'), 'Bug')
    await dialog.getByLabel('Item title').fill('Leak under the sink')
    await dialog.getByRole('button', { name: 'Create' }).click()
    await expect
      .poll(() => requests.some((r) => r.method === 'POST' && r.body?.type === 'Bug'))
      .toBe(true)
    await expect
      .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.status === 'In progress'))
      .toBe(true)
  })
})
