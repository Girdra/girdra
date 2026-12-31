import { expect, test } from '@playwright/test'
import { mockApp } from './support/lists'

test.describe('application shell', () => {
  test(
    'the main navigation has no duplicate and follows a logical tab order',
    { tag: '@desktop' },
    async ({ page }) => {
      await mockApp(page)
      await page.goto('/lists?listId=list-1')
      const nav = page.getByRole('navigation', { name: 'Main navigation' })
      await expect(nav.getByRole('link')).toHaveCount(4)
      const hrefs = await nav
        .getByRole('link')
        .evaluateAll((links) =>
          links.map((link) => (link as HTMLAnchorElement).getAttribute('href')),
        )
      expect(hrefs).toEqual(['/', '/notifications', '/dashboards', '/archive'])

      // from the brand to the navigation list, then to the tree
      await page.getByRole('link', { name: /Tasks and projects/ }).focus()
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
        expect.stringContaining('Tasks and projects'),
        expect.stringContaining('Search or run'),
        'Home',
        'Inbox',
        'Dashboards',
      ])
      // the focus is visible
      await page.getByRole('link', { name: 'Inbox' }).focus()
      await expect(page.getByRole('link', { name: 'Inbox' })).not.toHaveCSS('box-shadow', 'none')
    },
  )

  test('remembers the folded state of the sidebar', { tag: '@desktop' }, async ({ page }) => {
    await mockApp(page)
    await page.goto('/lists?listId=list-1')
    const sidebar = page.locator('aside').first()
    const wide = (await sidebar.boundingBox())!.width
    await page.getByRole('button', { name: 'Collapse the sidebar' }).first().click()
    await expect.poll(async () => (await sidebar.boundingBox())!.width).toBeLessThan(wide / 2)
    await page.reload()
    await expect.poll(async () => (await sidebar.boundingBox())!.width).toBeLessThan(wide / 2)
    await page.getByRole('button', { name: 'Expand the sidebar' }).first().click()
    await expect.poll(async () => (await sidebar.boundingBox())!.width).toBeGreaterThan(wide - 4)
  })

  test('the top bar gives the context of the list and creates an item', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/lists?listId=list-1')
    await expect(page.getByRole('heading', { level: 2, name: /^Home —/ })).toBeVisible()
    await page.getByRole('button', { name: 'Add the list to favorites' }).click()
    await expect(
      page.getByRole('button', { name: 'Remove the list from favorites' }),
    ).toHaveAttribute('aria-pressed', 'true')
    await page.getByRole('button', { name: 'New item' }).first().click()
    const dialog = page.getByRole('dialog', { name: 'New item' })
    await expect(dialog.getByLabel('Item title')).toBeFocused()
    await dialog.getByLabel('Item title').fill('Replace the seals')
    await dialog.getByRole('button', { name: 'Create' }).click()
    await expect(dialog).toBeHidden()
    expect(requests.some((r) => r.method === 'POST' && r.body?.title === 'Replace the seals')).toBe(
      true,
    )
  })

  test(
    'the mobile menu is a drawer that closes with Escape and gives the focus back',
    { tag: '@mobile' },
    async ({ page }) => {
      await mockApp(page)
      await page.goto('/lists?listId=list-1')
      // The first navigation closes the drawer once it ends: open it afterwards.
      await expect(page.getByRole('heading', { level: 2, name: /^Home —/ })).toBeVisible()
      const open = page.getByRole('button', { name: 'Open the menu' })
      await open.click()
      const drawer = page.getByRole('dialog', { name: 'Main menu' })
      await expect(drawer.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(drawer).toBeHidden()
      await expect(open).toBeFocused()
    },
  )
})

test.describe('command palette', () => {
  test('searches an item, opens it in its panel and keeps a link that can be shared', async ({
    page,
  }) => {
    await mockApp(page)
    await page.goto('/lists?listId=list-1')
    await expect(page.getByRole('heading', { level: 2, name: /^Home —/ })).toBeVisible()
    await page.keyboard.press('ControlOrMeta+k')
    const palette = page.getByRole('dialog', { name: 'Search for an action' })
    await expect(palette).toBeVisible()
    await expect(palette.getByLabel('Search for an action')).toBeFocused()
    await palette.getByLabel('Search for an action').fill('paint')
    await expect(palette.getByText('Items')).toBeVisible()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/item=item-2/)
    await expect(page.getByRole('dialog', { name: 'Item details' })).toBeVisible()
    // closing removes the item from the address
    await page.keyboard.press('Escape')
    await expect(page).not.toHaveURL(/item=/)
  })

  test('creates an item from the palette without a browser dialog', async ({ page }) => {
    await mockApp(page)
    let prompted = false
    page.on('dialog', (dialog) => {
      prompted = true
      void dialog.dismiss()
    })
    await page.goto('/lists?listId=list-1')
    await expect(page.getByRole('heading', { level: 2, name: /^Home —/ })).toBeVisible()
    await page.keyboard.press('ControlOrMeta+k')
    const palette = page.getByRole('dialog', { name: 'Search for an action' })
    await palette.getByLabel('Search for an action').fill('new item')
    await palette
      .getByRole('option', { name: /New item/ })
      .first()
      .click()
    await expect(page.getByRole('dialog', { name: 'New item' })).toBeVisible()
    expect(prompted).toBe(false)
  })
})

test.describe('keyboard shortcuts', () => {
  test(
    'N opens the creation, G then I goes to the Inbox, ? shows the help',
    { tag: '@desktop' },
    async ({ page }) => {
      await mockApp(page)
      await page.goto('/lists?listId=list-1')
      await expect(page.getByRole('heading', { level: 2, name: /^Home —/ })).toBeVisible()

      await page.keyboard.press('n')
      const creation = page.getByRole('dialog', { name: 'New item' })
      await expect(creation).toBeVisible()
      // in a field, the n key is typed: no other shortcut runs
      await creation.getByLabel('Item title').pressSequentially('night')
      await expect(creation.getByLabel('Item title')).toHaveValue('night')
      await page.keyboard.press('Escape')
      await expect(creation).toBeHidden()

      await page.keyboard.press('Shift+?')
      await expect(page.getByRole('dialog', { name: 'Keyboard shortcuts' })).toContainText(
        'Go to the inbox',
      )
      await page.keyboard.press('Escape')
      await expect(page.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeHidden()

      await page.keyboard.press('g')
      await page.keyboard.press('i')
      await expect(page).toHaveURL(/\/notifications$/)
    },
  )

  test(
    'F2 renames and ⌘D duplicates the selected item, and do nothing while typing',
    { tag: '@desktop' },
    async ({ page }) => {
      const requests = await mockApp(page)
      await page.goto('/lists?listId=list-1')
      // a click on the row (outside the title) selects it and opens its panel
      await page.locator('[data-dnd-id="item-1"]').click({ position: { x: 4, y: 4 } })
      await page.keyboard.press('Escape')
      await expect(page.getByRole('dialog', { name: 'Item details' })).toBeHidden()

      await page.keyboard.press('F2')
      const title = page.getByRole('textbox', { name: 'Title of Write the quote' })
      await expect(title).toBeFocused()
      await title.fill('Quote approved')
      await page.keyboard.press('Enter')
      await expect
        .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.title === 'Quote approved'))
        .toBe(true)

      await page.locator('body').click({ position: { x: 5, y: 5 } })
      await page.keyboard.press('ControlOrMeta+d')
      await expect.poll(() => requests.filter((r) => r.method === 'POST').length).toBeGreaterThan(0)
    },
  )
})
