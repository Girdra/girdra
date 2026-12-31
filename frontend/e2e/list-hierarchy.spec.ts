import { expect, test, type Page } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

const item = (id: string, title: string, extra: Partial<Item> = {}): Item => ({
  ...baseItem,
  id,
  title,
  status: 'À faire',
  order: 1024,
  version: 1,
  ...extra,
})
const tree = [
  item('p', 'Rénover la cuisine', { isParent: true }),
  item('c', 'Choisir les meubles', { parentId: 'p', depth: 1, order: 2048 }),
  item('o', 'Appeler le plombier', { order: 3072 }),
]

/** Sur téléphone, colonnes et affichage sont dans « Plus » ; ailleurs dans « Personnaliser ». */
async function openDisplayOptions(page: Page) {
  const customize = page.getByRole('button', { name: 'Personnaliser' })
  const button = (await customize.isVisible())
    ? customize
    : page.getByRole('button', { name: 'Plus' })
  await button.click()
}

test.describe('vue Liste', () => {
  test('affiche la hiérarchie en arbre repliable et en lignes séparées', async ({ page }) => {
    await mockApp(page, tree)
    await page.goto('/listes?listId=list-1')
    // lignes séparées par défaut : l'enfant nomme son parent
    await expect(page.getByText('↳ Rénover la cuisine')).toBeVisible()
    await expect(page.getByLabel('1 sous-élément', { exact: true })).toBeVisible()

    await openDisplayOptions(page)
    await page.getByLabel('Arbre repliable').check()
    await page.keyboard.press('Escape')
    const fold = page.getByRole('button', {
      name: 'Replier les sous-éléments de Rénover la cuisine',
    })
    await expect(fold).toBeVisible()
    await expect(
      page.getByLabel('Titre de Choisir les meubles : Choisir les meubles. Modifier'),
    ).toBeVisible()
    await fold.click()
    await expect(
      page.getByLabel('Titre de Choisir les meubles : Choisir les meubles. Modifier'),
    ).toBeHidden()
    await expect(
      page.getByRole('button', { name: 'Déplier les sous-éléments de Rénover la cuisine' }),
    ).toHaveAttribute('aria-expanded', 'false')

    await openDisplayOptions(page)
    await page.getByLabel('Éléments racine seuls').check()
    await page.keyboard.press('Escape')
    await expect(
      page.getByLabel('Titre de Choisir les meubles : Choisir les meubles. Modifier'),
    ).toBeHidden()
    await expect(page.getByText('Vue modifiée')).toBeVisible()
  })

  test('sélectionne plusieurs éléments et les archive ensemble', async ({ page }) => {
    const requests = await mockApp(page, tree)
    await page.goto('/listes?listId=list-1')
    await page.getByLabel('Sélectionner Appeler le plombier').check()
    // Maj + clic : toute la plage entre le dernier élément coché et celui-ci
    await page.keyboard.down('Shift')
    await page.getByLabel('Sélectionner Rénover la cuisine').click()
    await page.keyboard.up('Shift')
    const bar = page.getByRole('region', { name: 'Actions groupées' })
    await expect(bar).toContainText('3 éléments sélectionnés')
    await bar.getByRole('button', { name: 'Archiver' }).click()
    await expect.poll(() => requests.filter((r) => r.path.endsWith('/archive')).length).toBe(3)
    await expect(page.getByText('3 éléments archivés.')).toBeVisible()
    await expect(page.getByRole('region', { name: 'Actions groupées' })).toBeHidden()
  })

  test('ajoute un élément en ligne dans un groupe, replie un groupe', async ({ page }) => {
    const requests = await mockApp(page, tree)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Ajouter dans À faire' }).click()
    const input = page.getByLabel('Titre du nouvel élément dans À faire')
    await expect(input).toBeFocused()
    await input.fill('Commander le plan de travail')
    await page.keyboard.press('Enter')
    await expect(
      page.getByLabel(
        'Titre de Commander le plan de travail : Commander le plan de travail. Modifier',
      ),
    ).toBeVisible()
    expect(
      requests.some((r) => r.method === 'POST' && r.body?.title === 'Commander le plan de travail'),
    ).toBe(true)

    await page
      .getByRole('button', { name: /^À faire/ })
      .first()
      .click()
    await expect(
      page.getByLabel('Titre de Appeler le plombier : Appeler le plombier. Modifier'),
    ).toBeHidden()
  })

  test('affiche un état vide guidé pour une liste sans élément', async ({ page }) => {
    await mockApp(page, [])
    await page.goto('/listes?listId=list-1')
    await expect(page.getByText('Cette liste est vide')).toBeVisible()
  })
})
