import { expect, test } from '@playwright/test'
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

test.describe('hiérarchie parent/enfant', () => {
  test('refuse un cycle dans le choix du parent et rattache à un autre élément', async ({
    page,
  }) => {
    const requests = await mockApp(page, tree)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Actions de Rénover la cuisine' }).click()
    await page.getByRole('menuitem', { name: 'Définir le parent…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Parent de Rénover la cuisine' })
    // son propre sous-élément ne peut pas devenir son parent
    await expect(dialog.getByRole('radio', { name: /Choisir les meubles/ })).toBeDisabled()
    await expect(dialog).toContainText('créerait un cycle')

    await dialog.getByText('Appeler le plombier').click()
    await expect(dialog.getByRole('status')).toContainText(
      'Niveau 1 avec 1 sous-élément, sous Appeler le plombier.',
    )
    await dialog.getByRole('button', { name: 'Enregistrer' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'PUT' && r.path.endsWith('/items/p/parent') && r.body?.parentId === 'o',
        ),
      )
      .toBe(true)
  })

  test('détache un enfant et remonte au parent depuis le menu', async ({ page }) => {
    const requests = await mockApp(page, tree)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Actions de Choisir les meubles' }).click()
    await page.getByRole('menuitem', { name: 'Aller au parent' }).click()
    await expect(page).toHaveURL(/item=p/)
    await page.keyboard.press('Escape')

    await page.getByRole('button', { name: 'Actions de Choisir les meubles' }).click()
    await page.getByRole('menuitem', { name: 'Détacher du parent' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'PUT' && r.path.endsWith('/items/c/parent') && r.body?.parentId === '',
        ),
      )
      .toBe(true)
  })

  test('monte un élément parmi ses frères', async ({ page }) => {
    const requests = await mockApp(page, [
      item('a', 'Premier', { order: 1024 }),
      item('b', 'Deuxième', { order: 2048 }),
    ])
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Actions de Deuxième' }).click()
    await expect(page.getByRole('menuitem', { name: 'Descendre' })).toBeDisabled()
    await page.getByRole('menuitem', { name: 'Monter' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'POST' &&
            r.path.endsWith('/items/bulk-update') &&
            Array.isArray(r.body?.items) &&
            (r.body.items as Array<{ id: string; order?: number }>).some(
              (target) =>
                target.id === 'b' && typeof target.order === 'number' && target.order < 1024,
            ),
        ),
      )
      .toBe(true)
  })
})
