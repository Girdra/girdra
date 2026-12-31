import { expect, test } from '@playwright/test'
import { baseItem, mockApp } from './support/lists'

const item = {
  ...baseItem,
  id: 'item-1',
  publicId: 'HS-12',
  title: 'Rédiger le devis',
  status: 'À faire',
  order: 1024,
  version: 1,
}

test('le lien HS de GitHub ouvre l’élément et montre ses Pull Requests', async ({ page }) => {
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
            title: 'fix(listes): champs',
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
  // L'adresse désigne l'élément par son numéro public, plus par son identifiant interne.
  await expect(page).toHaveURL(/\/listes\?listId=list-1&item=HS-12/)
  const pulls = page.getByRole('region', { name: 'Pull Requests' })
  await expect(pulls.getByRole('link', { name: /#463 fix\(listes\): champs/ })).toHaveAttribute(
    'href',
    'https://github.com/Acme/girdra/pull/463',
  )
  await expect(pulls).toContainText('fallback si aucune règle Actions n’est configurée')

  await page.goto('/hs/HS-12')
  await expect(page).toHaveURL(/\/listes\?listId=list-1&item=HS-12/)

  await page.goto('/items/hs-12')
  await expect(page).toHaveURL(/\/listes\?listId=list-1&item=HS-12/)

  await page.goto('/items/TASK-99')
  await expect(page.getByText('Aucun élément ne porte le numéro TASK-99.')).toBeVisible()
})
