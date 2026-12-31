import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

const bug = {
  id: 'type-bug',
  name: 'Bug',
  singularName: 'Bug',
  pluralName: 'Bugs',
  icon: 'bug',
  color: 'red',
  description: '',
  order: 1,
  statuses: ['En cours'],
  fields: [],
  defaultForLists: false,
  active: true,
  version: 1,
}

test.describe('types de tâches', () => {
  test('affiche la configuration dès la réponse API même si ses tableaux sont nuls', async ({
    page,
  }) => {
    await mockApp(page, [], [], [{ ...bug, statuses: null, fields: null }])

    await page.goto('/parametres/types')

    await expect(page.getByRole('heading', { level: 1, name: 'Types de tâches' })).toBeVisible()
    await expect(page.getByRole('list', { name: 'Types de tâches' })).toContainText('Bug')
    await expect(page.getByRole('button', { name: 'Modifier Bug' })).toBeVisible()
  })

  test('crée, modifie et retire un type en le transférant vers une cible', async ({ page }) => {
    const requests = await mockApp(page, [], [], [{ ...bug }])
    await page.goto('/parametres/types')
    await expect(page.getByRole('heading', { level: 1, name: 'Types de tâches' })).toBeVisible()
    const list = page.getByRole('list', { name: 'Types de tâches' })
    await expect(list).toContainText('Bug')

    await page.getByRole('button', { name: 'Nouveau type' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'Nouveau type de tâche' })
    await dialog.getByLabel('Nom', { exact: true }).fill('Jalon')
    await dialog.getByRole('button', { name: 'Jalon' }).first().click()
    await dialog.getByLabel('Vert').check({ force: true })
    await expect(dialog.getByText('Aperçu')).toBeVisible()
    await dialog.getByRole('button', { name: 'Créer le type' }).click()
    await expect(list).toContainText('Jalon')
    expect(
      requests.some(
        (r) => r.method === 'POST' && r.path === '/api/v1/task-types' && r.body?.color === 'green',
      ),
    ).toBe(true)

    await page.getByRole('button', { name: 'Modifier Jalon' }).click()
    await page.getByRole('dialog').getByLabel('Description').fill('Étape clé du chantier')
    await page.getByRole('dialog').getByRole('button', { name: 'Enregistrer' }).click()
    await expect(list).toContainText('Étape clé du chantier')

    await page.getByRole('button', { name: 'Retirer Jalon' }).click()
    const retire = page.getByRole('dialog', { name: 'Retirer le type « Jalon »' })
    await selectDropdown(retire.getByLabel('Type de remplacement'), 'type-bug')
    await retire.getByRole('button', { name: 'Transférer et retirer' }).click()
    await expect(list).not.toContainText('Jalon')
    await expect(list).toContainText('Bug')
    expect(
      requests.some(
        (r) =>
          r.method === 'POST' &&
          r.path === '/api/v1/task-types/type-2/replace-and-archive' &&
          r.body?.targetTypeId === 'type-bug',
      ),
    ).toBe(true)
    await page.getByRole('button', { name: /Afficher les types archivés/ }).click()
    await page.getByRole('button', { name: 'Restaurer Jalon' }).click()
    await expect(list).toContainText('Jalon')
  })

  test('mappe le type de base task et utilise la cible comme type par défaut', async ({ page }) => {
    const requests = await mockApp(page, [], [], [{ ...bug }])
    await page.goto('/parametres/types')
    await page.getByRole('button', { name: 'Mapper vers un type configuré' }).click()

    const dialog = page.getByRole('dialog', { name: 'Mapper la valeur de base « task »' })
    await selectDropdown(dialog.getByLabel('Type de remplacement'), 'type-bug')
    await dialog.getByRole('button', { name: 'Mapper et remplacer' }).click()
    await expect(page.getByRole('list', { name: 'Types de tâches' })).toContainText('par défaut')
    expect(
      requests.some(
        (request) =>
          request.method === 'POST' &&
          request.path === '/api/v1/task-types/base-task/replace' &&
          request.body?.targetTypeId === 'type-bug' &&
          request.body?.version === 1,
      ),
    ).toBe(true)

    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Nouvel élément' }).first().click()
    await expect(
      page.getByRole('dialog', { name: 'Nouvel élément' }).getByLabel('Type'),
    ).toContainText('Bug')
  })

  test('propose les types configurés pour changer le type d’un élément', async ({ page }) => {
    const items: Item[] = [
      {
        ...baseItem,
        id: 'a',
        title: 'Réparer le robinet',
        status: 'À faire',
        order: 1,
        version: 1,
      },
    ]
    await mockApp(page, items, [], [{ ...bug }])
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="a"]').click({ position: { x: 4, y: 4 } })
    const dialog = page.getByRole('dialog', { name: 'Détail de l’élément' })
    const select = dialog.getByLabel('Type', { exact: true })
    await select.click()
    await expect(page.getByRole('option')).toHaveText(['Bug', 'task'])
    await page.keyboard.press('Escape')
    await selectDropdown(select, 'Bug')
    await expect(dialog.getByText('Enregistré')).toBeVisible()
    // la puce du type vient de la configuration
    await expect(page.locator('[data-dnd-id="a"]')).toBeVisible()
  })

  test('crée un élément du type choisi avec son statut par défaut', async ({ page }) => {
    const requests = await mockApp(page, [], [], [{ ...bug }])
    await page.goto('/listes?listId=list-1')
    await expect(page.getByRole('heading', { level: 1, name: 'Maison' })).toBeVisible()
    await page.getByRole('button', { name: 'Nouvel élément' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'Nouvel élément' })
    await selectDropdown(dialog.getByLabel('Type'), 'Bug')
    await dialog.getByLabel('Titre de l’élément').fill('Fuite sous l’évier')
    await dialog.getByRole('button', { name: 'Créer' }).click()
    await expect
      .poll(() => requests.some((r) => r.method === 'POST' && r.body?.type === 'Bug'))
      .toBe(true)
    await expect
      .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.status === 'En cours'))
      .toBe(true)
  })
})
