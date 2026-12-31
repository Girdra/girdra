import { expect, test, type Page } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

/**
 * Captures de référence du design system (recette #300). Elles dépendent de la plateforme et des
 * polices : elles ne tournent que sur demande (`pnpm test:visual`) et leurs références sont
 * enregistrées par plateforme. Après un changement voulu : `pnpm test:visual --update-snapshots`.
 */
const items: Item[] = [
  {
    ...baseItem,
    id: 'p',
    title: 'Rénover la cuisine',
    status: 'À faire',
    order: 1024,
    version: 1,
    isParent: true,
    dueAt: '2026-11-20T00:00:00Z',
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
  {
    ...baseItem,
    id: 'o',
    title: 'Appeler le plombier avec un titre très long qui doit se tronquer proprement',
    status: 'Terminé',
    order: 3072,
    version: 1,
  },
]
const notices = [
  {
    id: 'a',
    type: 'comment.reply',
    severity: 'info',
    title: 'Marie a répondu',
    body: 'Merci, je passe jeudi',
    itemId: 'p',
    createdAt: '2026-11-15T09:30:00Z',
    context: { itemTitle: 'Rénover la cuisine' },
  },
  {
    id: 'b',
    type: 'task.assigned',
    severity: 'info',
    title: 'Tâche assignée',
    body: 'Contrôler le détecteur',
    itemId: 'p',
    createdAt: '2026-11-14T09:30:00Z',
    readAt: '2026-11-14T10:00:00Z',
  },
]

const SCREENS: Array<{ name: string; path: string; open?: (page: Page) => Promise<void> }> = [
  { name: 'liste', path: '/listes?listId=list-1' },
  { name: 'board', path: '/listes?listId=list-1&view=builtin:board:list-1' },
  { name: 'tableau', path: '/listes?listId=list-1&view=builtin:table:list-1' },
  {
    name: 'panneau',
    path: '/listes?listId=list-1',
    open: async (page) => {
      await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
      await page.getByRole('dialog', { name: 'Détail de l’élément' }).waitFor()
    },
  },
  { name: 'types', path: '/parametres/types' },
  { name: 'modeles', path: '/parametres/modeles' },
  { name: 'inbox', path: '/notifications' },
]

for (const scheme of ['light', 'dark'] as const) {
  for (const screen of SCREENS) {
    test(`capture : ${screen.name} (${scheme})`, async ({ page }) => {
      await page.clock.setFixedTime(new Date('2026-11-15T10:00:00Z'))
      await page.emulateMedia({ colorScheme: scheme })
      await mockApp(
        page,
        items.map((entry) => ({ ...entry })),
      )
      await page.route('**/api/v1/notifications**', (route) =>
        route.request().method() === 'GET' ? route.fulfill({ json: notices }) : route.fallback(),
      )
      await page.goto(screen.path)
      await page.waitForLoadState('networkidle')
      await screen.open?.(page)
      await page.waitForTimeout(500)
      await expect(page).toHaveScreenshot(`${screen.name}-${scheme}.png`, {
        animations: 'disabled',
        maxDiffPixelRatio: 0.01,
      })
    })
  }
}
