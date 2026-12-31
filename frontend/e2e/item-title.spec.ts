import { expect, test, type Page } from '@playwright/test'
import { baseItem, list, mockApp, type Item } from './support/lists'

const item = (id: string, title: string, extra: Partial<Item> = {}): Item => ({
  ...baseItem,
  id,
  title,
  status: 'To do',
  order: 1024,
  version: 1,
  ...extra,
})
const items = [item('a', 'Paint the living room'), item('b', 'Call the plumber', { order: 2048 })]
const title = (page: Page) => page.getByRole('link', { name: 'Paint the living room' })
const panel = (page: Page) => page.getByRole('dialog', { name: 'Item details' })
const VIEWS = ['list', 'board', 'table']

test.describe('title of an item in a view', () => {
  for (const view of VIEWS)
    test(`a click opens the panel: ${view}`, { tag: '@desktop' }, async ({ page }) => {
      await mockApp(page, items)
      await page.goto(`/lists?listId=list-1&view=builtin:${view}:list-1`)
      await title(page).click()
      await expect(panel(page)).toBeVisible()
      await expect(page).toHaveURL(/item=a/)
      await expect(page.getByRole('textbox', { name: 'Title of Paint' })).toHaveCount(0)
    })

  for (const view of ['list', 'board'])
    test(`a tap opens the panel: ${view}`, { tag: '@mobile' }, async ({ page }) => {
      await mockApp(page, items)
      await page.goto(`/lists?listId=list-1&view=builtin:${view}:list-1`)
      await title(page).tap()
      await expect(panel(page)).toBeVisible()
    })

  test('Enter opens it, F2 renames it', { tag: '@desktop' }, async ({ page }) => {
    const requests = await mockApp(page, items)
    await page.goto('/lists?listId=list-1')
    await title(page).focus()
    await page.keyboard.press('Enter')
    await expect(panel(page)).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(panel(page)).toBeHidden()
    await expect(title(page)).toBeFocused()

    await page.keyboard.press('F2')
    const input = page.getByRole('textbox', { name: 'Title of Paint the living room' })
    await expect(input).toBeFocused()
    await input.fill('Paint the kitchen')
    await page.keyboard.press('Enter')
    await expect
      .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.title === 'Paint the kitchen'))
      .toBe(true)
  })

  test('uses the opening mode of the list', { tag: '@desktop' }, async ({ page }) => {
    await mockApp(page, items)
    await page.route('**/api/v1/lists*', (route) =>
      route.fulfill({ json: [{ ...list, itemOpenMode: 'modal' }] }),
    )
    await page.goto('/lists?listId=list-1')
    await title(page).click()
    await expect(panel(page).getByRole('button', { name: 'Dialog' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
  })

  test(
    'opens a new tab with the modifier key or the middle button',
    { tag: '@desktop' },
    async ({ page, context }) => {
      await mockApp(page, items)
      await page.goto('/lists?listId=list-1')
      for (const options of [
        { modifiers: ['ControlOrMeta' as const] },
        { button: 'middle' as const },
      ]) {
        const opened = context.waitForEvent('page')
        await title(page).click(options)
        const tab = await opened
        await expect(tab).toHaveURL(/item=a/)
        await tab.close()
        await expect(panel(page)).toBeHidden()
      }
    },
  )

  test('a row can still be dragged by its title', { tag: '@desktop' }, async ({ page }) => {
    const requests = await mockApp(page, items)
    await page.goto('/lists?listId=list-1&view=builtin:board:list-1')
    await page.getByRole('button', { name: 'Show empty columns' }).click()
    const from = (await title(page).boundingBox())!
    const to = (await page.getByRole('region', { name: 'Column Done' }).boundingBox())!
    await page.mouse.move(from.x + 20, from.y + from.height / 2)
    await page.mouse.down()
    await page.mouse.move(to.x + to.width / 2, to.y + 60, { steps: 10 })
    await page.mouse.up()
    await expect
      .poll(() => requests.some((r) => JSON.stringify(r.body ?? {}).includes('"status":"Done"')))
      .toBe(true)
    await expect(panel(page)).toBeHidden()
  })
})

test('the panel starts on its title, then Tab reaches its controls', async ({ page }) => {
  await mockApp(page, items)
  await page.goto('/lists?listId=list-1')
  await title(page).click()
  const heading = panel(page).getByRole('heading', { name: 'Item details' })
  await expect(heading).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(heading).not.toBeFocused()
  expect(await panel(page).evaluate((element) => element.contains(document.activeElement))).toBe(
    true,
  )
})

test('a lone column keeps a readable width', { tag: '@desktop' }, async ({ page }) => {
  await mockApp(page, items)
  await page.goto('/lists?listId=list-1&view=builtin:board:list-1')
  const column = page.getByRole('region', { name: 'Column To do' })
  await expect(column).toBeVisible()
  expect((await column.boundingBox())!.width).toBeLessThanOrEqual(384)
})

test(
  'the status of a row is not cut off when there is room',
  { tag: '@desktop' },
  async ({ page }) => {
    await mockApp(page, [item('a', 'Paint the living room', { status: 'Not commissioned' })])
    await page.goto('/lists?listId=list-1')
    const label = page
      .getByRole('combobox', { name: 'Status of Paint the living room' })
      .locator('span')
      .last()
    await expect(label).toHaveText('Not commissioned')
    expect(await label.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
  },
)
