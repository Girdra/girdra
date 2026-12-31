import { selectDropdown } from './support/dropdown'
import { expect, test, type Page } from '@playwright/test'

type Notice = Record<string, unknown>
const notice = (id: string, extra: Notice = {}): Notice => ({
  id,
  type: 'task.assigned',
  severity: 'info',
  title: `Tâche ${id}`,
  body: `Contrôler ${id}`,
  itemId: 'item-1',
  createdAt: '2026-08-20T10:00:00Z',
  context: { itemTitle: 'Détecteur de fumée' },
  ...extra,
})

/** API simulée de l'Inbox : chaque notification vit dans un onglet, les actions la déplacent. */
async function mockInbox(page: Page, initial: Notice[]) {
  const state = new Map<string, { notice: Notice; tab: string; read: boolean }>(
    initial.map((entry) => [String(entry.id), { notice: entry, tab: 'primary', read: false }]),
  )
  const calls: string[] = []
  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const { pathname, search } = new URL(request.url())
    if (!pathname.startsWith('/api/')) return route.continue()
    if (pathname === '/api/auth/refresh')
      return route.fulfill({ json: { accessToken: 'e2e-token' } })
    if (pathname === '/api/auth/session')
      return route.fulfill({ json: { authenticated: true, email: 'inbox@girdra.test' } })
    if (pathname === '/api/v1/notification-subscriptions') return route.fulfill({ json: [] })
    if (pathname === '/api/v1/items/item-1')
      return route.fulfill({
        json: {
          id: 'item-1',
          listId: 'list-1',
          type: 'task',
          title: 'Détecteur de fumée',
          description: 'Changer la pile et tester l’alarme',
          status: 'En cours',
          order: 1,
          version: 1,
        },
      })
    if (pathname === '/api/v1/items/missing')
      return route.fulfill({ status: 404, json: { title: 'x' } })
    if (pathname === '/api/v1/notifications' && request.method() === 'GET') {
      calls.push(search)
      const tab = new URLSearchParams(search).get('tab')
      const rows = [...state.values()]
        .filter((entry) => tab === 'all' || entry.tab === tab)
        .map((entry) => ({
          ...entry.notice,
          ...(entry.read ? { readAt: '2026-08-21T10:00:00Z' } : {}),
        }))
      return route.fulfill({ json: rows })
    }
    const action = pathname.match(
      /^\/api\/v1\/notifications\/([^/]+)\/(read|unread|snooze|archive|restore)$/,
    )
    if (action) {
      calls.push(`${action[2]}:${action[1]}`)
      const entry = state.get(action[1]!)!
      if (action[2] === 'read') entry.read = true
      if (action[2] === 'unread') entry.read = false
      if (action[2] === 'snooze') entry.tab = 'later'
      if (action[2] === 'archive') entry.tab = 'cleared'
      if (action[2] === 'restore') entry.tab = 'primary'
      return route.fulfill({ json: {} })
    }
    if (pathname === '/api/v1/notifications/read-all') return route.fulfill({ json: [] })
    return route.fulfill({ status: 200, json: [] })
  })
  return calls
}

const isMobile = (page: Page) => (page.viewportSize()?.width ?? 1280) < 1024

test.describe('Inbox', () => {
  test('affiche des onglets accessibles, les non lues en gras et garde la préférence de tri', async ({
    page,
  }) => {
    const calls = await mockInbox(page, [notice('a')])
    await page.goto('/notifications')
    await expect(page.getByRole('heading', { level: 1, name: 'Inbox' })).toBeVisible()
    const tabs = page.getByRole('tablist', { name: 'Onglets de la boîte de réception' })
    for (const name of ['Principal', 'Autre', 'Plus tard', 'Effacé', 'Tout'])
      await expect(tabs.getByRole('tab', { name })).toBeVisible()
    await expect(tabs.getByRole('tab', { name: 'Principal' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    const row = page.getByRole('listitem').filter({ hasText: 'Tâche a' })
    await expect(row).toHaveAttribute('data-unread', 'true')
    await expect(row.getByText('Non lue')).toBeAttached()
    expect(calls).toContain('?tab=primary')

    await page.getByRole('button', { name: 'Affichage' }).click()
    await selectDropdown(page.getByLabel('Trier'), 'oldest')
    await page.keyboard.press('Escape')
    await page.reload()
    await page.getByRole('button', { name: 'Affichage' }).click()
    await expect(page.getByLabel('Trier')).toHaveText('Plus ancien d’abord')
  })

  test('ouvre l’élément à côté de la liste et marque la notification comme lue', async ({
    page,
  }) => {
    const calls = await mockInbox(page, [notice('a')])
    await page.goto('/notifications')
    await page
      .getByRole('button', { name: /Tâche a/ })
      .first()
      .click()
    const context = page.getByRole('region', { name: 'Contexte de l’élément' })
    await expect(context).toBeVisible()
    await expect(context.getByRole('article', { name: 'Élément' })).toContainText(
      'Détecteur de fumée',
    )
    await expect(context).toContainText('Changer la pile et tester l’alarme')
    await expect(context.getByRole('link', { name: 'Ouvrir l’élément' })).toBeVisible()
    expect(calls).toContain('read:a')
    // sur grand écran la liste reste visible à côté du volet
    if (!isMobile(page))
      await expect(page.getByRole('listitem').filter({ hasText: 'Tâche a' })).toBeVisible()
    await context.getByRole('button', { name: 'Fermer le volet' }).click()
    await expect(context).toBeHidden()
  })

  test(
    'traite les notifications en gardant le contexte : report, effacement, restauration',
    { tag: '@bureau' },
    async ({ page }) => {
      const calls = await mockInbox(page, [
        notice('a', { createdAt: '2026-08-20T12:00:00Z' }),
        notice('b', { createdAt: '2026-08-20T11:00:00Z' }),
        notice('c', { createdAt: '2026-08-20T10:00:00Z' }),
      ])
      await page.goto('/notifications')
      const tabs = page.getByRole('tablist', { name: 'Onglets de la boîte de réception' })
      const context = page.getByRole('region', { name: 'Contexte de l’élément' })
      await page
        .getByRole('button', { name: /Tâche a/ })
        .first()
        .click()
      await expect(context).toContainText('Tâche a')

      // reporter la notification ouverte : la suivante prend sa place dans le volet
      await page.getByRole('button', { name: 'Actions de la notification : Tâche a' }).click()
      await page.getByRole('menuitem', { name: 'Plus tard' }).click()
      await page.getByRole('menuitemcheckbox', { name: 'Demain matin' }).click()
      await expect(page.getByRole('listitem').filter({ hasText: 'Tâche a' })).toHaveCount(0)
      await expect(context).toContainText('Tâche b')
      expect(calls).toContain('snooze:a')

      // effacer la suivante
      await page.getByRole('button', { name: 'Effacer : Tâche b' }).click()
      await expect(context).toContainText('Tâche c')
      expect(calls).toContain('archive:b')

      await tabs.getByRole('tab', { name: 'Plus tard' }).click()
      await expect(page.getByRole('listitem').filter({ hasText: 'Tâche a' })).toBeVisible()
      await tabs.getByRole('tab', { name: 'Effacé' }).click()
      await page.getByRole('button', { name: 'Restaurer : Tâche b' }).click()
      await expect(page.getByText('Aucune notification', { exact: true })).toBeVisible()
      expect(calls).toContain('restore:b')
    },
  )

  test('marque comme non lue et signale un élément introuvable', async ({ page }) => {
    await mockInbox(page, [notice('a', { itemId: 'missing' })])
    await page.goto('/notifications')
    await page
      .getByRole('button', { name: /Tâche a/ })
      .first()
      .click()
    await expect(page.getByText('Élément introuvable')).toBeVisible()
    // sur téléphone le volet est une fenêtre : on la ferme pour revenir à la liste
    await page.getByRole('button', { name: 'Fermer le volet' }).click()
    const row = page.getByRole('listitem').filter({ hasText: 'Tâche a' })
    await expect(row).toHaveAttribute('data-unread', 'false')
    if (test.info().project.name === 'mobile') {
      // Sur écran tactile, les actions rapides sont dans le menu : une seule cible par ligne.
      await expect(row.getByRole('button', { name: /Marquer comme non lue/ })).toBeHidden()
      await row.getByRole('button', { name: /Actions de la notification/ }).click()
      await page.getByRole('menuitem', { name: /Marquer comme non lue/ }).click()
    } else {
      await row.getByRole('button', { name: /Marquer comme non lue/ }).click({ force: true })
    }
    await expect(row).toHaveAttribute('data-unread', 'true')
  })

  test('se parcourt au clavier : flèches entre les onglets et entre les notifications', async ({
    page,
  }) => {
    await mockInbox(page, [notice('a'), notice('b', { createdAt: '2026-08-19T10:00:00Z' })])
    await page.goto('/notifications')
    const tabs = page.getByRole('tablist', { name: 'Onglets de la boîte de réception' })
    await tabs.getByRole('tab', { name: 'Principal' }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(tabs.getByRole('tab', { name: 'Autre' })).toBeFocused()
    await expect(tabs.getByRole('tab', { name: 'Autre' })).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('ArrowLeft')
    // l'onglet Principal se recharge : on attend que les deux notifications soient revenues
    await expect(page.getByRole('button', { name: /Tâche b/ }).first()).toBeVisible()
    await expect(page.getByRole('button', { name: /Tâche a/ }).first()).toBeVisible()
    // le rechargement peut remplacer les lignes juste après : on rejoue le geste jusqu'à ce qu'il tienne
    await expect(async () => {
      await page
        .getByRole('button', { name: /Tâche a/ })
        .first()
        .focus()
      await page.keyboard.press('ArrowDown')
      await expect(page.getByRole('button', { name: /Tâche b/ }).first()).toBeFocused({
        timeout: 1_000,
      })
    }).toPass()
  })
})
