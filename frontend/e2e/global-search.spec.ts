import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { baseItem, list as baseList, mockApp } from './support/lists'

test('the global search shows a server excerpt that can be filtered and highlights the term', async ({
  page,
}) => {
  await mockApp(page, [
    {
      ...baseItem,
      id: 'item-search',
      title: 'Prepare the café',
      status: 'To do',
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
            title: 'Prepare the café',
            description: '',
            status: 'To do',
            order: 1,
            version: 1,
          },
          excerpt: 'Buy supplies for the café',
          highlight: 'café',
        },
      ]),
    })
  })
  await page.goto('/settings')
  if ((page.viewportSize()?.width ?? 1280) < 640)
    await page.getByRole('button', { name: 'Open global search' }).click()
  const search = page.getByRole('textbox', { name: 'Global search' })
  await search.fill('cafe')
  await expect(page.getByText('Prepare the café')).toBeVisible()
  await expect(page.locator('mark')).toHaveText('café')

  await selectDropdown(page.getByTestId('global-search-list'), 'list-1')
  await page.getByTestId('global-search-type').fill('task')
  await selectDropdown(page.getByTestId('global-search-status'), 'To do')
  await page.getByLabel('Include archived items').check()
  await expect.poll(() => searchURL?.searchParams.get('listId')).toBe('list-1')
  await expect.poll(() => searchURL?.searchParams.get('type')).toBe('task')
  await expect.poll(() => searchURL?.searchParams.get('status')).toBe('To do')
  await expect.poll(() => searchURL?.searchParams.get('includeArchived')).toBe('true')
})

test('the global search by public id opens the result in its list', async ({ page }) => {
  const target = {
    ...baseItem,
    id: 'public-id-item',
    listId: 'list-2',
    publicId: 'HS-42',
    title: 'Find the meeting notes',
    status: 'To do',
    order: 1,
    version: 1,
  }
  await mockApp(page, [target])
  // The query string matters: without this list, the page falls back to the first one.
  await page.route('**/api/v1/lists?archived=false', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify([baseList, { ...baseList, id: 'list-2', name: 'Projects' }]),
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

  await page.goto('/settings')
  if ((page.viewportSize()?.width ?? 1280) < 640)
    await page.getByRole('button', { name: 'Open global search' }).click()
  await page.getByRole('textbox', { name: 'Global search' }).fill('hs42')
  await expect(page.locator('mark')).toHaveText('HS-42')
  await expect.poll(() => requestedQuery).toBe('hs42')

  await page.locator('a[href*="listId=list-2"]').click()
  // The page is displayed before checking the address: a fallback would have changed it by then.
  await expect(page.getByRole('heading', { name: 'Projects', level: 1 })).toBeAttached()
  await expect(page).toHaveURL(/listId=list-2&item=HS-42/)
})

test('the text search of a view finds a public id without case or hyphen', async ({ page }) => {
  const target = {
    ...baseItem,
    id: 'public-id-item',
    publicId: 'HS-42',
    title: 'Find the meeting notes',
    status: 'To do',
    order: 1,
    version: 1,
  }
  await mockApp(page, [
    target,
    {
      ...baseItem,
      id: 'other-item',
      title: 'Prepare the equipment',
      status: 'To do',
      order: 2,
      version: 1,
    },
  ])
  await page.goto('/lists?listId=list-1')

  const search = page.getByRole('searchbox', { name: 'Search the view' })
  await expect(search).toBeVisible()
  await search.fill('hs42')
  await expect(page.getByText(target.title)).toBeVisible()
  await expect(page.getByText('Prepare the equipment')).toHaveCount(0)

  await search.fill('HS-42')
  await expect(page.getByText(target.title)).toBeVisible()
  await expect(page.getByText('Prepare the equipment')).toHaveCount(0)
})
