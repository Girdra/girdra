import { expect, test } from '@playwright/test'
import { mockApp } from './support/lists'

test.describe('actions menu of an item', () => {
  test('a list row opens a real actions menu, with the keyboard and the right click', async ({
    page,
  }) => {
    const requests = await mockApp(page)
    await page.goto('/lists?listId=list-1')
    const trigger = page.getByRole('button', { name: 'Actions for Write the quote' })
    await trigger.focus()
    await page.keyboard.press('Enter')
    const menu = page.getByRole('menu', { name: 'Actions for Write the quote' })
    await expect(menu).toBeVisible()
    for (const label of ['Rename', 'Duplicate', 'Copy the link', 'Archive'])
      await expect(menu.getByRole('menuitem', { name: label })).toBeVisible()
    await expect(menu.getByRole('menuitem', { name: /Move to a column/ })).toBeVisible()

    // submenu with the current value checked
    await menu.getByRole('menuitem', { name: /Move to a column/ }).focus()
    await page.keyboard.press('ArrowRight')
    const column = page.getByRole('menuitemcheckbox', { name: 'To do' })
    await expect(column).toHaveAttribute('aria-checked', 'true')
    await page.getByRole('menuitemcheckbox', { name: 'Done' }).click()
    await expect
      .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.status === 'Done'))
      .toBe(true)

    // Escape closes the menu and gives the focus back to the trigger
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(menu).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(menu).toBeHidden()
    await expect(trigger).toBeFocused()

    // right click: same menu. The button is pressed and not released: on a phone the menu is tall
    // and can open under the pointer, whose release would at once activate the entry below it.
    const title = await page.getByRole('link', { name: 'Write the quote' }).boundingBox()
    if (!title) throw new Error('missing title')
    await page.mouse.move(title.x + title.width / 2, title.y + title.height / 2)
    await page.mouse.down({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: 'Duplicate' })).toBeVisible()
    await page.mouse.up({ button: 'right' })
    await page.keyboard.press('Escape')
  })

  test('renames from the menu: the title becomes editable with the focus', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Actions for Write the quote' }).click()
    await page.getByRole('menuitem', { name: 'Rename' }).click()
    const title = page.getByRole('textbox', { name: 'Title of Write the quote' })
    await expect(title).toBeFocused()
    await title.fill('Write the final quote')
    await page.keyboard.press('Enter')
    await expect
      .poll(() =>
        requests.some((r) => r.method === 'PUT' && r.body?.title === 'Write the final quote'),
      )
      .toBe(true)
  })

  test('duplicates then archives logically, with a message to undo', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Actions for Write the quote' }).click()
    await page.getByRole('menuitem', { name: 'Duplicate' }).click()
    await expect(page.getByText('Write the quote (copy)').first()).toBeVisible()
    expect(requests.some((r) => r.method === 'POST' && r.path === '/api/v1/items')).toBe(true)

    await page.getByRole('button', { name: 'Actions for Paint the living room' }).click()
    await page.getByRole('menuitem', { name: 'Archive' }).click()
    await expect(page.getByText('Paint the living room')).toBeHidden()
    await expect(page.getByText('Item archived.')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Cancel' })).toBeVisible()
    expect(requests.some((r) => r.path === '/api/v1/items/item-2/archive')).toBe(true)
    // no physical deletion
    expect(requests.some((r) => r.method === 'DELETE')).toBe(false)
  })

  test('a board card has its actions menu, where “Move” remains an option', async ({ page }) => {
    const requests = await mockApp(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    const card = page.getByRole('button', { name: 'Actions for Paint the living room' })
    await card.click()
    const menu = page.getByRole('menu', { name: 'Actions for Paint the living room' })
    await expect(menu.getByRole('menuitem', { name: 'Duplicate' })).toBeVisible()
    await expect(menu.getByRole('menuitem', { name: /Move to a column/ })).toBeVisible()
    await menu.getByRole('menuitem', { name: /Move to a column/ }).hover()
    // The submenu opens where there is room (to the left of a card at the edge of the screen): the
    // pointer reaches it along a path, like a real mouse, and not in one jump.
    const target = page.getByRole('menuitemcheckbox', { name: 'Done' })
    if (test.info().project.name === 'desktop') {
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
      if (!box) throw new Error('missing submenu')
      await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 12 })
    }
    await target.click()
    await expect
      .poll(() => requests.some((r) => r.method === 'PUT' && r.body?.status === 'Done'))
      .toBe(true)
  })

  test('opens the panel from the Board to assign a member who has access, without the legacy visibility', async ({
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
              name: 'Other',
              role: 'member',
              status: 'active',
            },
            {
              id: 'revoked',
              email: 'revoked@girdra.test',
              name: 'Revoked',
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
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    await page.getByRole('button', { name: 'Actions for Write the quote' }).click()
    await page.getByRole('menuitem', { name: 'Assign…' }).click()
    await page.getByRole('button', { name: 'Assigned to: Nobody' }).click()
    const picker = page.getByTestId('assignee-picker')
    await expect(picker.getByRole('menuitemcheckbox', { name: 'Camille' })).toBeVisible()
    await expect(picker.getByRole('menuitemcheckbox', { name: 'Other' })).toHaveCount(0)
    await expect(picker.getByRole('menuitemcheckbox', { name: 'Revoked' })).toHaveCount(0)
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

  test('offers no member when the access check fails', async ({ page }) => {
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
      route.fulfill({ status: 503, json: { detail: 'Unavailable' } }),
    )
    await page.goto('/lists?listId=list-1')
    await page.getByRole('button', { name: 'Actions for Write the quote' }).click()
    await page.getByRole('menuitem', { name: 'Assign…' }).click()
    await page.getByRole('button', { name: 'Assigned to: Nobody' }).click()
    const picker = page.getByTestId('assignee-picker')
    await expect(picker.getByRole('alert')).toContainText('Could not check who can see this item')
    await expect(picker.getByRole('menuitemcheckbox', { name: 'Camille' })).toHaveCount(0)
  })
})
