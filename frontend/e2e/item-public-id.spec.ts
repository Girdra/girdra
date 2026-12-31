import { expect, test } from '@playwright/test'
import { baseItem, mockApp } from './support/lists'

const item = {
  ...baseItem,
  id: 'item-1',
  publicId: 'HS-12',
  title: 'Write the quote',
  status: 'To do',
  order: 1024,
  version: 1,
}

test('the HS link of GitHub opens the item and shows its Pull Requests', async ({ page }) => {
  await mockApp(page, [item])
  await page.route(
    (url) => url.pathname.startsWith('/api/v1/items/by-public-id/'),
    (route) =>
      route.request().url().endsWith('/HS-12')
        ? route.fulfill({ contentType: 'application/json', body: JSON.stringify(item) })
        : route.fulfill({
            status: 404,
            contentType: 'application/json',
            body: '{"detail":"absent"}',
          }),
  )
  await page.route(
    (url) => url.pathname === '/api/v1/items/item-1/pull-requests',
    (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify([
          {
            repository: 'Acme/girdra',
            number: 463,
            title: 'fix(lists): fields',
            url: 'https://github.com/Acme/girdra/pull/463',
            state: 'open',
            draft: false,
            merged: false,
            closing: true,
            reviewState: 'pending',
            checksState: 'pending',
            updatedAt: '2026-11-26T17:00:00Z',
          },
        ]),
      }),
  )

  await page.goto('/hs/12')
  // The address names the item by its public number, no longer by its internal id.
  await expect(page).toHaveURL(/\/lists\?listId=list-1&item=HS-12/)
  const pulls = page.getByRole('region', { name: 'Pull requests' })
  await expect(pulls.getByRole('link', { name: /#463 fix\(lists\): fields/ })).toHaveAttribute(
    'href',
    'https://github.com/Acme/girdra/pull/463',
  )
  await expect(pulls).toContainText('used when no Actions rule is configured')

  await page.goto('/hs/HS-12')
  await expect(page).toHaveURL(/\/lists\?listId=list-1&item=HS-12/)

  await page.goto('/items/hs-12')
  await expect(page).toHaveURL(/\/lists\?listId=list-1&item=HS-12/)

  await page.goto('/items/TASK-99')
  await expect(page.getByText('No item has the number TASK-99.')).toBeVisible()
})
