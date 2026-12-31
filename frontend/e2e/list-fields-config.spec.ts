import { expect, test } from '@playwright/test'
import { list, mockApp } from './support/lists'

const field = {
  id: 'field-priority',
  listId: 'list-1',
  ownerId: 'e2e@girdra.test',
  name: 'Priority',
  type: 'select',
  options: ['Low', 'High'],
  order: 1,
  version: 1,
}

test('Configure › Fields shows the fields of the list', async ({ page }) => {
  await mockApp(page)
  await page.route('**/api/v1/fields**', (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify([field]) }),
  )
  // Address opened by “Configure › Fields” in the tree.
  await page.goto('/lists?listId=list-1&configure=fields')
  const dialog = page.getByRole('dialog', { name: 'List fields' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('Priority')
  await expect(dialog.getByRole('button', { name: 'New field' })).toBeVisible()
})

test('Configure › Fields from another list opens the fields of the right list', async ({
  page,
}) => {
  await mockApp(page)
  await page.route(
    (url) => url.pathname === '/api/v1/lists',
    (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify([
          { ...list, id: 'list-1', name: 'Home' },
          { ...list, id: 'list-2', name: 'Garden' },
        ]),
      }),
  )
  await page.route('**/api/v1/fields**', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify(
        new URL(route.request().url()).searchParams.get('listId') === 'list-1' ? [field] : [],
      ),
    }),
  )
  await page.goto('/lists?listId=list-2')
  await expect(page.getByRole('heading', { name: 'Garden' }).first()).toBeVisible()
  // Client-side navigation, like the menu of the tree.
  await page.evaluate(() => {
    history.pushState(history.state, '', '/lists?listId=list-1&configure=fields')
    window.dispatchEvent(new PopStateEvent('popstate', { state: history.state }))
  })
  const dialog = page.getByRole('dialog', { name: 'List fields' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('Home')
  await expect(dialog).toContainText('Priority')
})
