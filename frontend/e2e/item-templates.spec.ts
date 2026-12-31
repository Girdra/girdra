import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { mockApp } from './support/lists'

const visit = {
  id: 'template-1',
  name: 'Site visit',
  itemType: 'task',
  description: 'Plan the photos and the measurements',
  body: '',
  defaultStatus: 'In progress',
  fields: [{ name: 'Priority', type: 'select', order: 0, options: ['High', 'Low'] }],
  relations: [],
  provenance: 'personal',
  version: 2,
}

test.describe('item templates', () => {
  test('creates, duplicates and archives a template from Settings', async ({ page }) => {
    const requests = await mockApp(page, [], [], [], [])
    await page.goto('/settings/templates')
    await expect(page.getByRole('heading', { level: 1, name: 'Item templates' })).toBeVisible()
    await expect(page.getByText('No templates', { exact: true })).toBeVisible()

    await page.getByRole('button', { name: 'New template' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'New template' })
    await dialog.getByLabel('Template name').fill('Meter reading')
    await dialog.getByLabel('Description').fill('Water, gas, electricity')
    await dialog.getByRole('button', { name: 'Create the template' }).click()
    const list = page.getByRole('list', { name: 'Item templates' })
    await expect(list).toContainText('Meter reading')
    await expect(list).toContainText('version 1')
    expect(requests.some((r) => r.method === 'POST' && r.body?.name === 'Meter reading')).toBe(true)

    await page.getByRole('button', { name: 'Duplicate Meter reading' }).click()
    await expect(list).toContainText('Meter reading (copy)')

    await page.getByRole('button', { name: 'Archive Meter reading (copy)' }).click()
    await expect(list).not.toContainText('(copy)')
  })

  test('creates an item from a template, with a preview and values that can be changed', async ({
    page,
  }) => {
    const requests = await mockApp(page, undefined, [], [], [{ ...visit }])
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'New item' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'New item' })
    await selectDropdown(dialog.getByLabel('Template'), 'template-1')
    await expect(dialog.getByLabel('Item title')).toHaveValue('Site visit')
    const preview = dialog.getByRole('region', { name: 'Template preview' })
    await expect(preview).toContainText('status In progress')
    await expect(preview).toContainText('Plan the photos and the measurements')
    await expect(preview).toContainText('Priority')
    // everything can still be changed before the creation
    await dialog.getByLabel('Item title').fill('Visit of November 12')
    await dialog.getByRole('button', { name: 'Create' }).click()
    await expect(dialog).toBeHidden()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'PUT' &&
            r.body?.description === 'Plan the photos and the measurements' &&
            r.body?.status === 'In progress',
        ),
      )
      .toBe(true)
    expect(
      requests.some((r) => r.method === 'POST' && r.body?.title === 'Visit of November 12'),
    ).toBe(true)
  })

  test('saves an item as a template from its menu', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Actions for Write the quote' }).click()
    await page.getByRole('menuitem', { name: 'Save as a template' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'POST' &&
            r.path === '/api/v1/item-templates' &&
            r.body?.name === 'Write the quote',
        ),
      )
      .toBe(true)
    await expect(page.getByText(/Template “Write the quote” saved/)).toBeVisible()
  })
})
