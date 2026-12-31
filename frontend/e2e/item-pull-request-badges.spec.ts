import { expect, test } from '@playwright/test'
import { mockViews } from './support/views'

const linkedPullRequest = /Pull request #472 Combine the view filters — Open/

test.describe('Pull Request badges in the views @desktop', () => {
  test('shows the same badges in List, Board, Table, Cards and Calendar', async ({ page }) => {
    const api = await mockViews(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'List' }).waitFor()

    await expect.poll(() => api.badgeBatchCalls()).toBe(1)
    expect(api.badgeBatchPublicIDs()).toEqual([['HS-402', 'HS-403']])
    await expect(page.getByRole('link', { name: linkedPullRequest })).toHaveCount(2)

    for (const view of [/^Board/, /^Table/, /^Cards/]) {
      await page.getByRole('tab', { name: view }).click()
      await expect(page.getByRole('link', { name: linkedPullRequest })).toHaveCount(2)
    }

    await page.getByRole('tab', { name: /^Calendar/ }).click()
    await expect(page.getByRole('link', { name: linkedPullRequest })).toHaveCount(1)
    expect(api.badgeBatchCalls()).toBe(1)
  })

  test('refreshes the badges after a change in another list', async ({ page }) => {
    const api = await mockViews(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'List' }).waitFor()
    await expect.poll(() => api.linkBadgeCalls()).toBe(1)

    await page.evaluate(() => {
      window.dispatchEvent(
        new CustomEvent('girdra:live-update', {
          detail: { resource: 'item', listId: 'another-list' },
        }),
      )
    })

    await expect.poll(() => api.linkBadgeCalls()).toBe(2)
  })
})
