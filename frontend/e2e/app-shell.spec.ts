import { expect, test } from '@playwright/test'
import { mockApp } from './support/lists'

test.describe('shell de l’application', () => {
  test(
    'la navigation principale n’a aucun doublon et suit un ordre de tabulation logique',
    { tag: '@bureau' },
    async ({ page }) => {
      await mockApp(page)
      await page.goto('/listes?listId=list-1')
      const nav = page.getByRole('navigation', { name: 'Navigation principale' })
      await expect(nav.getByRole('link')).toHaveCount(4)
      const hrefs = await nav
        .getByRole('link')
        .evaluateAll((links) =>
          links.map((link) => (link as HTMLAnchorElement).getAttribute('href')),
        )
      expect(hrefs).toEqual(['/', '/notifications', '/tableaux-de-bord', '/archives'])

      // de la marque à la liste de navigation, puis à l'arborescence
      await page.getByRole('link', { name: /Tâches et workspaces/ }).focus()
      const order: string[] = []
      for (let step = 0; step < 6; step++) {
        order.push(
          await page.evaluate(
            () =>
              document.activeElement?.getAttribute('aria-label') ??
              document.activeElement?.textContent?.trim() ??
              '',
          ),
        )
        await page.keyboard.press('Tab')
      }
      expect(order.slice(0, 5)).toEqual([
        expect.stringContaining('Tâches et workspaces'),
        expect.stringContaining('Rechercher ou commander'),
        'Accueil',
        'Inbox',
        'Tableaux de bord',
      ])
      // le focus est visible
      await page.getByRole('link', { name: 'Inbox' }).focus()
      await expect(page.getByRole('link', { name: 'Inbox' })).not.toHaveCSS('box-shadow', 'none')
    },
  )

  test('mémorise l’état replié de la barre latérale', { tag: '@bureau' }, async ({ page }) => {
    await mockApp(page)
    await page.goto('/listes?listId=list-1')
    const sidebar = page.locator('aside').first()
    const wide = (await sidebar.boundingBox())!.width
    await page.getByRole('button', { name: 'Replier la barre latérale' }).first().click()
    await expect.poll(async () => (await sidebar.boundingBox())!.width).toBeLessThan(wide / 2)
    await page.reload()
    await expect.poll(async () => (await sidebar.boundingBox())!.width).toBeLessThan(wide / 2)
    await page.getByRole('button', { name: 'Déplier la barre latérale' }).first().click()
    await expect.poll(async () => (await sidebar.boundingBox())!.width).toBeGreaterThan(wide - 4)
  })

  test('la barre supérieure donne le contexte de la liste et crée un élément', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/listes?listId=list-1')
    await expect(page.getByRole('heading', { level: 1, name: 'Maison' })).toBeVisible()
    await page.getByRole('button', { name: 'Ajouter la liste aux favoris' }).click()
    await expect(
      page.getByRole('button', { name: 'Retirer la liste des favoris' }),
    ).toHaveAttribute('aria-pressed', 'true')
    await page.getByRole('button', { name: 'Nouvel élément' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'Nouvel élément' })
    await expect(dialog.getByLabel('Titre de l’élément')).toBeFocused()
    await dialog.getByLabel('Titre de l’élément').fill('Changer les joints')
    await dialog.getByRole('button', { name: 'Créer' }).click()
    await expect(dialog).toBeHidden()
    expect(
      requests.some((r) => r.method === 'POST' && r.body?.title === 'Changer les joints'),
    ).toBe(true)
  })

  test(
    'le menu mobile est un tiroir qui se ferme avec Échap et rend le focus',
    { tag: '@mobile' },
    async ({ page }) => {
      await mockApp(page)
      await page.goto('/listes?listId=list-1')
      // La navigation initiale ferme le tiroir une fois terminée : on l'ouvre après.
      await expect(page.getByRole('heading', { level: 1, name: 'Maison' })).toBeVisible()
      const open = page.getByRole('button', { name: 'Ouvrir le menu' })
      await open.click()
      const drawer = page.getByRole('dialog', { name: 'Menu principal' })
      await expect(drawer.getByRole('navigation', { name: 'Navigation principale' })).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(drawer).toBeHidden()
      await expect(open).toBeFocused()
    },
  )
})

test.describe('palette de commandes', () => {
  test('cherche un élément, l’ouvre dans son panneau et garde le lien partageable', async ({
    page,
  }) => {
    await mockApp(page)
    await page.goto('/listes?listId=list-1')
    await expect(page.getByRole('heading', { level: 1, name: 'Maison' })).toBeVisible()
    await page.keyboard.press('ControlOrMeta+k')
    const palette = page.getByRole('dialog', { name: 'Rechercher une action' })
    await expect(palette).toBeVisible()
    await expect(palette.getByLabel('Rechercher une action')).toBeFocused()
    await palette.getByLabel('Rechercher une action').fill('peindre')
    await expect(palette.getByText('Éléments')).toBeVisible()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/item=item-2/)
    await expect(page.getByRole('dialog', { name: 'Détail de l’élément' })).toBeVisible()
    // fermer retire l'élément de l'adresse
    await page.keyboard.press('Escape')
    await expect(page).not.toHaveURL(/item=/)
  })

  test('crée un élément depuis la palette sans fenêtre du navigateur', async ({ page }) => {
    await mockApp(page)
    let prompted = false
    page.on('dialog', (dialog) => {
      prompted = true
      void dialog.dismiss()
    })
    await page.goto('/listes?listId=list-1')
    await expect(page.getByRole('heading', { level: 1, name: 'Maison' })).toBeVisible()
    await page.keyboard.press('ControlOrMeta+k')
    const palette = page.getByRole('dialog', { name: 'Rechercher une action' })
    await palette.getByLabel('Rechercher une action').fill('nouvel élément')
    await palette
      .getByRole('option', { name: /Nouvel élément/ })
      .first()
      .click()
    await expect(page.getByRole('dialog', { name: 'Nouvel élément' })).toBeVisible()
    expect(prompted).toBe(false)
  })
})

test.describe('raccourcis clavier', () => {
  test(
    'N ouvre la création, G puis I mène à l’Inbox, ? affiche l’aide',
    { tag: '@bureau' },
    async ({ page }) => {
      await mockApp(page)
      await page.goto('/listes?listId=list-1')
      await expect(page.getByRole('heading', { level: 1, name: 'Maison' })).toBeVisible()

      await page.keyboard.press('n')
      const creation = page.getByRole('dialog', { name: 'Nouvel élément' })
      await expect(creation).toBeVisible()
      // dans un champ, la touche n s'écrit : aucun autre raccourci ne se déclenche
      await creation.getByLabel('Titre de l’élément').pressSequentially('nuit')
      await expect(creation.getByLabel('Titre de l’élément')).toHaveValue('nuit')
      await page.keyboard.press('Escape')
      await expect(creation).toBeHidden()

      await page.keyboard.press('Shift+?')
      await expect(page.getByRole('dialog', { name: 'Raccourcis clavier' })).toContainText(
        'Aller à l’Inbox',
      )
      await page.keyboard.press('Escape')
      await expect(page.getByRole('dialog', { name: 'Raccourcis clavier' })).toBeHidden()

      await page.keyboard.press('g')
      await page.keyboard.press('i')
      await expect(page).toHaveURL(/\/notifications$/)
    },
  )

  test(
    'F2 renomme et ⌘D duplique l’élément sélectionné, sans rien faire en saisie',
    { tag: '@bureau' },
    async ({ page }) => {
      const requests = await mockApp(page)
      await page.goto('/listes?listId=list-1')
      // un clic sur la ligne (hors titre) la sélectionne et ouvre son panneau
      await page.locator('[data-dnd-id="item-1"]').click({ position: { x: 4, y: 4 } })
      await page.keyboard.press('Escape')
      await expect(page.getByRole('dialog', { name: 'Détail de l’élément' })).toBeHidden()

      await page.keyboard.press('F2')
      const title = page.getByRole('textbox', { name: 'Titre de Rédiger le devis' })
      await expect(title).toBeFocused()
      await title.fill('Devis validé')
      await page.keyboard.press('Enter')
      await expect
        .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.title === 'Devis validé'))
        .toBe(true)

      await page.locator('body').click({ position: { x: 5, y: 5 } })
      await page.keyboard.press('ControlOrMeta+d')
      await expect.poll(() => requests.filter((r) => r.method === 'POST').length).toBeGreaterThan(0)
    },
  )
})
