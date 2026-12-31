import { expect, test } from '@playwright/test'
import { mockApp } from './support/lists'

test.describe('menu d’actions d’un item', () => {
  test('une ligne de liste ouvre un vrai menu d’actions, au clavier et au clic droit', async ({
    page,
  }) => {
    const requests = await mockApp(page)
    await page.goto('/listes?listId=list-1')
    const trigger = page.getByRole('button', { name: 'Actions de Rédiger le devis' })
    await trigger.focus()
    await page.keyboard.press('Enter')
    const menu = page.getByRole('menu', { name: 'Actions de Rédiger le devis' })
    await expect(menu).toBeVisible()
    for (const label of ['Renommer', 'Dupliquer', 'Copier le lien', 'Archiver'])
      await expect(menu.getByRole('menuitem', { name: label })).toBeVisible()
    await expect(menu.getByRole('menuitem', { name: /Déplacer vers la colonne/ })).toBeVisible()

    // sous-menu avec la valeur courante cochée
    await menu.getByRole('menuitem', { name: /Déplacer vers la colonne/ }).focus()
    await page.keyboard.press('ArrowRight')
    const column = page.getByRole('menuitemcheckbox', { name: 'À faire' })
    await expect(column).toHaveAttribute('aria-checked', 'true')
    await page.getByRole('menuitemcheckbox', { name: 'Terminé' }).click()
    await expect
      .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.status === 'Terminé'))
      .toBe(true)

    // Échap ferme le menu et rend le focus au déclencheur
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(menu).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(menu).toBeHidden()
    await expect(trigger).toBeFocused()

    // clic droit : même menu. On presse le bouton sans le relâcher : sur mobile le menu est haut et
    // peut s'ouvrir sous le pointeur, dont le relâchement activerait aussitôt l'entrée située dessous.
    const title = await page.getByLabel(/^Titre de Rédiger le devis/).boundingBox()
    if (!title) throw new Error('titre introuvable')
    await page.mouse.move(title.x + title.width / 2, title.y + title.height / 2)
    await page.mouse.down({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: 'Dupliquer' })).toBeVisible()
    await page.mouse.up({ button: 'right' })
    await page.keyboard.press('Escape')
  })

  test('renomme depuis le menu : le titre passe en édition avec le focus', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Actions de Rédiger le devis' }).click()
    await page.getByRole('menuitem', { name: 'Renommer' }).click()
    const title = page.getByRole('textbox', { name: 'Titre de Rédiger le devis' })
    await expect(title).toBeFocused()
    await title.fill('Rédiger le devis final')
    await page.keyboard.press('Enter')
    await expect
      .poll(() =>
        requests.some((r) => r.method === 'PUT' && r.body?.title === 'Rédiger le devis final'),
      )
      .toBe(true)
  })

  test('duplique puis archive logiquement, avec un message pour annuler', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Actions de Rédiger le devis' }).click()
    await page.getByRole('menuitem', { name: 'Dupliquer' }).click()
    await expect(page.getByText('Rédiger le devis (copie)').first()).toBeVisible()
    expect(requests.some((r) => r.method === 'POST' && r.path === '/api/v1/items')).toBe(true)

    await page.getByRole('button', { name: 'Actions de Peindre le salon' }).click()
    await page.getByRole('menuitem', { name: 'Archiver' }).click()
    await expect(page.getByText('Peindre le salon')).toBeHidden()
    await expect(page.getByText('Élément archivé.')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Annuler' })).toBeVisible()
    expect(requests.some((r) => r.path === '/api/v1/items/item-2/archive')).toBe(true)
    // aucune suppression physique
    expect(requests.some((r) => r.method === 'DELETE')).toBe(false)
  })

  test('une carte du board a son menu d’actions, « Déplacer » y reste une option', async ({
    page,
  }) => {
    const requests = await mockApp(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    const card = page.getByRole('button', { name: 'Actions de Peindre le salon' })
    await card.click()
    const menu = page.getByRole('menu', { name: 'Actions de Peindre le salon' })
    await expect(menu.getByRole('menuitem', { name: 'Dupliquer' })).toBeVisible()
    await expect(menu.getByRole('menuitem', { name: /Déplacer vers la colonne/ })).toBeVisible()
    await menu.getByRole('menuitem', { name: /Déplacer vers la colonne/ }).hover()
    // Le sous-menu s'ouvre selon la place disponible (à gauche d'une carte en bord d'écran) : le
    // pointeur le rejoint comme une vraie souris, par un trajet, et non d'un saut.
    const target = page.getByRole('menuitemcheckbox', { name: 'Terminé' })
    if (test.info().project.name === 'bureau') {
      // The submenu moves once after it opens: aim only when two frames give the same position.
      let box: Awaited<ReturnType<typeof target.boundingBox>> = null
      await expect
        .poll(async () => {
          const previous = JSON.stringify(box)
          box = await target.boundingBox()
          return box !== null && JSON.stringify(box) === previous
        })
        .toBe(true)
      box = await target.boundingBox()
      if (!box) throw new Error('sous-menu introuvable')
      await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 12 })
    }
    await target.click()
    await expect
      .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.status === 'Terminé'))
      .toBe(true)
  })

  test('ouvre le panneau depuis le Board pour assigner un membre ayant accès, sans visibilité legacy', async ({
    page,
  }) => {
    const requests = await mockApp(page)
    await page.route('**/api/v1/household/members', (route) =>
      route.fulfill({
        json: {
          members: [
            { id: 'owner', email: 'e2e@girdra.test', name: 'E2E', role: 'owner', status: 'active' },
            {
              id: 'camille',
              email: 'camille@girdra.test',
              name: 'Camille',
              role: 'member',
              status: 'active',
            },
            {
              id: 'other',
              email: 'other@girdra.test',
              name: 'Autre',
              role: 'member',
              status: 'active',
            },
            {
              id: 'revoked',
              email: 'revoked@girdra.test',
              name: 'Révoqué',
              role: 'member',
              status: 'active',
              archivedAt: '2026-12-01T00:00:00Z',
            },
          ],
        },
      }),
    )
    await page.route('**/api/v1/items/item-1/assignees', (route) => {
      return route.fulfill({
        json: {
          candidates: [
            { memberId: 'camille', access: true },
            { memberId: 'other', access: false },
          ],
        },
      })
    })
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    await page.getByRole('button', { name: 'Actions de Rédiger le devis' }).click()
    await page.getByRole('menuitem', { name: 'Assigner…' }).click()
    await page.getByRole('button', { name: 'Assigné à : Personne' }).click()
    const picker = page.getByTestId('assignee-picker')
    await expect(picker.getByRole('menuitemcheckbox', { name: 'Camille' })).toBeVisible()
    await expect(picker.getByRole('menuitemcheckbox', { name: 'Autre' })).toHaveCount(0)
    await expect(picker.getByRole('menuitemcheckbox', { name: 'Révoqué' })).toHaveCount(0)
    await picker.getByRole('menuitemcheckbox', { name: 'Camille' }).click()
    await expect
      .poll(() =>
        requests.some(
          (r) =>
            r.method === 'PUT' &&
            r.path === '/api/v1/items/item-1' &&
            JSON.stringify(r.body?.assignees) === '["camille"]' &&
            r.body?.version === 1,
        ),
      )
      .toBe(true)
  })

  test('ne propose pas de membre si la vérification des accès échoue', async ({ page }) => {
    await mockApp(page)
    await page.route('**/api/v1/household/members', (route) =>
      route.fulfill({
        json: {
          members: [
            { id: 'camille', email: 'camille@girdra.test', name: 'Camille', role: 'member' },
          ],
        },
      }),
    )
    await page.route('**/api/v1/items/item-1/assignees', (route) =>
      route.fulfill({ status: 503, json: { detail: 'Indisponible' } }),
    )
    await page.goto('/listes?listId=list-1')
    await page.getByRole('button', { name: 'Actions de Rédiger le devis' }).click()
    await page.getByRole('menuitem', { name: 'Assigner…' }).click()
    await page.getByRole('button', { name: 'Assigné à : Personne' }).click()
    const picker = page.getByTestId('assignee-picker')
    await expect(picker.getByRole('alert')).toContainText(
      'Impossible de savoir qui voit cet élément',
    )
    await expect(picker.getByRole('menuitemcheckbox', { name: 'Camille' })).toHaveCount(0)
  })
})
