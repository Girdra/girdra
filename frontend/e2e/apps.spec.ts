import { expect, test } from '@playwright/test'
import { mockApp } from './support/lists'

test.describe('apps intégrées', () => {
  test(
    'épingler GitHub depuis le menu Apps puis l’ouvrir depuis le rail',
    { tag: '@bureau' },
    async ({ page }) => {
      const requests = await mockApp(page)
      await page.goto('/listes?listId=list-1')

      await page.getByRole('button', { name: 'Apps', exact: true }).click()
      await page.getByRole('button', { name: 'Épingler GitHub dans la barre latérale' }).click()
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

      const pinned = page.getByRole('navigation', { name: 'Apps épinglées' })
      await pinned.getByRole('link', { name: 'GitHub' }).click()
      await expect(page).toHaveURL(/\/apps\/github\/pull-requests$/)
      await expect(
        page.getByRole('heading', { level: 2, name: 'GitHub', exact: true }),
      ).toBeVisible()

      const sections = page.getByRole('navigation', { name: 'Sections de l’app GitHub' })
      await sections.getByRole('link', { name: 'Connecteur' }).click()
      await expect(page).toHaveURL(/\/apps\/github\/connecteur$/)
      await expect(
        page.getByRole('heading', { level: 2, name: 'Connecteur', exact: true }),
      ).toBeVisible()
    },
  )

  test(
    'la liste des connecteurs ne déborde pas horizontalement sur téléphone',
    { tag: '@mobile' },
    async ({ page }) => {
      await mockApp(page)
      await page.goto('/parametres/connecteurs')
      await expect(page.getByRole('list', { name: 'Connecteurs' })).toBeVisible()
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      )
      expect(overflow).toBe(0)
    },
  )

  test('l’ancienne adresse du connecteur GitHub ouvre l’app', async ({ page }) => {
    await mockApp(page)
    await page.goto('/parametres/connecteurs/github')
    await expect(page).toHaveURL(/\/apps\/github\/connecteur$/)
  })

  test('le journal liste et filtre les callbacks GitHub par statut', async ({ page }) => {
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
        lastError: 'Erreur de traitement du callback.',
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
            message: 'Erreur de synchronisation périodique.',
            occurredAt: '2026-12-05T11:00:00Z',
          },
        ]),
      }),
    )

    await page.goto('/apps/github/pull-requests')
    await expect(page.getByText('Erreur de synchronisation périodique.')).toHaveCount(0)
    const sections = page.getByRole('navigation', { name: 'Sections de l’app GitHub' })
    await sections.getByRole('link', { name: 'Journal' }).click()
    await expect(page.getByRole('heading', { name: 'Journal GitHub' })).toBeVisible()
    await expect(page.getByText('Erreur de traitement du callback.')).toBeVisible()
    await expect(page.getByText('Erreur de synchronisation périodique.')).toBeVisible()
    await expect(page.getByText('Accepté', { exact: true })).toBeVisible()

    await page.getByRole('combobox', { name: 'Filtrer le journal par statut' }).click()
    await page.getByRole('option', { name: 'Erreur', exact: true }).click()
    await expect(page.getByText('Erreur de traitement du callback.')).toBeVisible()
    await expect(page.getByText('Erreur de synchronisation périodique.')).toBeVisible()
    await expect(page.getByText('pull_request', { exact: true })).toHaveCount(0)
  })

  test(
    'les filtres des Pull Requests utilisent les listes du design system et sont mémorisés',
    { tag: '@bureau' },
    async ({ page }) => {
      const requests = await mockApp(page)
      await page.goto('/apps/github/pull-requests')

      const filters = page.getByRole('group', { name: 'Filtres des Pull Requests' })
      await expect(filters.locator('select, input[type="checkbox"]')).toHaveCount(0)
      await filters.getByRole('combobox', { name: 'Checks' }).click()
      await page.getByRole('option', { name: 'Échec' }).click()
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
          .getByRole('group', { name: 'Filtres des Pull Requests' })
          .getByRole('combobox', { name: 'Checks' }),
      ).toHaveText('Échec')
    },
  )
})
