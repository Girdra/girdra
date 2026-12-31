import { expect, test } from '@playwright/test'

test('crée et active une automatisation de durée dans un statut', async ({ page }) => {
  await page.route('**/api/auth/refresh', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: '{"accessToken":"e2e"}',
    }),
  )
  await page.route('**/api/auth/session', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ authenticated: true, email: 'e2e@girdra.test', name: 'E2E' }),
    }),
  )
  await page.route('**/api/v1/spaces**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify([{ id: 'space-1', name: 'Maison' }]),
    }),
  )
  await page.route('**/api/v1/folders**', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }),
  )
  await page.route('**/api/v1/lists**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify([
        {
          id: 'list-1',
          ownerId: 'e2e@girdra.test',
          name: 'Travaux',
          spaceId: 'space-1',
          statuses: [
            { id: 'doing', name: 'En cours', group: 'active' },
            { id: 'done', name: 'Terminé', group: 'done' },
          ],
          version: 1,
        },
      ]),
    }),
  )
  await page.route('**/api/v1/workflows**', async (route) => {
    if (route.request().method() === 'GET') {
      return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
    }

    const body = route.request().postDataJSON()
    const workflow = {
      ...body,
      id: 'workflow-1',
      ownerId: 'e2e@girdra.test',
      version: 1,
      active: false,
    }

    return route.fulfill({
      status: 201,
      contentType: 'application/json',
      body: JSON.stringify(workflow),
    })
  })
  await page.route('**/api/v1/workflows/workflow-1/activate**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        id: 'workflow-1',
        ownerId: 'e2e@girdra.test',
        workspaceId: 'space-1',
        name: 'Relancer les travaux',
        version: 2,
        active: true,
        triggers: [
          {
            kind: 'status_age',
            days: 3,
            status: 'En cours',
            locationId: 'list-1',
          },
        ],
        variables: [],
        actions: [],
        retry: { maxAttempts: 1, initialDelay: 0, maxDelay: 0 },
      }),
    }),
  )

  await page.goto('/parametres/automatisations')
  await expect(page.getByRole('heading', { name: 'Automatisations', level: 1 })).toBeVisible()
  await page.getByLabel('Nom').fill('Relancer les travaux')
  await page.getByLabel('Déclencher après (jours)').fill('3')
  await page.getByRole('button', { name: 'Créer et activer' }).click()

  await expect(
    page.getByRole('status').filter({ hasText: 'L’automatisation est activée.' }),
  ).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Relancer les travaux' })).toBeVisible()
  await expect(page.getByText('3 jours · Activée')).toBeVisible()
})
