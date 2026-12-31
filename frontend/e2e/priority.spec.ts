import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { baseItem, mockApp } from './support/lists'

const priority = {
  id: 'standard:priority:list-1',
  listId: 'list-1',
  ownerId: 'e2e@girdra.test',
  name: 'Priority',
  type: 'select',
  provenance: 'standard:priority',
  order: 0,
  version: 1,
}

for (const options of [
  // Options are user data: existing databases keep their own labels.
  ['Urgente', 'Haute', 'Normale', 'Basse'],
  ['Urgent', 'High', 'Normal', 'Low'],
])
  test(`the standard priority “${options[0]}” can be changed in the panel and persists through the item route`, async ({
    page,
  }) => {
    const requests = await mockApp(page, [
      {
        ...baseItem,
        id: 'priority-item',
        title: 'Fix the leak',
        status: 'To do',
        order: 1024,
        version: 1,
      },
    ])
    await page.route('**/api/v1/fields**', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify([{ ...priority, options }]),
      }),
    )

    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="priority-item"]').click({ position: { x: 4, y: 4 } })
    const panel = page.getByRole('dialog', { name: 'Item details' })
    await expect(panel.getByLabel('Priority')).toBeVisible()
    await selectDropdown(panel.getByLabel('Priority'), options[0]!)
    await expect
      .poll(() =>
        requests.some(
          (request) =>
            request.path === '/api/v1/items/priority-item' &&
            (request.body?.fields as Record<string, { option?: string }>)?.[priority.id]?.option ===
              options[0],
        ),
      )
      .toBe(true)
    await expect(panel.getByText(options[0]!, { exact: true }).first()).toBeVisible()
    // The filled flag follows the rank of the option, whatever its label.
    await expect(panel.locator('svg.fill-current.lucide-flag').first()).toBeVisible()
  })
