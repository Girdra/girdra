import { expect, test } from '@playwright/test'
import { mockViews } from './support/views'

const linkedPullRequest = /Pull Request #472 Combiner les filtres de vue — Ouverte/

test.describe('Badges de Pull Request dans les vues @bureau', () => {
  test('affiche les mêmes badges dans Liste, Board, Tableau, Cartes et Calendrier', async ({
    page,
  }) => {
    const api = await mockViews(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Liste' }).waitFor()

    await expect.poll(() => api.badgeBatchCalls()).toBe(1)
    expect(api.badgeBatchPublicIDs()).toEqual([['HS-402', 'HS-403']])
    await expect(page.getByRole('link', { name: linkedPullRequest })).toHaveCount(2)

    for (const view of [/^Board/, /^Tableau/, /^Cartes/]) {
      await page.getByRole('tab', { name: view }).click()
      await expect(page.getByRole('link', { name: linkedPullRequest })).toHaveCount(2)
    }

    await page.getByRole('tab', { name: /^Calendrier/ }).click()
    await expect(page.getByRole('link', { name: linkedPullRequest })).toHaveCount(1)
    expect(api.badgeBatchCalls()).toBe(1)
  })

  test('rafraîchit les badges après une modification dans une autre liste', async ({ page }) => {
    const api = await mockViews(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Liste' }).waitFor()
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
