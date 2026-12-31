import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { baseItem, mockApp } from './support/lists'

const priority = {
  id: 'standard:priority:list-1',
  listId: 'list-1',
  ownerId: 'e2e@girdra.test',
  name: 'Priorité',
  type: 'select',
  provenance: 'standard:priority',
  options: ['Urgente', 'Haute', 'Normale', 'Basse'],
  order: 0,
  version: 1,
}

test('la priorité standard se modifie dans le panneau et persiste via la route item', async ({
  page,
}) => {
  const requests = await mockApp(page, [
    {
      ...baseItem,
      id: 'priority-item',
      title: 'Réparer la fuite',
      status: 'À faire',
      order: 1024,
      version: 1,
    },
  ])
  await page.route('**/api/v1/fields**', (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify([priority]) }),
  )

  await page.goto('/listes?listId=list-1')
  await page.locator('[data-dnd-id="priority-item"]').click({ position: { x: 4, y: 4 } })
  const panel = page.getByRole('dialog', { name: 'Détail de l’élément' })
  await expect(panel.getByLabel('Priorité')).toBeVisible()
  await selectDropdown(panel.getByLabel('Priorité'), 'Urgente')
  await expect
    .poll(() =>
      requests.some(
        (request) =>
          request.path === '/api/v1/items/priority-item' &&
          (request.body?.fields as Record<string, { option?: string }>)?.[priority.id]?.option ===
            'Urgente',
      ),
    )
    .toBe(true)
  await expect(panel.getByText('Urgente').first()).toBeVisible()
})
