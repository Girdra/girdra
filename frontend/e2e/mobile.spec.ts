import { expect, test } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

const items: Item[] = [
  {
    ...baseItem,
    id: 'p',
    title: 'Rénover la cuisine',
    status: 'À faire',
    order: 1024,
    version: 1,
    isParent: true,
  },
  {
    ...baseItem,
    id: 'c',
    title: 'Choisir les meubles',
    status: 'En cours',
    order: 2048,
    version: 1,
    parentId: 'p',
    depth: 1,
  },
]

test.describe('téléphone', { tag: '@mobile' }, () => {
  test('la navigation basse mène à l’Inbox, à la recherche et au tiroir des listes', async ({
    page,
  }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/listes?listId=list-1')
    // La navigation initiale ferme le tiroir une fois terminée : on attend la page avant de l'ouvrir.
    await expect(page.getByRole('heading', { level: 1, name: 'Maison' })).toBeVisible()
    const nav = page.getByRole('navigation', { name: 'Navigation mobile' })
    for (const name of ['Listes', 'Inbox', 'Recherche', 'Moi'])
      await expect(nav).toContainText(name)
    // collée au bas de l'écran, à portée du pouce
    const box = (await nav.boundingBox())!
    expect(box.y + box.height).toBeGreaterThan((page.viewportSize()?.height ?? 0) - 2)

    await nav.getByRole('button', { name: /Listes/ }).click()
    await expect(page.getByRole('dialog', { name: 'Menu principal' })).toBeVisible()
    await page.keyboard.press('Escape')

    await nav.getByRole('button', { name: /Recherche/ }).click()
    await expect(page.getByRole('dialog').first()).toBeVisible()
    await page.keyboard.press('Escape')

    await nav.getByRole('link', { name: /Inbox/ }).click()
    await expect(page).toHaveURL(/\/notifications/)
    await expect(nav.getByRole('link', { name: /Inbox/ })).toHaveAttribute('aria-current', 'page')
  })

  test('le bouton flottant crée un élément', async ({ page }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Nouvel élément' }).click()
    await expect(page.getByRole('dialog', { name: 'Nouvel élément' })).toBeVisible()
  })

  test('un tableau devient des cartes lisibles', async ({ page }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/listes?listId=list-1&view=builtin:table:list-1')
    await expect(page.getByRole('table')).toHaveCount(0)
    await expect(page.getByText('Rénover la cuisine')).toBeVisible()
    await expect(page.getByText('Choisir les meubles')).toBeVisible()
  })

  test('le menu « ⋯ » s’ouvre en feuille au bas de l’écran', async ({ page }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Actions de Rénover la cuisine' }).click()
    const menu = page.getByRole('menu', { name: 'Actions de Rénover la cuisine' })
    await expect(menu).toBeVisible()
    const box = (await menu.boundingBox())!
    const { width, height } = page.viewportSize()!
    expect(box.width).toBeGreaterThanOrEqual(width - 2)
    expect(box.y + box.height).toBeGreaterThan(height - 2)
  })

  test('un élément s’ouvre en plein écran', async ({ page }) => {
    await mockApp(
      page,
      items.map((entry) => ({ ...entry })),
    )
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
    const panel = page.getByRole('dialog', { name: 'Détail de l’élément' })
    await expect(panel).toBeVisible()
    const box = (await panel.boundingBox())!
    const { width, height } = page.viewportSize()!
    expect(box.width).toBeGreaterThanOrEqual(width - 2)
    expect(box.height).toBeGreaterThanOrEqual(height - 2)
  })
})
