import { expect, test } from '@playwright/test'
import { mockViews } from './support/views'

const TABLE_VIEW = 'house:install:list-1:table'

test.describe('Sort by Girdra id @desktop', () => {
  test('sorts the rows by HS-XXX and restores the saved sort', async ({ page }) => {
    const api = await mockViews(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'Table' }).waitFor()
    await page.getByRole('tab', { name: 'Table' }).click()

    await page.getByRole('button', { name: 'Sort', exact: true }).click()
    await page.getByRole('button', { name: 'Add a sort' }).click()
    await page.getByRole('combobox', { name: 'Field of sort 1' }).click()
    await page.getByRole('option', { name: 'Girdra ID' }).click()
    await page.getByRole('combobox', { name: 'Direction of sort 1' }).click()
    await page.getByRole('option', { name: 'Descending' }).click()

    const rows = page.locator('tbody tr')
    await expect(rows.nth(0)).toContainText('Replace the boiler')
    await expect(rows.nth(1)).toContainText('Paint the living room')

    await page.getByRole('button', { name: 'Save options' }).click()
    await page.getByRole('switch').click()
    await page.keyboard.press('Escape')
    await expect
      .poll(
        () =>
          (
            api.views().find((view) => view.id === TABLE_VIEW)?.configuration as
              { sorts?: Array<{ field: string; direction: string }> } | undefined
          )?.sorts,
      )
      .toEqual([{ field: 'publicId', direction: 'desc' }])

    await page.reload()
    await page.getByRole('tab', { name: 'Table' }).waitFor()
    await page.getByRole('tab', { name: 'Table' }).click()
    await expect(rows.nth(0)).toContainText('Replace the boiler')
    await expect(rows.nth(1)).toContainText('Paint the living room')
  })
})
