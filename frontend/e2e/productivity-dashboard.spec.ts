import { expect, test } from '@playwright/test'

test('compose un tableau de bord de liste et affiche ses indicateurs serveur', async ({ page }) => {
  const saved = {
    id: 'dashboard-e2e',
    ownerId: 'e2e@girdra.test',
    name: 'Mon tableau de bord',
    listIds: ['list-1'],
    widgets: [
      { id: 'count', title: 'Comptage', kind: 'count' },
      { id: 'progress', title: 'Progression', kind: 'progress' },
      { id: 'deadline', title: 'Prochaine échéance', kind: 'deadline' },
      { id: 'distribution', title: 'Répartition', kind: 'distribution', field: 'status' },
    ],
    version: 1,
  }
  let submitted: Record<string, unknown> | undefined
  await page.route('**/api/auth/refresh', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: '{"accessToken":"e2e"}' }),
  )
  await page.route('**/api/auth/session', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ authenticated: true, email: 'e2e@girdra.test', name: 'E2E' }),
    }),
  )
  await page.route('**/api/v1/lists**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify([
        { id: 'list-1', name: 'Tâches', domain: 'tasks', visibility: 'private' },
      ]),
    }),
  )
  await page.route('**/api/v1/saved-views', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }),
  )
  await page.route('**/api/v1/fields**', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }),
  )
  await page.route('**/api/v1/dashboards', async (route) => {
    if (route.request().method() === 'POST') {
      submitted = route.request().postDataJSON() as Record<string, unknown>
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(saved),
      })
    } else {
      await route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
    }
  })
  await page.route('**/api/v1/dashboards/dashboard-e2e/read-model', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        dashboard: saved,
        widgets: [
          { id: 'count', title: 'Éléments à suivre', kind: 'count', count: 5 },
          { id: 'progress', title: 'Progression', kind: 'progress', progress: 40 },
          {
            id: 'deadline',
            title: 'Prochaine échéance',
            kind: 'deadline',
            dueAt: '2026-09-12T00:00:00Z',
          },
          {
            id: 'distribution',
            title: 'Répartition',
            kind: 'distribution',
            byValue: { terminé: 2 },
          },
        ],
      }),
    }),
  )

  await page.goto('/tableaux-de-bord')
  await expect(page.getByRole('heading', { name: 'Tableau de bord configurable' })).toBeVisible()
  await page.getByRole('checkbox', { name: 'Répartition' }).check()
  await page.getByRole('button', { name: 'Créer le tableau de bord' }).click()
  await expect
    .poll(() => submitted?.widgets)
    .toContainEqual(expect.objectContaining({ kind: 'distribution', field: 'status' }))
  await expect(page.getByText('5 éléments')).toBeVisible()
  await expect(page.getByText('40 %')).toBeVisible()
  await expect(page.getByText('12/09/2026')).toBeVisible()
  await expect(page.getByText('terminé : 2')).toBeVisible()
})
