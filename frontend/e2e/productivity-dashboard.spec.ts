import { expect, test } from '@playwright/test'

test('builds a list dashboard and shows its server indicators', async ({ page }) => {
  const saved = {
    id: 'dashboard-e2e',
    ownerId: 'e2e@girdra.test',
    name: 'My dashboard',
    listIds: ['list-1'],
    widgets: [
      { id: 'count', title: 'Count', kind: 'count' },
      { id: 'progress', title: 'Progress', kind: 'progress' },
      { id: 'deadline', title: 'Next due date', kind: 'deadline' },
      { id: 'distribution', title: 'Distribution', kind: 'distribution', field: 'status' },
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
        { id: 'list-1', name: 'Tasks', domain: 'tasks', visibility: 'private' },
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
          { id: 'count', title: 'Items to follow', kind: 'count', count: 5 },
          { id: 'progress', title: 'Progress', kind: 'progress', progress: 40 },
          {
            id: 'deadline',
            title: 'Next due date',
            kind: 'deadline',
            dueAt: '2026-09-12T00:00:00Z',
          },
          {
            id: 'distribution',
            title: 'Distribution',
            kind: 'distribution',
            byValue: { done: 2 },
          },
        ],
      }),
    }),
  )

  await page.goto('/dashboards')
  await expect(page.getByRole('heading', { name: 'Configurable dashboard' })).toBeVisible()
  await page.getByRole('checkbox', { name: 'Distribution' }).check()
  await page.getByRole('button', { name: 'Create the dashboard' }).click()
  await expect
    .poll(() => submitted?.widgets)
    .toContainEqual(expect.objectContaining({ kind: 'distribution', field: 'status' }))
  await expect(page.getByText('5 items')).toBeVisible()
  await expect(page.getByText('40%')).toBeVisible()
  await expect(page.getByText('Sep 12, 2026')).toBeVisible()
  await expect(page.getByText('done: 2')).toBeVisible()
})
