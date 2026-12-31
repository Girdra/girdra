import { expect, test } from '@playwright/test'
import { mockViews } from './support/views'

const TABLE_VIEW = 'house:install:list-1:table'

test.describe('Tri par identifiant Girdra @bureau', () => {
  test('trie les lignes par HS-XXX et restaure le tri enregistré', async ({ page }) => {
    const api = await mockViews(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Tableau' }).waitFor()
    await page.getByRole('tab', { name: 'Tableau' }).click()

    await page.getByRole('button', { name: 'Trier', exact: true }).click()
    await page.getByRole('button', { name: 'Ajouter un tri' }).click()
    await page.getByRole('combobox', { name: 'Champ du tri 1' }).click()
    await page.getByRole('option', { name: 'Identifiant Girdra' }).click()
    await page.getByRole('combobox', { name: 'Sens du tri 1' }).click()
    await page.getByRole('option', { name: 'Décroissant' }).click()

    const rows = page.locator('tbody tr')
    await expect(rows.nth(0)).toContainText('Changer la chaudière')
    await expect(rows.nth(1)).toContainText('Peindre le salon')

    await page.getByRole('button', { name: 'Options d’enregistrement' }).click()
    await page.getByRole('switch').click()
    await page.keyboard.press('Escape')
    await expect
      .poll(
        () =>
          (
            api.views().find((view) => view.id === TABLE_VIEW)?.configuration as
              { sorts?: Array<{ field: string; direction: string }> } | undefined
          )?.sorts,
      )
      .toEqual([{ field: 'publicId', direction: 'desc' }])

    await page.reload()
    await page.getByRole('tab', { name: 'Tableau' }).waitFor()
    await page.getByRole('tab', { name: 'Tableau' }).click()
    await expect(rows.nth(0)).toContainText('Changer la chaudière')
    await expect(rows.nth(1)).toContainText('Peindre le salon')
  })
})
