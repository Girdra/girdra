import { expect, test } from '@playwright/test'
import { list, mockApp } from './support/lists'

const field = {
  id: 'field-priority',
  listId: 'list-1',
  ownerId: 'e2e@girdra.test',
  name: 'Priorité',
  type: 'select',
  options: ['Basse', 'Haute'],
  order: 1,
  version: 1,
}

test('Configurer › Champs affiche les champs de la liste', async ({ page }) => {
  await mockApp(page)
  await page.route('**/api/v1/fields**', (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify([field]) }),
  )
  // Adresse ouverte par « Configurer › Champs » dans l'arborescence.
  await page.goto('/listes?listId=list-1&configure=fields')
  const dialog = page.getByRole('dialog', { name: 'Champs de la liste' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('Priorité')
  await expect(dialog.getByRole('button', { name: 'Nouveau champ' })).toBeVisible()
})

test('Configurer › Champs depuis une autre liste ouvre les champs de la liste visée', async ({
  page,
}) => {
  await mockApp(page)
  await page.route(
    (url) => url.pathname === '/api/v1/lists',
    (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify([
          { ...list, id: 'list-1', name: 'Maison' },
          { ...list, id: 'list-2', name: 'Jardin' },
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
  await page.goto('/listes?listId=list-2')
  await expect(page.getByRole('heading', { name: 'Jardin' }).first()).toBeVisible()
  // Navigation côté client, comme le menu de l'arborescence.
  await page.evaluate(() => {
    history.pushState(history.state, '', '/listes?listId=list-1&configure=fields')
    window.dispatchEvent(new PopStateEvent('popstate', { state: history.state }))
  })
  const dialog = page.getByRole('dialog', { name: 'Champs de la liste' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('Maison')
  await expect(dialog).toContainText('Priorité')
})
