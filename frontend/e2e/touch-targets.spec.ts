import { expect, test, type Page } from '@playwright/test'
import { mockGitHub } from './support/github'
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

/** Contrôles visibles plus petits que `min` px, hors texte courant et contrôles masqués. */
async function smallTargets(page: Page) {
  return page.evaluate(() => {
    const out: string[] = []
    const selector =
      'button, a[href], input:not([type=hidden]), select, textarea, [role=tab], [role=menuitem], [role=menuitemcheckbox]'
    for (const el of document.querySelectorAll<HTMLElement>(selector)) {
      const rect = el.getBoundingClientRect()
      if (rect.width === 0 || rect.height === 0 || getComputedStyle(el).visibility === 'hidden')
        continue
      if (el.closest('.sr-only, [aria-hidden="true"]')) continue
      // un lien au fil d'une phrase n'a pas à être agrandi (WCAG 2.5.8)
      if (el.tagName === 'A' && el.parentElement?.matches('p, li, span, dd')) continue
      // une case ou un bouton radio natif ne se redimensionne qu'à 28 px : 24 px au moins
      const native = el instanceof HTMLInputElement && ['checkbox', 'radio'].includes(el.type)
      const min = native ? 24 : 44
      if (rect.width < min - 0.5 || rect.height < min - 0.5) {
        const name =
          el.getAttribute('aria-label') || el.textContent || el.getAttribute('placeholder') || ''
        out.push(
          `${el.tagName.toLowerCase()} ${Math.round(rect.width)}×${Math.round(rect.height)} « ${name.trim().slice(0, 40)} »`,
        )
      }
    }
    return out
  })
}

const SCREENS: Array<{ name: string; path: string; open?: (page: Page) => Promise<void> }> = [
  { name: 'liste', path: '/listes?listId=list-1' },
  { name: 'board', path: '/listes?listId=list-1&view=builtin:board:list-1' },
  { name: 'tableau', path: '/listes?listId=list-1&view=builtin:table:list-1' },
  { name: 'types de tâches', path: '/parametres/types' },
  { name: 'modèles', path: '/parametres/modeles' },
  { name: 'Inbox', path: '/notifications' },
  {
    name: 'automatismes d’un dépôt GitHub',
    path: '/apps/github/connecteur',
    open: async (page) => {
      await page.getByRole('button', { name: 'Modifier acme/mobile' }).click()
      await page.getByRole('dialog', { name: 'acme/mobile' }).waitFor()
    },
  },
  {
    name: 'panneau d’un élément',
    path: '/listes?listId=list-1',
    open: async (page) => {
      await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
      await page.getByRole('dialog', { name: 'Détail de l’élément' }).waitFor()
    },
  },
  {
    name: 'création d’un élément',
    path: '/listes?listId=list-1',
    open: async (page) => {
      await page
        .getByRole('button', { name: /Nouvel élément/ })
        .first()
        .click()
      await page.getByRole('dialog', { name: 'Nouvel élément' }).waitFor()
    },
  },
]

test.describe('cibles tactiles', { tag: '@mobile' }, () => {
  for (const screen of SCREENS) {
    test(`au moins 44 px : ${screen.name}`, async ({ page }) => {
      await mockApp(
        page,
        items.map((entry) => ({ ...entry })),
      )
      if (screen.path.startsWith('/apps/github')) await mockGitHub(page)
      await page.goto(screen.path)
      await page.waitForLoadState('networkidle')
      await screen.open?.(page)
      await page.waitForTimeout(400)
      expect(await smallTargets(page)).toEqual([])
    })
  }
})
