import { selectDropdown } from './support/dropdown'
import { expect, test } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

const item = (id: string, title: string, extra: Partial<Item> = {}): Item => ({
  ...baseItem,
  id,
  title,
  status: 'To do',
  order: 1024,
  version: 1,
  ...extra,
})
const items = [
  item('p', 'Renovate the kitchen', { isParent: true, order: 1024 }),
  item('c', 'Choose the furniture', { parentId: 'p', depth: 1, order: 2048 }),
  item('o', 'Call the plumber', { order: 3072 }),
]
const panel = (page: import('@playwright/test').Page) =>
  page.getByRole('dialog', { name: 'Item details' })

test.describe('item panel', () => {
  test('saves by itself and says so, without a Save button', async ({ page }) => {
    const requests = await mockApp(page, items)
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    await expect(panel(page)).toBeVisible()
    await expect(panel(page).getByRole('button', { name: 'Save' })).toHaveCount(0)
    await panel(page).getByLabel('Title', { exact: true }).fill('Call the plumber tomorrow')
    await expect(panel(page).getByText('Saved')).toBeVisible()
    expect(
      requests.some((r) => r.method === 'PUT' && r.body?.title === 'Call the plumber tomorrow'),
    ).toBe(true)
    await panel(page).getByLabel('Description').fill('Quote for the leak')
    await expect
      .poll(() => requests.some((r) => r.body?.description === 'Quote for the leak'))
      .toBe(true)
  })

  test('renders the description in Markdown while typing and saves it in Markdown', async ({
    page,
  }) => {
    const requests = await mockApp(page, items)
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const description = panel(page).getByRole('textbox', { name: 'Description' })
    await description.click()
    await page.keyboard.type('## Steps')
    await page.keyboard.press('Enter')
    await page.keyboard.type('[ ] Turn off the water')
    await page.keyboard.press('Enter')
    await page.keyboard.type('Call **soon** ')
    await expect(description.locator('h2')).toHaveText('Steps')
    await expect(description.getByRole('checkbox')).toHaveCount(2)
    await expect(description.locator('strong')).toHaveText('soon')
    await expect
      .poll(() => requests.findLast((r) => r.body?.description !== undefined)?.body?.description)
      .toBe('## Steps\n\n- [ ] Turn off the water\n- [ ] Call **soon**')
  })

  test('keeps the dialog stable after two spaces at the end of a line and the SSE echo', async ({
    page,
  }) => {
    const pageErrors: string[] = []
    page.on('pageerror', (error) => pageErrors.push(error.message))
    const requests = await mockApp(page, [
      item('o', 'Call the plumber', { description: 'Context\nNext' }),
    ])
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })

    const dialog = panel(page)
    const description = dialog.getByRole('textbox', { name: 'Description' })
    await description.locator('p').first().click()
    await page.keyboard.press('End')
    await page.keyboard.type('  ')
    await expect
      .poll(() => requests.findLast((request) => request.body?.description !== undefined)?.body)
      .toMatchObject({ description: 'Context  \nNext' })
    await expect(dialog.getByText('Saved')).toBeVisible()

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
    await expect(description).toContainText('Context')
    await expect(description).toContainText('Next')
    await dialog.getByRole('button', { name: 'Close' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('tab', { name: 'Board' })).toBeVisible()
  })

  test('does not reload the page after a change in the content of the card', async ({ page }) => {
    let pageLoads = 0
    const pageErrors: string[] = []
    page.on('load', () => pageLoads++)
    page.on('pageerror', (error) => pageErrors.push(error.message))
    const requests = await mockApp(page, [item('o', 'Call the plumber')])

    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    const openedURL = page.url()
    const loadsAtOpen = pageLoads

    await dialog.getByLabel('Title', { exact: true }).fill('Call the plumber tomorrow')
    await expect(dialog.getByText('Saved')).toBeVisible()
    await dialog.getByRole('textbox', { name: 'Description' }).fill('Check the leak')
    await expect
      .poll(() => requests.findLast((request) => request.body?.description === 'Check the leak'))
      .toBeTruthy()
    await expect(dialog.getByText('Saved')).toBeVisible()
    await page.waitForTimeout(500)

    expect(pageLoads).toBe(loadsAtOpen)
    expect(page.url()).toBe(openedURL)
    expect(pageErrors).toEqual([])
    await expect(dialog).toBeVisible()
    await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue(
      'Call the plumber tomorrow',
    )
  })

  test('handles repeated invalidations as REST pulls, without closing the detail', async ({
    page,
  }) => {
    await mockApp(page, [item('o', 'Call the plumber')])
    const itemReads: string[] = []
    page.on('request', (request) => {
      if (request.method() === 'GET' && new URL(request.url()).pathname === '/api/v1/items')
        itemReads.push(request.url())
    })
    await page.goto('/lists?listId=list-1')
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
    await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue('Call the plumber')
  })

  test('shows the location, the parent and the sub-items', async ({ page }) => {
    await mockApp(page, items)
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="c"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    await expect(dialog.getByRole('navigation', { name: 'Item location' })).toContainText(
      'Renovate the kitchen',
    )
    await dialog.getByRole('button', { name: /Open the parent/ }).click()
    await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue('Renovate the kitchen')
    await expect(dialog.getByRole('region', { name: 'Sub-items' })).toContainText(
      'Choose the furniture',
    )
    await dialog.getByRole('button', { name: 'Next item' }).click()
    await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue('Choose the furniture')
    await expect(page).toHaveURL(/item=c/)
    await dialog.getByRole('button', { name: 'Previous item' }).click()
    await expect(page).toHaveURL(/item=p/)
  })

  test('creates a sub-item', async ({ page }) => {
    const requests = await mockApp(page, items)
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    await panel(page).getByLabel('New sub-item').fill('Buy the seals')
    await panel(page).getByRole('button', { name: 'Add', exact: true }).click()
    await expect
      .poll(() => requests.some((r) => r.method === 'POST' && r.body?.parentId === 'o'))
      .toBe(true)
  })

  test('resolves the version conflict from the server without a generic remote alert', async ({
    page,
  }) => {
    await mockApp(page, items, [409])
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    await dialog.getByLabel('Title', { exact: true }).fill('My draft')
    await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue(
      'Call the plumber (server)',
    )
    await expect(dialog.getByRole('alert')).toHaveCount(0)
  })

  test('does not confirm offline and saves again after the reconnection', async ({
    page,
    context,
  }) => {
    const requests = await mockApp(page, items)
    let offline = false
    await page.route('**/api/v1/items/*', async (route) => {
      if (offline && route.request().method() === 'PUT') return route.abort('internetdisconnected')
      return route.fallback()
    })
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    offline = true
    await context.setOffline(true)
    await dialog.getByLabel('Title', { exact: true }).fill('Synchronize after the reconnection')
    await expect(dialog.getByText('Waiting to synchronize')).toBeVisible()
    await expect(
      page.getByRole('region', { name: 'Offline status and synchronization' }),
    ).toContainText('1 change waiting')
    await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue(
      'Synchronize after the reconnection',
    )
    await expect(dialog.getByText('Saved')).toHaveCount(0)
    expect(
      requests.some(
        (request) =>
          request.method === 'PUT' && request.body?.title === 'Synchronize after the reconnection',
      ),
    ).toBe(false)

    offline = false
    await context.setOffline(false)
    await expect
      .poll(() =>
        requests.some(
          (request) =>
            request.method === 'PUT' &&
            request.body?.title === 'Synchronize after the reconnection',
        ),
      )
      .toBe(true)
    expect(
      requests.find(
        (request) =>
          request.method === 'PUT' && request.body?.title === 'Synchronize after the reconnection',
      )?.body,
    ).toMatchObject({ version: 1, title: 'Synchronize after the reconnection' })
    await expect(dialog.getByText('Saved')).toBeVisible()
  })

  test(
    'keeps the panel while navigating and remembers its width',
    { tag: '@desktop' },
    async ({ page }) => {
      await page.setViewportSize({ width: 1600, height: 900 })
      await mockApp(page, items)
      await page.goto('/lists?listId=list-1')
      await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
      const dialog = panel(page)
      const handle = dialog.getByRole('separator', { name: 'Width of the side panel' })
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
      await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue('Call the plumber')
      await page
        .getByRole('navigation', { name: 'Main navigation' })
        .getByRole('link', { name: 'Home', exact: true })
        .click()
      await expect(page).toHaveURL(/\/$/)
      await expect(dialog).toBeVisible()
      await dialog.getByLabel('Title', { exact: true }).fill('Plumber tomorrow')
      await expect(dialog.getByText('Saved')).toBeVisible()
      await dialog.getByRole('button', { name: 'Close' }).click()
      await expect(dialog).toBeHidden()
      await page.goto('/lists?listId=list-1')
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

  test(
    'opens in the three modes without leaving the view',
    { tag: '@desktop' },
    async ({ page }) => {
      await mockApp(page, items)
      await page.goto('/lists?listId=list-1')
      await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
      const dialog = panel(page)
      const box = async () => (await dialog.boundingBox())!
      await dialog.getByRole('button', { name: 'Dialog' }).click()
      await expect(dialog.getByRole('button', { name: 'Dialog' })).toHaveAttribute(
        'aria-pressed',
        'true',
      )
      await dialog.getByRole('button', { name: 'Full screen' }).click()
      await expect.poll(async () => (await box()).width).toBeGreaterThan(1000)
      await dialog.getByRole('button', { name: 'Side panel' }).click()
      await expect.poll(async () => (await box()).width).toBeLessThan(900)
      await page.keyboard.press('Escape')
      await expect(dialog).toBeHidden()
      await expect(page.getByRole('heading', { level: 2, name: /^Home —/ })).toBeVisible()
    },
  )

  test('adds a relation and a web link from the Links tab', async ({ page }) => {
    const requests = await mockApp(page, [
      item('source', 'Prepare the works'),
      item('target', 'Order the materials', { publicId: 'HS-000002' }),
    ])
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="source"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    await dialog.getByRole('tab', { name: /Links/ }).click()

    await dialog.getByLabel('Search by ID or title').fill('HS-000002')
    await selectDropdown(dialog.getByLabel('Target item'), 'target')
    await dialog.getByRole('button', { name: 'Add the link' }).click()
    await expect(dialog.getByRole('region', { name: 'Relations' })).toContainText(
      'Order the materials',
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

    await selectDropdown(dialog.getByLabel('Link type'), 'web')
    await dialog.getByLabel('URL (http or https)').fill('https://github.com/org/repo/pull/12')
    await dialog.getByLabel('Title (optional)').fill('Pull request')
    await dialog.getByRole('button', { name: 'Add the link' }).click()
    await expect(dialog.getByRole('region', { name: 'Applications' })).toContainText('Pull request')
    await dialog.getByLabel('URL (http or https)').fill('https://github.com/org/repo/issues/13')
    await dialog.getByLabel('Title (optional)').fill('Followed issue')
    await dialog.getByRole('button', { name: 'Add the link' }).click()
    await expect(dialog.getByRole('region', { name: 'Applications' })).toContainText('Closed')
    await expect(dialog.getByRole('tab', { name: /Links/ })).toContainText('3')
  })

  test('closes with Escape and gives the focus back to the original row', async ({ page }) => {
    await mockApp(page, items)
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    await expect(panel(page)).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(panel(page)).toBeHidden()
    await expect(page).not.toHaveURL(/item=/)
    // the focus comes back to the list, not to the whole page
    await expect(page.locator('[data-dnd-id="o"]')).toBeFocused()
  })

  test(
    'closes with Escape after navigating out of the list',
    { tag: '@desktop' },
    async ({ page }) => {
      await mockApp(page, items)
      await page.goto('/lists?listId=list-1')
      await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
      const dialog = panel(page)
      await page
        .getByRole('navigation', { name: 'Main navigation' })
        .getByRole('link', { name: 'Home', exact: true })
        .click()
      await expect(page).toHaveURL(/\/$/)
      await expect(dialog).toBeVisible()

      await page.keyboard.press('Escape')

      await expect(dialog).toBeHidden()
    },
  )

  test('keeps the item outside the panel after a filter and its reset', async ({ page }) => {
    const filteredItems = [
      ...items.slice(0, 2),
      item('o', 'Call the plumber', { status: 'To do', order: 3072 }),
    ]
    filteredItems[0] = { ...filteredItems[0]!, status: 'In progress' }
    await mockApp(page, filteredItems)
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    await page.keyboard.press('Escape')

    const detailTitle = page.getByRole('heading', { name: 'Call the plumber', exact: true })
    await expect(detailTitle).toBeVisible()
    await page.getByRole('button', { name: 'Filter' }).click()
    const filters = page.getByRole('group', { name: 'View filters' })
    await filters.getByRole('button', { name: 'Add a filter' }).click()
    await page.getByRole('combobox', { name: 'Field of filter 1' }).click()
    await page.getByRole('option', { name: 'Status', exact: true }).click()
    await page.getByRole('checkbox', { name: 'In progress', exact: true }).click()
    await page.keyboard.press('Escape')

    await expect(page.locator('[data-dnd-id="o"]')).toHaveCount(0)
    await expect(detailTitle).toBeVisible()
    await page.getByRole('button', { name: /^Filter/ }).click()
    await page
      .getByRole('group', { name: 'View filters' })
      .getByRole('button', {
        name: 'Clear all',
      })
      .click()
    await page.keyboard.press('Escape')
    await expect(page.locator('[data-dnd-id="o"]')).toBeVisible()
    await expect(detailTitle).toBeVisible()

    await page.getByRole('button', { name: 'Actions for Call the plumber' }).click()
    await page.getByRole('menuitem', { name: 'Archive' }).click()
    await expect(detailTitle).toBeHidden()
  })

  test('adds a checklist under the description, checks it and shows 1/2 in the list', async ({
    page,
  }) => {
    const requests = await mockApp(page, items)
    await page.goto('/lists?listId=list-1')
    await page.locator('[data-dnd-id="o"]').click({ position: { x: 4, y: 4 } })
    const dialog = panel(page)
    await dialog.getByRole('button', { name: 'Add a checklist' }).click()
    const newEntry = dialog.getByLabel('New line in Checklist')
    await newEntry.fill('Turn off the water')
    await newEntry.press('Enter')
    await newEntry.fill('Replace the seal')
    await newEntry.press('Enter')
    await dialog.getByRole('checkbox', { name: 'Check Turn off the water' }).click()
    await expect
      .poll(() => requests.findLast((r) => r.method === 'PUT' && r.body?.checklists)?.body)
      .toMatchObject({
        checklists: [
          {
            name: 'Checklist',
            entries: [
              { text: 'Turn off the water', checked: true },
              { text: 'Replace the seal', checked: false },
            ],
          },
        ],
      })
    await expect(
      page.locator('[data-dnd-id="o"]').getByRole('img', {
        name: 'Checklist: 1 of 2 lines checked',
      }),
    ).toBeVisible()
  })
})
