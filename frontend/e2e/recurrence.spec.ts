import { expect, test } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

const item: Item = {
  ...baseItem,
  id: 'a',
  title: 'Relever les compteurs',
  status: 'À faire',
  order: 1024,
  version: 1,
}
const rule = {
  id: 'rule-1',
  target: 'task',
  targetId: 'a',
  frequency: 'weekly',
  interval: 2,
  weekdays: [1, 4],
  dayOfMonth: 0,
  position: null,
  month: 0,
  startAt: '2026-11-02T00:00:00Z',
  endAt: null,
  maxCount: 0,
  strategy: 'reuse_task',
  paused: false,
  version: 1,
  archivedAt: null,
}

const openPanel = async (page: import('@playwright/test').Page) => {
  await page.goto('/listes?listId=list-1')
  await page.locator('[data-dnd-id="a"]').click({ position: { x: 4, y: 4 } })
  return page.getByRole('dialog', { name: 'Détail de l’élément' })
}

test.describe('récurrence', () => {
  test('active une récurrence avec un choix explicite et des échéances calculées par le serveur', async ({
    page,
  }) => {
    const requests = await mockApp(page, [{ ...item }], [], [], [], [])
    const panel = await openPanel(page)
    const section = panel.getByRole('region', { name: 'Récurrence' })
    await expect(section).toContainText('ne se répète pas')
    await section.getByRole('button', { name: 'Répéter' }).click()

    const editor = page.getByRole('dialog', { name: 'Répéter cet élément' })
    await editor.getByRole('button', { name: 'Jours ouvrés' }).click()
    const submit = editor.getByRole('button', { name: 'Activer la récurrence' })
    // tant que le mode n'est pas choisi, l'enregistrement reste fermé
    await expect(submit).toBeDisabled()
    await expect(editor).toContainText('Réutiliser la tâche')
    await expect(editor).toContainText('Créer une nouvelle tâche')
    await expect(editor.getByRole('region', { name: 'Prochaines échéances' })).toContainText(
      '9 novembre 2026',
    )
    await editor.getByLabel('Créer une nouvelle tâche').check()
    await editor.getByRole('combobox', { name: 'Statut déclencheur' }).click()
    await page.getByRole('option', { name: 'À l’arrivée dans « En cours »' }).click()
    await expect(submit).toBeEnabled()
    await submit.click()

    await expect(editor).toBeHidden()
    await expect(section).toContainText('Active')
    await expect(section).toContainText('Créer une nouvelle tâche')
    expect(
      requests.some(
        (r) =>
          r.method === 'POST' &&
          r.path === '/api/v1/recurrence-rules' &&
          r.body?.strategy === 'new_task' &&
          r.body?.triggerStatus === 'En cours' &&
          r.body?.listId === 'list-1' &&
          r.body?.timezone === 'UTC' &&
          r.body?.frequency === 'weekly' &&
          JSON.stringify(r.body?.weekdays) === '[1,2,3,4,5]',
      ),
    ).toBe(true)
  })

  test('met en pause, reprend puis arrête une récurrence existante', async ({ page }) => {
    const requests = await mockApp(page, [{ ...item }], [], [], [], [{ ...rule }])
    const panel = await openPanel(page)
    const section = panel.getByRole('region', { name: 'Récurrence' })
    await expect(section).toContainText('Toutes les 2 semaines, le lundi et jeudi')
    await expect(section.getByRole('list', { name: 'Prochaines échéances' })).toBeVisible()

    await section.getByRole('button', { name: 'Mettre en pause' }).click()
    await expect(section).toContainText('En pause')
    await expect(section).toContainText('aucune échéance n’est produite')
    await section.getByRole('button', { name: 'Reprendre' }).click()
    await expect(section).toContainText('Active')

    await section.getByRole('button', { name: 'Arrêter la récurrence' }).click()
    await expect(section).toContainText('ne se répète pas')
    expect(
      requests
        .filter((r) => /\/(pause|resume|archive)$/.test(r.path))
        .map((r) => r.path.split('/').pop()),
    ).toEqual(['pause', 'resume', 'archive'])
  })
})
