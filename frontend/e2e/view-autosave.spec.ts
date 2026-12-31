import { expect, test } from '@playwright/test'
import { mockViews } from './support/views'

const LIST_VIEW = 'house:install:list-1:list'

test.describe('Views: filters, sorts and automatic saving @desktop', () => {
  test('groups conditions with logical parentheses and restores the tree', async ({ page }) => {
    const api = await mockViews(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'List' }).waitFor()
    await page.getByRole('button', { name: 'Filter' }).click()

    const root = page.getByRole('group', { name: 'View filters' })
    await root.getByRole('button', { name: 'Add a group' }).click()
    let groups = page.getByRole('group', { name: 'Condition group, level 1' })
    await groups.nth(0).getByRole('button', { name: 'Add a condition' }).click()
    await groups.nth(0).getByRole('button', { name: 'Add a condition' }).click()

    await page.getByRole('combobox', { name: 'Field of filter 1' }).click()
    await page.getByRole('option', { name: 'Status', exact: true }).click()
    await page.getByRole('checkbox', { name: 'In progress', exact: true }).click()
    await page.getByRole('combobox', { name: 'Field of filter 2' }).click()
    await page.getByRole('option', { name: 'Completion date' }).click()
    await page.getByRole('combobox', { name: 'Operator of filter 2' }).click()
    await page.getByRole('option', { name: 'more days ago than' }).click()
    await page.getByRole('spinbutton', { name: 'Value of filter 2' }).fill('3')

    await root.getByRole('button', { name: 'Add a group' }).last().click()
    groups = page.getByRole('group', { name: 'Condition group, level 1' })
    await groups.nth(1).getByRole('button', { name: 'Add a condition' }).click()
    await groups.nth(1).getByRole('button', { name: 'Add a condition' }).click()

    await page.getByRole('combobox', { name: 'Field of filter 3' }).click()
    await page.getByRole('option', { name: 'Status', exact: true }).click()
    await page
      .getByRole('group', { name: 'Values of filter 3' })
      .getByRole('checkbox', { name: 'To do', exact: true })
      .click()
    await page.getByRole('combobox', { name: 'Field of filter 4' }).click()
    await page.getByRole('option', { name: 'Due date' }).click()
    await page.getByRole('combobox', { name: 'Operator of filter 4' }).click()
    await page.getByRole('option', { name: 'is empty' }).click()

    await page.getByRole('combobox', { name: 'Combine the filters', exact: true }).click()
    await page.getByRole('option', { name: 'At least one condition (OR)' }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('Paint the living room')).toBeVisible()
    await expect(page.getByText('Write the quote')).toBeVisible()
    await expect(page.getByText('Fix the leak')).toBeHidden()

    await page.getByRole('button', { name: 'Save options' }).click()
    await page.getByRole('switch').click()
    await page.keyboard.press('Escape')
    await expect
      .poll(
        () =>
          (
            api.views().find((view) => view.id === LIST_VIEW)?.configuration as
              | { filterExpression?: { logic?: string; groups?: unknown[]; filters?: unknown[] } }
              | undefined
          )?.filterExpression?.logic,
      )
      .toBe('or')

    await page.reload()
    await page.getByRole('tab', { name: 'List' }).waitFor()
    await page.getByRole('button', { name: 'Filter 4' }).click()
    await expect(page.getByRole('group', { name: 'Condition group, level 1' })).toHaveCount(2)
    await expect(
      page.getByRole('combobox', { name: 'Combine the filters', exact: true }),
    ).toContainText('At least one condition (OR)')
  })

  test('combines a completion date and a status with AND or OR', async ({ page }) => {
    const api = await mockViews(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'List' }).waitFor()
    await page.getByRole('button', { name: 'Filter' }).click()
    await page.getByRole('button', { name: 'Add a filter' }).click()
    await page.getByRole('combobox', { name: 'Field of filter 1' }).click()
    await page.getByRole('option', { name: 'Completion date' }).click()
    await page.getByRole('combobox', { name: 'Operator of filter 1' }).click()
    await page.getByRole('option', { name: 'more days ago than' }).click()
    await page.getByRole('spinbutton', { name: 'Value of filter 1' }).fill('3')

    await page.getByRole('button', { name: 'Add a filter' }).click()
    await page.getByRole('combobox', { name: 'Field of filter 2' }).click()
    await page.getByRole('option', { name: 'Status', exact: true }).click()
    await page.getByRole('checkbox', { name: 'In progress', exact: true }).click()
    await expect(page.getByRole('combobox', { name: 'Combine the filters' })).toContainText(
      'All conditions (AND)',
    )

    await page.keyboard.press('Escape')
    await expect(page.getByText('Paint the living room')).toBeVisible()
    await expect(page.getByText('Write the quote')).toBeHidden()
    await expect(page.getByText('Replace the boiler')).toBeHidden()
    await expect(page.getByText('Buy light bulbs')).toBeHidden()

    await page.getByRole('button', { name: 'Save options' }).click()
    await page.getByRole('switch').click()
    await page.keyboard.press('Escape')

    await page.getByRole('button', { name: 'Filter 2' }).click()
    await page.getByRole('combobox', { name: 'Combine the filters' }).click()
    await page.getByRole('option', { name: 'At least one condition (OR)' }).click()
    await page.keyboard.press('Escape')
    await expect
      .poll(
        () =>
          (
            api.views().find((view) => view.id === LIST_VIEW)?.configuration as
              { filterLogic?: string } | undefined
          )?.filterLogic,
      )
      .toBe('or')
    await expect(page.getByText('Write the quote')).toBeVisible()
    await expect(page.getByText('Replace the boiler')).toBeVisible()
    await expect(page.getByText('Buy light bulbs')).toBeVisible()
    await expect(page.getByText('Fix the leak')).toBeHidden()

    await page.reload()
    await page.getByRole('tab', { name: 'List' }).waitFor()
    await page.getByRole('button', { name: 'Filter 2' }).click()
    await expect(page.getByRole('combobox', { name: 'Combine the filters' })).toContainText(
      'At least one condition (OR)',
    )
  })

  test('never saves with an outdated version and keeps a change made just before changing tabs', async ({
    page,
  }) => {
    const api = await mockViews(page, { putDelay: 600 })
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'List' }).waitFor()

    // A filter that is still empty does not change the view.
    await page.getByRole('button', { name: 'Filter' }).click()
    await page.getByRole('button', { name: 'Add a filter' }).click()
    await expect(page.getByText('View changed')).toHaveCount(0)
    // Design system components, no native control.
    await expect(page.locator('[role="dialog"] select')).toHaveCount(0)
    await page.getByRole('combobox', { name: 'Field of filter 1' }).click()
    await page.getByRole('option', { name: 'Priority' }).click()
    await page.getByRole('checkbox', { name: 'High' }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('View changed')).toBeVisible()
    await expect(page.getByRole('tab', { name: /List.*\(changed\)/ })).toBeVisible()

    await page.getByRole('button', { name: 'Save options' }).click()
    await page.getByRole('switch').click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('Saving…')).toBeVisible()
    // Change while a save is running, then immediate tab change.
    await page.waitForTimeout(800)
    await page.getByRole('button', { name: /Group/ }).click()
    await page.getByRole('radio', { name: 'Type' }).click()
    await page.keyboard.press('Escape')
    await page.getByRole('tab', { name: 'Board' }).click()

    await expect
      .poll(
        () => (api.views().find((view) => view.id === LIST_VIEW) as { groupBy?: string })?.groupBy,
      )
      .toBe('type')
    expect(api.conflicts()).toBe(0)
    const saved = api.views().find((view) => view.id === LIST_VIEW) as {
      configuration: { filters: unknown[] }
    }
    expect(saved.configuration.filters).toEqual([
      { field: 'field:f-prio', operator: 'in', values: ['High'] },
    ])

    await page.reload()
    await page.getByRole('tab', { name: 'List' }).click()
    await expect(page.getByRole('button', { name: 'Group: Type' })).toBeVisible()
    await page.getByRole('button', { name: 'Filter 1' }).click()
    await expect(page.getByRole('checkbox', { name: 'High' })).toBeChecked()
  })

  test('hides the completed items and only offers the settings that are useful to the Board', async ({
    page,
  }) => {
    await mockViews(page)
    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'List' }).waitFor()
    await expect(page.getByText('Replace the boiler')).toBeVisible()
    await page.getByRole('button', { name: 'Customize' }).click()
    await page.getByRole('checkbox', { name: /Hide done or closed items/ }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('Replace the boiler')).toBeHidden()
    await expect(page.getByText('Write the quote')).toBeVisible()

    await page.getByRole('tab', { name: 'Board' }).click()
    await expect(page.getByRole('button', { name: /Group/ })).toHaveCount(0)
    await page.getByRole('button', { name: 'Customize' }).click()
    await expect(page.getByText('Density')).toHaveCount(0)
    await page.getByRole('checkbox', { name: 'Done', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('region', { name: 'Column Done' })).toHaveCount(0)
    await expect(page.getByRole('region', { name: 'Column In progress' })).toBeVisible()
  })
})
