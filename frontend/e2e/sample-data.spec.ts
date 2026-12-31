import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { mockApp } from './support/lists'

const settings = {
  googleClientId: '',
  googleClientSecretConfigured: false,
  googleRedirectUrl: '',
  allowedGoogleEmail: 'owner@girdra.test',
  sessionSecretConfigured: true,
  appDomain: 'girdra.test',
  authDisabled: true,
  version: 1,
  activeVersion: 1,
  updatedAt: '2026-08-22T12:00:00Z',
  refresh: {},
}

async function openSettings(page: Page, items: number) {
  let left = items
  await mockApp(page)
  await page.route('**/api/v1/settings/runtime', (route) => route.fulfill({ json: settings }))
  await page.route('**/api/v1/sample-data', (route) => {
    if (route.request().method() === 'DELETE') {
      left = 0
      return route.fulfill({ json: { removed: items - 1, kept: 1 } })
    }
    return route.fulfill({ json: { items: left } })
  })
  await page.goto('/parametres')
  await expect(page.getByRole('heading', { name: 'Application et propriétaire' })).toBeVisible()
}

test('removes the sample data from the settings', async ({ page }) => {
  await openSettings(page, 5)
  const card = page.getByTestId('sample-data-card')
  await expect(card).toBeVisible()

  const result = await new AxeBuilder({ page })
    .include('[data-testid="sample-data-card"]')
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .analyze()
  expect(result.violations).toEqual([])

  page.once('dialog', (dialog) => void dialog.accept())
  await card.getByRole('button', { name: 'Remove sample data' }).click()
  await expect(card.getByRole('status')).toContainText('4 sample items moved to the archives.')
  await expect(card.getByRole('status')).toContainText('1 sample item kept')

  await page.reload()
  await expect(page.getByRole('heading', { name: 'Application et propriétaire' })).toBeVisible()
  await expect(card).toHaveCount(0)
})
