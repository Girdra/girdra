import { expect, test } from '@playwright/test'
import { mockApp } from './support/lists'

test.describe('built-in apps', () => {
  test(
    'pins GitHub from the Apps menu, then opens it from the rail',
    { tag: '@desktop' },
    async ({ page }) => {
      const requests = await mockApp(page)
      await page.goto('/lists?listId=list-1')

      await page.getByRole('button', { name: 'Apps', exact: true }).click()
      await page.getByRole('button', { name: 'Pin GitHub to the sidebar' }).click()
      await expect
        .poll(() => requests.filter((request) => request.path === '/api/v1/apps/preferences'))
        .toEqual([
          {
            method: 'PUT',
            path: '/api/v1/apps/preferences',
            body: { version: 1, pinned: ['github'] },
          },
        ])
      await page.keyboard.press('Escape')

      const pinned = page.getByRole('navigation', { name: 'Pinned apps' })
      await pinned.getByRole('link', { name: 'GitHub' }).click()
      await expect(page).toHaveURL(/\/apps\/github\/pull-requests$/)
      await expect(
        page.getByRole('heading', { level: 2, name: 'GitHub', exact: true }),
      ).toBeVisible()

      const sections = page.getByRole('navigation', { name: 'Sections of the GitHub app' })
      await sections.getByRole('link', { name: 'Connector' }).click()
      await expect(page).toHaveURL(/\/apps\/github\/connector$/)
      await expect(
        page.getByRole('heading', { level: 2, name: 'Connector', exact: true }),
      ).toBeVisible()
    },
  )

  test(
    'the list of connectors does not overflow horizontally on a phone',
    { tag: '@mobile' },
    async ({ page }) => {
      await mockApp(page)
      await page.goto('/settings/connectors')
      await expect(page.getByRole('list', { name: 'Connectors' })).toBeVisible()
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      )
      expect(overflow).toBe(0)
    },
  )

  test('the former address of the GitHub connector opens the app', async ({ page }) => {
    await mockApp(page)
    await page.goto('/parametres/connecteurs/github')
    await expect(page).toHaveURL(/\/apps\/github\/connector$/)
  })

  test('the log lists the GitHub callbacks and filters them by status', async ({ page }) => {
    await mockApp(page)
    const callbacks = [
      {
        deliveryId: 'delivery-accepted',
        event: 'pull_request',
        repository: 'Acme/girdra',
        status: 'processed',
        attempts: 1,
        receivedAt: '2026-12-05T09:00:00Z',
      },
      {
        deliveryId: 'delivery-failed',
        event: 'workflow_run',
        repository: 'Acme/girdra',
        status: 'failed',
        attempts: 3,
        lastError: 'Callback processing error.',
        receivedAt: '2026-12-05T10:00:00Z',
      },
    ]
    await page.route(/\/api\/v1\/connectors(?:\?.*)?$/, (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify([{ id: 'github-1', provider: 'github' }]),
      }),
    )
    await page.route('**/api/v1/connectors/github-1/github/webhook-events**', (route) => {
      const status = new URL(route.request().url()).searchParams.get('status')
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(
          status ? callbacks.filter((event) => event.status === status) : callbacks,
        ),
      })
    })
    await page.route('**/api/v1/connectors/github-1/github/sync-errors', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify([
          {
            id: 'sync-error-1',
            repository: 'Acme/girdra',
            message: 'Periodic synchronization error.',
            occurredAt: '2026-12-05T11:00:00Z',
          },
        ]),
      }),
    )

    await page.goto('/apps/github/pull-requests')
    await expect(page.getByText('Periodic synchronization error.')).toHaveCount(0)
    const sections = page.getByRole('navigation', { name: 'Sections of the GitHub app' })
    await sections.getByRole('link', { name: 'Log' }).click()
    await expect(page.getByRole('heading', { name: 'GitHub log' })).toBeVisible()
    await expect(page.getByText('Callback processing error.')).toBeVisible()
    await expect(page.getByText('Periodic synchronization error.')).toBeVisible()
    await expect(page.getByText('Accepted', { exact: true })).toBeVisible()

    await page.getByRole('combobox', { name: 'Filter the log by status' }).click()
    await page.getByRole('option', { name: 'Error', exact: true }).click()
    await expect(page.getByText('Callback processing error.')).toBeVisible()
    await expect(page.getByText('Periodic synchronization error.')).toBeVisible()
    await expect(page.getByText('pull_request', { exact: true })).toHaveCount(0)
  })

  test(
    'the filters of Pull Requests use the lists of the design system and are remembered',
    { tag: '@desktop' },
    async ({ page }) => {
      const requests = await mockApp(page)
      await page.goto('/apps/github/pull-requests')

      const filters = page.getByRole('group', { name: 'Pull request filters' })
      await expect(filters.locator('select, input[type="checkbox"]')).toHaveCount(0)
      await filters.getByRole('combobox', { name: 'Checks' }).click()
      await page.getByRole('option', { name: 'Failed' }).click()
      await expect
        .poll(() => requests.filter((request) => request.path === '/api/v1/apps/preferences'))
        .toEqual([
          {
            method: 'PUT',
            path: '/api/v1/apps/preferences',
            body: {
              version: 1,
              github: {
                pullRequestFilters: {
                  workspaceId: '',
                  repository: '',
                  state: '',
                  author: '',
                  review: '',
                  checks: 'failure',
                },
                pinnedWorkflows: [],
              },
            },
          },
        ])

      await page.reload()
      await expect(
        page
          .getByRole('group', { name: 'Pull request filters' })
          .getByRole('combobox', { name: 'Checks' }),
      ).toHaveText('Failed')
    },
  )
})
