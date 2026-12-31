import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { baseItem, list as baseList, mockApp } from './support/lists'

test('la recherche globale affiche un extrait serveur filtrable et surligne le terme', async ({
  page,
}) => {
  await mockApp(page, [
    {
      ...baseItem,
      id: 'item-search',
      title: 'Préparer un café',
      status: 'À faire',
      order: 1,
      version: 1,
    },
  ])
  let searchURL: URL | undefined
  await page.route('**/api/v1/search**', async (route) => {
    searchURL = new URL(route.request().url())
    await route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify([
        {
          item: {
            id: 'item-search',
            listId: 'list-1',
            type: 'task',
            title: 'Préparer un café',
            description: '',
            status: 'À faire',
            order: 1,
            version: 1,
          },
          excerpt: 'Acheter le café moulu',
          highlight: 'café',
        },
      ]),
    })
  })
  await page.goto('/parametres')
  if ((page.viewportSize()?.width ?? 1280) < 640)
    await page.getByRole('button', { name: 'Ouvrir la recherche globale' }).click()
  const search = page.getByRole('textbox', { name: 'Recherche globale' })
  await search.fill('cafe')
  await expect(page.getByText('Préparer un café')).toBeVisible()
  await expect(page.locator('mark')).toHaveText('café')

  await selectDropdown(page.getByTestId('global-search-list'), 'list-1')
  await page.getByTestId('global-search-type').fill('task')
  await selectDropdown(page.getByTestId('global-search-status'), 'À faire')
  await page.getByLabel('Inclure les éléments archivés').check()
  await expect.poll(() => searchURL?.searchParams.get('listId')).toBe('list-1')
  await expect.poll(() => searchURL?.searchParams.get('type')).toBe('task')
  await expect.poll(() => searchURL?.searchParams.get('status')).toBe('À faire')
  await expect.poll(() => searchURL?.searchParams.get('includeArchived')).toBe('true')
})

test('la recherche globale par PublicID ouvre le résultat dans sa liste', async ({ page }) => {
  const target = {
    ...baseItem,
    id: 'public-id-item',
    listId: 'list-2',
    publicId: 'HS-42',
    title: 'Retrouver le compte rendu',
    status: 'À faire',
    order: 1,
    version: 1,
  }
  await mockApp(page, [target])
  // The query string matters: without this list, the page falls back to the first one.
  await page.route('**/api/v1/lists?archived=false', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify([baseList, { ...baseList, id: 'list-2', name: 'Projets' }]),
    }),
  )
  let requestedQuery = ''
  await page.route('**/api/v1/search**', async (route) => {
    requestedQuery = new URL(route.request().url()).searchParams.get('q') ?? ''
    await route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify([
        {
          item: target,
          excerpt: 'HS-42',
          highlight: 'HS-42',
        },
      ]),
    })
  })

  await page.goto('/parametres')
  if ((page.viewportSize()?.width ?? 1280) < 640)
    await page.getByRole('button', { name: 'Ouvrir la recherche globale' }).click()
  await page.getByRole('textbox', { name: 'Recherche globale' }).fill('hs42')
  await expect(page.locator('mark')).toHaveText('HS-42')
  await expect.poll(() => requestedQuery).toBe('hs42')

  await page.locator('a[href*="listId=list-2"]').click()
  // The page is displayed before checking the address: a fallback would have changed it by then.
  await expect(page.getByRole('heading', { name: 'Projets', level: 1 })).toBeAttached()
  await expect(page).toHaveURL(/listId=list-2&item=HS-42/)
})

test('la recherche textuelle d’une vue trouve un PublicID sans casse ni tiret', async ({
  page,
}) => {
  const target = {
    ...baseItem,
    id: 'public-id-item',
    publicId: 'HS-42',
    title: 'Retrouver le compte rendu',
    status: 'À faire',
    order: 1,
    version: 1,
  }
  await mockApp(page, [
    target,
    {
      ...baseItem,
      id: 'other-item',
      title: 'Préparer le matériel',
      status: 'À faire',
      order: 2,
      version: 1,
    },
  ])
  await page.goto('/listes?listId=list-1')

  const search = page.getByRole('searchbox', { name: 'Rechercher dans la vue' })
  await expect(search).toBeVisible()
  await search.fill('hs42')
  await expect(page.getByText(target.title)).toBeVisible()
  await expect(page.getByText('Préparer le matériel')).toHaveCount(0)

  await search.fill('HS-42')
  await expect(page.getByText(target.title)).toBeVisible()
  await expect(page.getByText('Préparer le matériel')).toHaveCount(0)
})
