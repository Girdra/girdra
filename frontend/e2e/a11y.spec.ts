import AxeBuilder from '@axe-core/playwright'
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
  {
    ...baseItem,
    id: 'o',
    title: 'Appeler le plombier',
    status: 'Terminé',
    order: 3072,
    version: 1,
  },
]

/** Violations critiques ou graves : c'est le seuil de l'acceptation (#298). */
async function violations(page: Page, skip: string[] = []) {
  const result = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .disableRules(skip)
    .analyze()
  return result.violations
    .filter((violation) => violation.impact === 'critical' || violation.impact === 'serious')
    .map((violation) => ({
      id: violation.id,
      impact: violation.impact,
      help: violation.help,
      nodes: violation.nodes.slice(0, 4).map(
        (node) =>
          `${node.target.join(' ')} :: ${node.html.slice(0, 160)} :: ${node.any
            .map((c) => c.message)
            .join(' | ')
            .slice(0, 220)}`,
      ),
    }))
}

const VIEW_DOMAIN = 'follow_up_list'

const SCREENS: Array<{
  name: string
  path: string
  ready: string
  skip?: string[]
  open?: (page: Page) => Promise<void>
}> = [
  { name: 'liste', path: '/listes?listId=list-1', ready: 'Rénover la cuisine' },
  {
    name: 'panneau d’un élément',
    path: '/listes?listId=list-1',
    ready: 'Rénover la cuisine',
    open: async (page) => {
      await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
      await page.getByRole('dialog', { name: 'Détail de l’élément' }).waitFor()
    },
  },
  ...['board', 'table'].map((kind) => ({
    name: `vue ${kind}`,
    path: `/listes?listId=list-1&view=builtin:${kind}:list-1`,
    ready: 'Rénover la cuisine',
  })),
  ...['calendar', 'cards'].map((kind) => ({
    name: `vue ${kind}`,
    path: `/listes?listId=list-1&view=saved-${kind}`,
    ready: kind === 'calendar' ? 'Sans échéance' : 'Rénover la cuisine',
  })),
  {
    name: 'création d’un élément',
    path: '/listes?listId=list-1',
    ready: 'Rénover la cuisine',
    open: async (page) => {
      await page
        .getByRole('button', { name: /Nouvel élément/ })
        .first()
        .click()
      await page.getByRole('dialog', { name: 'Nouvel élément' }).waitFor()
    },
  },
  {
    name: 'choix du parent',
    path: '/listes?listId=list-1',
    ready: 'Rénover la cuisine',
    open: async (page) => {
      await page.getByRole('button', { name: 'Actions de Appeler le plombier' }).click()
      await page.getByRole('menuitem', { name: 'Définir le parent…' }).click()
      await page.getByRole('dialog', { name: /Parent de/ }).waitFor()
    },
  },
  {
    name: 'menu d’actions',
    // reka-ui masque le reste de la page (aria-hidden) et piège le focus tant que le menu est ouvert
    skip: ['aria-hidden-focus'],
    path: '/listes?listId=list-1',
    ready: 'Rénover la cuisine',
    open: async (page) => {
      await page.getByRole('button', { name: 'Actions de Appeler le plombier' }).click()
      await page.getByRole('menu').waitFor()
    },
  },
  {
    name: 'éditeur de récurrence',
    path: '/listes?listId=list-1',
    ready: 'Rénover la cuisine',
    open: async (page) => {
      await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
      await page.getByRole('button', { name: 'Répéter' }).click()
      await page.getByRole('dialog', { name: 'Répéter cet élément' }).waitFor()
    },
  },
  { name: 'types de tâches', path: '/parametres/types', ready: 'Types de tâches' },
  { name: 'modèles d’items', path: '/parametres/modeles', ready: 'Modèles d’items' },
  { name: 'Inbox', path: '/notifications', ready: 'non lue' },
  { name: 'dépôts GitHub', path: '/apps/github/connecteur', ready: 'acme/mobile' },
  {
    name: 'automatismes d’un dépôt GitHub',
    path: '/apps/github/connecteur',
    ready: 'acme/mobile',
    open: async (page) => {
      await page.getByRole('button', { name: 'Modifier acme/mobile' }).click()
      await page.getByRole('dialog', { name: 'acme/mobile' }).waitFor()
    },
  },
]

for (const scheme of ['light', 'dark'] as const) {
  for (const screen of SCREENS) {
    test(
      `accessibilité : ${screen.name} (${scheme})`,
      { tag: scheme === 'dark' ? '@bureau' : [] },
      async ({ page }) => {
        // le thème sombre ne change pas la structure : on ne le rejoue pas sur téléphone (CI lente)
        await page.emulateMedia({ colorScheme: scheme })
        await mockApp(
          page,
          items.map((entry) => ({ ...entry })),
        )
        if (screen.path.startsWith('/apps/github')) await mockGitHub(page)
        // vues enregistrées Calendrier et Cartes : elles n'existent pas parmi les vues natives
        await page.route('**/api/v1/saved-views', (route) =>
          route.fulfill({
            json: ['calendar', 'cards'].map((kind) => ({
              id: `saved-${kind}`,
              ownerId: 'e2e',
              name: kind,
              domain: VIEW_DOMAIN,
              filters: {},
              sort: '',
              groupBy: '',
              density: 'confortable',
              configuration: { kind, listIds: ['list-1'] },
              location: { level: 'list', id: 'list-1' },
              pinned: true,
              version: 1,
            })),
          }),
        )
        await page.goto(screen.path)
        await expect(page.getByText(screen.ready, { exact: false }).first()).toBeVisible()
        await screen.open?.(page)
        // chargements et transitions de couleur terminés : axe lit des états stables
        await page.waitForLoadState('networkidle')
        await page.waitForTimeout(400)
        const found = await violations(page, screen.skip)
        if (found.length) console.log('AXE', screen.name, scheme, JSON.stringify(found))
        expect(found).toEqual([])
      },
    )
  }
}
