import { expect, test } from '@playwright/test'

test('creates and enables an automation on the time spent in a status', async ({ page }) => {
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
      body: JSON.stringify([{ id: 'space-1', name: 'Home' }]),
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
          name: 'Works',
          spaceId: 'space-1',
          statuses: [
            { id: 'doing', name: 'In progress', group: 'active' },
            { id: 'done', name: 'Done', group: 'done' },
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
        name: 'Follow up on the works',
        version: 2,
        active: true,
        triggers: [
          {
            kind: 'status_age',
            days: 3,
            status: 'In progress',
            locationId: 'list-1',
          },
        ],
        variables: [],
        actions: [],
        retry: { maxAttempts: 1, initialDelay: 0, maxDelay: 0 },
      }),
    }),
  )

  await page.goto('/settings/automations')
  await expect(page.getByRole('heading', { name: 'Automations', level: 1 })).toBeVisible()
  await page.getByLabel('Name').fill('Follow up on the works')
  await page.getByLabel('Start after (days)').fill('3')
  await page.getByRole('button', { name: 'Create and turn on' }).click()

  await expect(page.getByRole('status').filter({ hasText: 'The automation is on.' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Follow up on the works' })).toBeVisible()
  await expect(page.getByText('3 days · On')).toBeVisible()
})
