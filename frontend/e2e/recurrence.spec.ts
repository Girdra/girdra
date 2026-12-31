import { expect, test } from '@playwright/test'
import { baseItem, mockApp, type Item } from './support/lists'

const item: Item = {
  ...baseItem,
  id: 'a',
  title: 'Read the meters',
  status: 'To do',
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
  await page.goto('/lists?listId=list-1')
  await page.locator('[data-dnd-id="a"]').click({ position: { x: 4, y: 4 } })
  return page.getByRole('dialog', { name: 'Item details' })
}

test.describe('recurrence', () => {
  test('enables a recurrence with an explicit choice and due dates computed by the server', async ({
    page,
  }) => {
    const requests = await mockApp(page, [{ ...item }], [], [], [], [])
    const panel = await openPanel(page)
    const section = panel.getByRole('region', { name: 'Recurrence' })
    await expect(section).toContainText('does not repeat')
    await section.getByRole('button', { name: 'Repeat' }).click()

    const editor = page.getByRole('dialog', { name: 'Repeat this item' })
    await editor.getByRole('button', { name: 'Working days' }).click()
    const submit = editor.getByRole('button', { name: 'Turn on the recurrence' })
    // as long as the mode is not chosen, saving stays closed
    await expect(submit).toBeDisabled()
    await expect(editor).toContainText('Reuse the item')
    await expect(editor).toContainText('Create a new item')
    await expect(editor.getByRole('region', { name: 'Next due dates' })).toContainText(
      'November 9, 2026',
    )
    await editor.getByLabel('Create a new item').check()
    await editor.getByRole('combobox', { name: 'Trigger status' }).click()
    await page.getByRole('option', { name: 'When moved to “In progress”' }).click()
    await expect(submit).toBeEnabled()
    await submit.click()

    await expect(editor).toBeHidden()
    await expect(section).toContainText('Active')
    await expect(section).toContainText('Create a new item')
    expect(
      requests.some(
        (r) =>
          r.method === 'POST' &&
          r.path === '/api/v1/recurrence-rules' &&
          r.body?.strategy === 'new_task' &&
          r.body?.triggerStatus === 'In progress' &&
          r.body?.listId === 'list-1' &&
          r.body?.timezone === 'UTC' &&
          r.body?.frequency === 'weekly' &&
          JSON.stringify(r.body?.weekdays) === '[1,2,3,4,5]',
      ),
    ).toBe(true)
  })

  test('pauses, resumes then stops an existing recurrence', async ({ page }) => {
    const requests = await mockApp(page, [{ ...item }], [], [], [], [{ ...rule }])
    const panel = await openPanel(page)
    const section = panel.getByRole('region', { name: 'Recurrence' })
    await expect(section).toContainText('Every 2 weeks, on Monday and Thursday')
    await expect(section.getByRole('list', { name: 'Next due dates' })).toBeVisible()

    await section.getByRole('button', { name: 'Pause' }).click()
    await expect(section).toContainText('Paused')
    await expect(section).toContainText('no due date is created')
    await section.getByRole('button', { name: 'Resume' }).click()
    await expect(section).toContainText('Active')

    await section.getByRole('button', { name: 'Stop the recurrence' }).click()
    await expect(section).toContainText('does not repeat')
    expect(
      requests
        .filter((r) => /\/(pause|resume|archive)$/.test(r.path))
        .map((r) => r.path.split('/').pop()),
    ).toEqual(['pause', 'resume', 'archive'])
  })
})
