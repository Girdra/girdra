import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { mockApp } from './support/lists'

const visit = {
  id: 'template-1',
  name: 'Visite de chantier',
  itemType: 'task',
  description: 'Prévoir les photos et le métré',
  body: '',
  defaultStatus: 'En cours',
  fields: [{ name: 'Priorité', type: 'select', order: 0, options: ['Haute', 'Basse'] }],
  relations: [],
  provenance: 'personal',
  version: 2,
}

test.describe('modèles d’items', () => {
  test('crée, duplique et archive un modèle depuis Paramètres', async ({ page }) => {
    const requests = await mockApp(page, [], [], [], [])
    await page.goto('/parametres/modeles')
    await expect(page.getByRole('heading', { level: 1, name: 'Modèles d’items' })).toBeVisible()
    await expect(page.getByText('Aucun modèle', { exact: true })).toBeVisible()

    await page.getByRole('button', { name: 'Nouveau modèle' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'Nouveau modèle' })
    await dialog.getByLabel('Nom du modèle').fill('Relevé de compteurs')
    await dialog.getByLabel('Description').fill('Eau, gaz, électricité')
    await dialog.getByRole('button', { name: 'Créer le modèle' }).click()
    const list = page.getByRole('list', { name: 'Modèles d’items' })
    await expect(list).toContainText('Relevé de compteurs')
    await expect(list).toContainText('version 1')
    expect(
      requests.some((r) => r.method === 'POST' && r.body?.name === 'Relevé de compteurs'),
    ).toBe(true)

    await page.getByRole('button', { name: 'Dupliquer Relevé de compteurs' }).click()
    await expect(list).toContainText('Relevé de compteurs (copie)')

    await page.getByRole('button', { name: 'Archiver Relevé de compteurs (copie)' }).click()
    await expect(list).not.toContainText('(copie)')
  })

  test('crée un élément depuis un modèle, avec aperçu et valeurs modifiables', async ({ page }) => {
    const requests = await mockApp(page, undefined, [], [], [{ ...visit }])
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Nouvel élément' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'Nouvel élément' })
    await selectDropdown(dialog.getByLabel('Modèle'), 'template-1')
    await expect(dialog.getByLabel('Titre de l’élément')).toHaveValue('Visite de chantier')
    const preview = dialog.getByRole('region', { name: 'Aperçu du modèle' })
    await expect(preview).toContainText('statut En cours')
    await expect(preview).toContainText('Prévoir les photos et le métré')
    await expect(preview).toContainText('Priorité')
    // tout reste modifiable avant la création
    await dialog.getByLabel('Titre de l’élément').fill('Visite du 12 novembre')
    await dialog.getByRole('button', { name: 'Créer' }).click()
    await expect(dialog).toBeHidden()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'PUT' &&
            r.body?.description === 'Prévoir les photos et le métré' &&
            r.body?.status === 'En cours',
        ),
      )
      .toBe(true)
    expect(
      requests.some((r) => r.method === 'POST' && r.body?.title === 'Visite du 12 novembre'),
    ).toBe(true)
  })

  test('enregistre un élément comme modèle depuis son menu', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Actions de Rédiger le devis' }).click()
    await page.getByRole('menuitem', { name: 'Enregistrer comme modèle' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'POST' &&
            r.path === '/api/v1/item-templates' &&
            r.body?.name === 'Rédiger le devis',
        ),
      )
      .toBe(true)
    await expect(page.getByText(/Modèle « Rédiger le devis » enregistré/)).toBeVisible()
  })
})
