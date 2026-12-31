import { expect, test, type Page } from '@playwright/test'
import { selectDropdown } from './support/dropdown'
import { manyRepositories, mockGitHub, sampleRepositories } from './support/github'
import { mockApp } from './support/lists'

const PATH = '/apps/github/connector'
const horizontalOverflow = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)

test.describe('GitHub connector', () => {
  test('shows the state, the list and the automations of each repository', async ({ page }) => {
    await mockApp(page)
    await mockGitHub(page)
    await page.goto(PATH)

    const repositories = page.getByRole('list', { name: 'Connected repositories' })
    await expect(repositories.getByRole('heading', { level: 4 })).toHaveText([
      'acme/mobile',
      'acme/docs',
      'acme/api',
      'acme/website',
      'acme/sandbox',
    ])
    await expect(repositories.locator('[data-health="error"]')).toContainText(
      'a selected workflow is no longer available',
    )
    await expect(repositories.locator('[data-health="quiet"]')).toContainText('acme/docs')
    await expect(repositories.locator('[data-health="unlinked"]')).toContainText('acme/sandbox')
    await expect(
      page.getByRole('list', { name: 'Automations of acme/api' }).getByRole('listitem').last(),
    ).toHaveText(
      'When “CI” and “Production release” succeed on the branch “main”, the items mentioned by the merged pull requests move from “In progress” or “To test” to “Done”.',
    )
    expect(await horizontalOverflow(page)).toBe(0)
  })

  test('finds a repository among sixty', async ({ page }) => {
    await mockApp(page)
    await mockGitHub(page, { repositories: manyRepositories(60) })
    await page.goto(PATH)

    const names = page.getByRole('list', { name: 'Connected repositories' }).getByRole('heading')
    await expect(names).toHaveCount(60)
    // A long list stays folded: one row per repository.
    await expect(page.getByRole('list', { name: /^Automations of/ })).toHaveCount(0)
    await page.getByRole('button', { name: 'No list 5' }).click()
    await expect(names).toHaveCount(5)
    await page.getByRole('button', { name: 'All 60' }).click()
    await page
      .getByRole('searchbox', { name: 'Search for a repository or a list' })
      .fill('service-37')
    await expect(names).toHaveText(['acme/service-37'])
    await page.getByRole('button', { name: '3 automations of acme/service-37' }).click()
    await expect(page.getByRole('list', { name: 'Automations of acme/service-37' })).toBeVisible()
    expect(await horizontalOverflow(page)).toBe(0)
  })

  test('links a repository with the keyboard without changing the others', async ({ page }) => {
    await mockApp(page)
    const writes = await mockGitHub(page)
    await page.goto(PATH)

    const link = page.getByRole('button', { name: 'Link acme/sandbox' })
    await link.focus()
    await page.keyboard.press('Enter')
    const panel = page.getByRole('dialog', { name: 'acme/sandbox' })
    await expect(
      panel.getByRole('combobox', { name: 'Girdra list for acme/sandbox' }),
    ).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'No list' })).toBeFocused()
    await page.keyboard.press('End')
    await expect(page.getByRole('option', { name: 'Site public' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(panel.getByRole('combobox', { name: /issue is closed/ })).toHaveText('Done')

    const save = panel.getByRole('button', { name: 'Save' })
    await save.focus()
    await page.keyboard.press('Enter')
    await expect(panel).toBeHidden()
    expect(writes).toEqual([
      {
        method: 'PUT',
        path: '/github-1/github/list-mappings',
        body: {
          version: 3,
          repository: 'acme/sandbox',
          mappings: { 'acme/sandbox': 'web' },
          statusMappings: { 'acme/sandbox': { open: 'todo', closed: 'done' } },
          workflowRules: { 'acme/sandbox': [] },
        },
      },
    ])
    const edit = page.getByRole('button', { name: 'Edit acme/sandbox' })
    await expect(edit).toBeFocused()

    // Escape closes the panel without saving anything.
    await page.keyboard.press('Enter')
    await expect(panel).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(panel).toBeHidden()
    expect(writes).toHaveLength(1)
  })

  test('corrects then deletes a rule from the repository', async ({ page }) => {
    await mockApp(page)
    const writes = await mockGitHub(page)
    await page.goto(PATH)

    await page.getByRole('button', { name: 'Edit acme/mobile' }).click()
    const panel = page.getByRole('dialog', { name: 'acme/mobile' })
    await panel.getByRole('checkbox', { name: 'Deleted workflow (no. 99)' }).click()
    await panel.getByRole('checkbox', { name: 'CI', exact: true }).click()
    await selectDropdown(
      panel.getByRole('combobox', { name: 'Target status of rule 1 for acme/mobile' }),
      'done',
    )
    await panel.getByRole('button', { name: 'Save' }).click()
    await expect(panel).toBeHidden()
    await expect(page.getByRole('list', { name: 'Automations of acme/mobile' })).toContainText(
      'When “CI” succeeds on the branch “main”',
    )
    expect(writes.at(-1)?.body.workflowRules).toEqual({
      'acme/mobile': [
        {
          workflowIds: [10],
          branch: 'main',
          sourceStatusIds: ['doing', 'testing'],
          targetStatusId: 'done',
        },
      ],
    })

    await page.getByRole('button', { name: 'Edit acme/mobile' }).click()
    await panel.getByRole('button', { name: 'Delete rule 1 for acme/mobile' }).click()
    await panel.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByRole('list', { name: 'Automations of acme/mobile' })).toContainText(
      'When a pull request that contains “Closes”',
    )
  })

  test('pauses a rule, then resumes it without losing its settings', async ({ page }) => {
    await mockApp(page)
    const writes = await mockGitHub(page)
    await page.goto(PATH)
    const rule = {
      workflowIds: [10, 11],
      branch: 'main',
      sourceStatusIds: ['doing', 'testing'],
      targetStatusId: 'done',
    }
    const edit = page.getByRole('button', { name: 'Edit acme/api' })
    const panel = page.getByRole('dialog', { name: 'acme/api' })
    const automations = page.getByRole('list', { name: 'Automations of acme/api' })

    await edit.click()
    await panel.getByRole('button', { name: 'Pause rule 1 for acme/api' }).click()
    await expect(panel).toContainText('This rule no longer moves any item.')
    await panel.getByRole('button', { name: 'Save' }).click()
    await expect(panel).toBeHidden()
    expect(writes.at(-1)?.body.workflowRules).toEqual({ 'acme/api': [{ ...rule, paused: true }] })
    await expect(automations.getByRole('listitem').last()).toContainText('Paused: When “CI”')
    await expect(
      page.getByRole('button', { name: '3 automations, 1 paused of acme/api' }),
    ).toBeVisible()
    expect(await horizontalOverflow(page)).toBe(0)

    await edit.click()
    await panel.getByRole('button', { name: 'Resume rule 1 for acme/api' }).click()
    await panel.getByRole('button', { name: 'Save' }).click()
    await expect(panel).toBeHidden()
    expect(writes.at(-1)?.body.workflowRules).toEqual({ 'acme/api': [rule] })
    await expect(automations).not.toContainText('Paused')
  })

  test('explains a first use and a failed read', async ({ page }) => {
    await mockApp(page)
    await mockGitHub(page, { repositories: sampleRepositories(), failures: [422] })
    await page.goto(PATH)
    await expect(page.getByRole('alert')).toContainText('The GitHub authorization has expired.')
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('heading', { name: 'acme/api' })).toBeVisible()

    await mockGitHub(page, { connectors: [] })
    await page.reload()
    await page.getByRole('button', { name: 'Set up GitHub' }).click()
    await expect(
      page.getByRole('button', { name: 'Create a GitHub App automatically' }),
    ).toBeVisible()
  })
})
