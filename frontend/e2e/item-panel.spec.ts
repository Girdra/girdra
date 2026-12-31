import { selectDropdown } from './support/dropdown'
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
const items = [
  item('p', 'Rénover la cuisine', { isParent: true, order: 1024 }),
  item('c', 'Choisir les meubles', { parentId: 'p', depth: 1, order: 2048 }),
  item('o', 'Appeler le plombier', { order: 3072 }),
]
const panel = (page: import('@playwright/test').Page) =>
  page.getByRole('dialog', { name: 'Détail de l’élément' })

test.describe('panneau d’un élément', () => {
  test('enregistre tout seul et le dit, sans bouton Enregistrer', async ({ page }) => {
    const requests = await mockApp(page, items)
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    await expect(panel(page)).toBeVisible()
    await expect(panel(page).getByRole('button', { name: 'Enregistrer' })).toHaveCount(0)
    await panel(page).getByLabel('Titre', { exact: true }).fill('Appeler le plombier demain')
    await expect(panel(page).getByText('Enregistré')).toBeVisible()
    expect(
      requests.some((r) => r.method === 'PUT' && r.body?.title === 'Appeler le plombier demain'),
    ).toBe(true)
    await panel(page).getByLabel('Description').fill('Devis pour la fuite')
    await expect
      .poll(() => requests.some((r) => r.body?.description === 'Devis pour la fuite'))
      .toBe(true)
  })

  test('rend la description en markdown pendant la saisie et l’enregistre en markdown', async ({
    page,
  }) => {
    const requests = await mockApp(page, items)
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const description = panel(page).getByRole('textbox', { name: 'Description' })
    await description.click()
    await page.keyboard.type('## Étapes')
    await page.keyboard.press('Enter')
    await page.keyboard.type('[ ] Couper l’eau')
    await page.keyboard.press('Enter')
    await page.keyboard.type('Appeler **vite** ')
    await expect(description.locator('h2')).toHaveText('Étapes')
    await expect(description.getByRole('checkbox')).toHaveCount(2)
    await expect(description.locator('strong')).toHaveText('vite')
    await expect
      .poll(() => requests.findLast((r) => r.body?.description !== undefined)?.body?.description)
      .toBe('## Étapes\n\n- [ ] Couper l’eau\n- [ ] Appeler **vite**')
  })

  test('garde la modale stable après deux espaces en fin de ligne et l’écho SSE', async ({
    page,
  }) => {
    const pageErrors: string[] = []
    page.on('pageerror', (error) => pageErrors.push(error.message))
    const requests = await mockApp(page, [
      item('o', 'Appeler le plombier', { description: 'Contexte\nSuite' }),
    ])
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })

    const dialog = panel(page)
    const description = dialog.getByRole('textbox', { name: 'Description' })
    await description.locator('p').first().click()
    await page.keyboard.press('End')
    await page.keyboard.type('  ')
    await expect
      .poll(() => requests.findLast((request) => request.body?.description !== undefined)?.body)
      .toMatchObject({ description: 'Contexte  \nSuite' })
    await expect(dialog.getByText('Enregistré')).toBeVisible()

    await page.evaluate(() => {
      window.dispatchEvent(
        new CustomEvent('girdra:live-update', {
          detail: { resource: 'item', itemId: 'o', listId: 'list-1', version: 2 },
        }),
      )
    })
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('alert')).toHaveCount(0)
    expect(pageErrors).toEqual([])
    await expect(description).toContainText('Contexte')
    await expect(description).toContainText('Suite')
    await dialog.getByRole('button', { name: 'Fermer' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('tab', { name: 'Board' })).toBeVisible()
  })

  test('ne recharge pas la page après une modification du contenu de la carte', async ({
    page,
  }) => {
    let pageLoads = 0
    const pageErrors: string[] = []
    page.on('load', () => pageLoads++)
    page.on('pageerror', (error) => pageErrors.push(error.message))
    const requests = await mockApp(page, [item('o', 'Appeler le plombier')])

    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    const openedURL = page.url()
    const loadsAtOpen = pageLoads

    await dialog.getByLabel('Titre', { exact: true }).fill('Appeler le plombier demain')
    await expect(dialog.getByText('Enregistré')).toBeVisible()
    await dialog.getByRole('textbox', { name: 'Description' }).fill('Contrôler la fuite')
    await expect
      .poll(() =>
        requests.findLast((request) => request.body?.description === 'Contrôler la fuite'),
      )
      .toBeTruthy()
    await expect(dialog.getByText('Enregistré')).toBeVisible()
    await page.waitForTimeout(500)

    expect(pageLoads).toBe(loadsAtOpen)
    expect(page.url()).toBe(openedURL)
    expect(pageErrors).toEqual([])
    await expect(dialog).toBeVisible()
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue(
      'Appeler le plombier demain',
    )
  })

  test('traite les invalidations répétées comme des pulls REST, sans fermer le détail', async ({
    page,
  }) => {
    await mockApp(page, [item('o', 'Appeler le plombier')])
    const itemReads: string[] = []
    page.on('request', (request) => {
      if (request.method() === 'GET' && new URL(request.url()).pathname === '/api/v1/items')
        itemReads.push(request.url())
    })
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    const initialReads = itemReads.length

    for (let index = 0; index < 2; index++) {
      await page.evaluate(() => {
        window.dispatchEvent(
          new CustomEvent('girdra:live-update', {
            detail: { resource: 'item', itemId: 'o', listId: 'list-1', version: 9 },
          }),
        )
      })
      await expect.poll(() => itemReads.length).toBeGreaterThan(initialReads + index)
    }
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('alert')).toHaveCount(0)
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue('Appeler le plombier')
  })

  test('montre l’emplacement, le parent et les sous-éléments, et passe de l’un à l’autre', async ({
    page,
  }) => {
    await mockApp(page, items)
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="c"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    await expect(
      dialog.getByRole('navigation', { name: 'Emplacement de l’élément' }),
    ).toContainText('Rénover la cuisine')
    await dialog.getByRole('button', { name: /Ouvrir le parent/ }).click()
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue('Rénover la cuisine')
    await expect(dialog.getByRole('region', { name: 'Sous-éléments' })).toContainText(
      'Choisir les meubles',
    )
    await dialog.getByRole('button', { name: 'Élément suivant' }).click()
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue('Choisir les meubles')
    await expect(page).toHaveURL(/item=c/)
    await dialog.getByRole('button', { name: 'Élément précédent' }).click()
    await expect(page).toHaveURL(/item=p/)
  })

  test('crée un sous-élément depuis le panneau', async ({ page }) => {
    const requests = await mockApp(page, items)
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    await panel(page).getByLabel('Nouveau sous-élément').fill('Acheter les joints')
    await panel(page).getByRole('button', { name: 'Ajouter', exact: true }).click()
    await expect
      .poll(() => requests.some((r) => r.method === 'POST' && r.body?.parentId === 'o'))
      .toBe(true)
  })

  test('résout le conflit de version depuis le serveur sans alerte distante générique', async ({
    page,
  }) => {
    await mockApp(page, items, [409])
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    await dialog.getByLabel('Titre', { exact: true }).fill('Mon brouillon')
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue(
      'Appeler le plombier (serveur)',
    )
    await expect(dialog.getByRole('alert')).toHaveCount(0)
  })

  test('ne confirme pas hors ligne et reprend la sauvegarde à la reconnexion', async ({
    page,
    context,
  }) => {
    const requests = await mockApp(page, items)
    let offline = false
    await page.route('**/api/v1/items/*', async (route) => {
      if (offline && route.request().method() === 'PUT') return route.abort('internetdisconnected')
      return route.fallback()
    })
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    offline = true
    await context.setOffline(true)
    await dialog.getByLabel('Titre', { exact: true }).fill('Synchroniser après reconnexion')
    await expect(dialog.getByText('En attente de synchronisation')).toBeVisible()
    await expect(
      page.getByRole('region', { name: 'État hors ligne et synchronisation' }),
    ).toContainText('1 modification en attente')
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue(
      'Synchroniser après reconnexion',
    )
    await expect(dialog.getByText('Enregistré')).toHaveCount(0)
    expect(
      requests.some(
        (request) =>
          request.method === 'PUT' && request.body?.title === 'Synchroniser après reconnexion',
      ),
    ).toBe(false)

    offline = false
    await context.setOffline(false)
    await expect
      .poll(() =>
        requests.some(
          (request) =>
            request.method === 'PUT' && request.body?.title === 'Synchroniser après reconnexion',
        ),
      )
      .toBe(true)
    expect(
      requests.find(
        (request) =>
          request.method === 'PUT' && request.body?.title === 'Synchroniser après reconnexion',
      )?.body,
    ).toMatchObject({ version: 1, title: 'Synchroniser après reconnexion' })
    await expect(dialog.getByText('Enregistré')).toBeVisible()
  })

  test(
    'garde le panneau pendant la navigation et mémorise sa largeur',
    { tag: '@bureau' },
    async ({ page }) => {
      await page.setViewportSize({ width: 1600, height: 900 })
      await mockApp(page, items)
      await page.goto('/listes?listId=list-1')
      await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
      const dialog = panel(page)
      const handle = dialog.getByRole('separator', { name: 'Largeur du panneau latéral' })
      await expect(handle).toBeVisible()
      await handle.focus()
      await page.keyboard.press('Home')
      await page.keyboard.press('ArrowLeft')
      await expect.poll(async () => Math.round((await dialog.boundingBox())!.width)).toBe(352)
      const width = (await dialog.boundingBox())!.width
      const box = (await handle.boundingBox())!
      await page.mouse.move(box.x + 3, box.y + 100)
      await page.mouse.down()
      await page.mouse.move(box.x - 100, box.y + 100)
      await page.mouse.up()
      await expect
        .poll(async () => Math.round((await dialog.boundingBox())!.width))
        .toBeGreaterThan(Math.round(width))
      const resized = Math.round((await dialog.boundingBox())!.width)
      await page.getByRole('tab', { name: 'Board' }).click()
      await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue('Appeler le plombier')
      await page
        .getByRole('navigation', { name: 'Navigation principale' })
        .getByRole('link', { name: 'Accueil', exact: true })
        .click()
      await expect(page).toHaveURL(/\/$/)
      await expect(dialog).toBeVisible()
      await dialog.getByLabel('Titre', { exact: true }).fill('Plombier demain')
      await expect(dialog.getByText('Enregistré')).toBeVisible()
      await dialog.getByRole('button', { name: 'Fermer' }).click()
      await expect(dialog).toBeHidden()
      await page.goto('/listes?listId=list-1')
      await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
      await expect
        .poll(async () => Math.round((await dialog.boundingBox())!.width))
        .toBe(Math.round(resized))
      await page.reload()
      await expect(dialog).toBeVisible()
      await expect
        .poll(async () => Math.round((await dialog.boundingBox())!.width))
        .toBe(Math.round(resized))
    },
  )

  test('s’ouvre dans les trois modes sans quitter la vue', { tag: '@bureau' }, async ({ page }) => {
    await mockApp(page, items)
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    const box = async () => (await dialog.boundingBox())!
    await dialog.getByRole('button', { name: 'Fenêtre modale' }).click()
    await expect(dialog.getByRole('button', { name: 'Fenêtre modale' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await dialog.getByRole('button', { name: 'Plein écran' }).click()
    await expect.poll(async () => (await box()).width).toBeGreaterThan(1000)
    await dialog.getByRole('button', { name: 'Panneau latéral' }).click()
    await expect.poll(async () => (await box()).width).toBeLessThan(900)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('heading', { level: 1, name: 'Maison' })).toBeVisible()
  })

  test('ajoute une relation et un lien web depuis l’onglet Liens', async ({ page }) => {
    const requests = await mockApp(page, [
      item('source', 'Préparer le chantier'),
      item('target', 'Commander les matériaux', { publicId: 'HS-000002' }),
    ])
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="source"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    await dialog.getByRole('tab', { name: /Liens/ }).click()

    await dialog.getByLabel('Rechercher par identifiant ou titre').fill('HS-000002')
    await selectDropdown(dialog.getByLabel('Élément cible'), 'target')
    await dialog.getByRole('button', { name: 'Ajouter le lien' }).click()
    await expect(dialog.getByRole('region', { name: 'Relations' })).toContainText(
      'Commander les matériaux',
    )
    expect(
      requests.some(
        (request) =>
          request.method === 'POST' &&
          request.path === '/api/v1/items/source/links' &&
          request.body?.kind === 'related' &&
          request.body?.targetItemId === 'target',
      ),
    ).toBe(true)

    await selectDropdown(dialog.getByLabel('Type de lien'), 'web')
    await dialog.getByLabel('URL (http ou https)').fill('https://github.com/org/repo/pull/12')
    await dialog.getByLabel('Titre (facultatif)').fill('Pull request')
    await dialog.getByRole('button', { name: 'Ajouter le lien' }).click()
    await expect(dialog.getByRole('region', { name: 'Applications' })).toContainText('Pull request')
    await dialog.getByLabel('URL (http ou https)').fill('https://github.com/org/repo/issues/13')
    await dialog.getByLabel('Titre (facultatif)').fill('Issue suivie')
    await dialog.getByRole('button', { name: 'Ajouter le lien' }).click()
    await expect(dialog.getByRole('region', { name: 'Applications' })).toContainText('Fermée')
    await expect(dialog.getByRole('tab', { name: /Liens/ })).toContainText('3')
  })

  test('se ferme avec Échap et rend le focus à la ligne d’origine', async ({ page }) => {
    await mockApp(page, items)
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    await expect(panel(page)).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(panel(page)).toBeHidden()
    await expect(page).not.toHaveURL(/item=/)
    // le focus revient dans la liste, pas sur la page entière
    await expect(page.locator('[data-dnd-id="o"]')).toBeFocused()
  })

  test(
    'se ferme avec Échap après navigation hors de la liste',
    { tag: '@bureau' },
    async ({ page }) => {
      await mockApp(page, items)
      await page.goto('/listes?listId=list-1')
      await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
      const dialog = panel(page)
      await page
        .getByRole('navigation', { name: 'Navigation principale' })
        .getByRole('link', { name: 'Accueil', exact: true })
        .click()
      await expect(page).toHaveURL(/\/$/)
      await expect(dialog).toBeVisible()

      await page.keyboard.press('Escape')

      await expect(dialog).toBeHidden()
    },
  )

  test('conserve la fiche hors panneau après un filtre et sa réinitialisation', async ({
    page,
  }) => {
    const filteredItems = [
      ...items.slice(0, 2),
      item('o', 'Appeler le plombier', { status: 'À faire', order: 3072 }),
    ]
    filteredItems[0] = { ...filteredItems[0]!, status: 'En cours' }
    await mockApp(page, filteredItems)
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    await page.keyboard.press('Escape')

    const detailTitle = page.getByRole('heading', { name: 'Appeler le plombier', exact: true })
    await expect(detailTitle).toBeVisible()
    await page.getByRole('button', { name: 'Filtrer' }).click()
    const filters = page.getByRole('group', { name: 'Filtres de la vue' })
    await filters.getByRole('button', { name: 'Ajouter un filtre' }).click()
    await page.getByRole('combobox', { name: 'Champ du filtre 1' }).click()
    await page.getByRole('option', { name: 'Statut', exact: true }).click()
    await page.getByRole('checkbox', { name: 'En cours', exact: true }).click()
    await page.keyboard.press('Escape')

    await expect(page.locator('[data-dnd-id="o"]')).toHaveCount(0)
    await expect(detailTitle).toBeVisible()
    await page.getByRole('button', { name: /^Filtrer/ }).click()
    await page
      .getByRole('group', { name: 'Filtres de la vue' })
      .getByRole('button', {
        name: 'Tout effacer',
      })
      .click()
    await page.keyboard.press('Escape')
    await expect(page.locator('[data-dnd-id="o"]')).toBeVisible()
    await expect(detailTitle).toBeVisible()

    await page.getByRole('button', { name: 'Actions de Appeler le plombier' }).click()
    await page.getByRole('menuitem', { name: 'Archiver' }).click()
    await expect(detailTitle).toBeHidden()
  })

  test('ajoute une checklist sous la description, la coche et montre 1/2 dans la liste', async ({
    page,
  }) => {
    const requests = await mockApp(page, items)
    await page.goto('/listes?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    await dialog.getByRole('button', { name: 'Ajouter une checklist' }).click()
    const newEntry = dialog.getByLabel('Nouvelle ligne de Checklist')
    await newEntry.fill('Couper l’eau')
    await newEntry.press('Enter')
    await newEntry.fill('Changer le joint')
    await newEntry.press('Enter')
    await dialog.getByRole('checkbox', { name: 'Cocher Couper l’eau' }).click()
    await expect
      .poll(() => requests.findLast((r) => r.method === 'PUT' && r.body?.checklists)?.body)
      .toMatchObject({
        checklists: [
          {
            name: 'Checklist',
            entries: [
              { text: 'Couper l’eau', checked: true },
              { text: 'Changer le joint', checked: false },
            ],
          },
        ],
      })
    await expect(
      page.locator('[data-dnd-id="o"]').getByRole('img', {
        name: 'Checklist : 1 sur 2 lignes cochées',
      }),
    ).toBeVisible()
  })
})
