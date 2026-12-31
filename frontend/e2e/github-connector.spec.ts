import { expect, test, type Page } from '@playwright/test'
import { selectDropdown } from './support/dropdown'
import { manyRepositories, mockGitHub, sampleRepositories } from './support/github'
import { mockApp } from './support/lists'

const PATH = '/apps/github/connecteur'
const horizontalOverflow = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)

test.describe('connecteur GitHub', () => {
  test('montre l’état, la liste et les automatismes de chaque dépôt', async ({ page }) => {
    await mockApp(page)
    await mockGitHub(page)
    await page.goto(PATH)

    const repositories = page.getByRole('list', { name: 'Dépôts connectés' })
    await expect(repositories.getByRole('heading', { level: 4 })).toHaveText([
      'acme/mobile',
      'acme/docs',
      'acme/api',
      'acme/website',
      'acme/sandbox',
    ])
    await expect(repositories.locator('[data-health="error"]')).toContainText(
      'un workflow sélectionné n’est plus disponible',
    )
    await expect(repositories.locator('[data-health="quiet"]')).toContainText('acme/docs')
    await expect(repositories.locator('[data-health="unlinked"]')).toContainText('acme/sandbox')
    await expect(
      page.getByRole('list', { name: 'Automatismes de acme/api' }).getByRole('listitem').last(),
    ).toHaveText(
      'Quand « CI » et « Mise en production » réussissent sur la branche « main », les cartes citées par les pull requests fusionnées passent de « En cours » ou « À tester » à « Terminé ».',
    )
    expect(await horizontalOverflow(page)).toBe(0)
  })

  test('retrouve un dépôt parmi soixante', async ({ page }) => {
    await mockApp(page)
    await mockGitHub(page, { repositories: manyRepositories(60) })
    await page.goto(PATH)

    const names = page.getByRole('list', { name: 'Dépôts connectés' }).getByRole('heading')
    await expect(names).toHaveCount(60)
    // Une longue liste reste repliée : une ligne par dépôt.
    await expect(page.getByRole('list', { name: /^Automatismes de/ })).toHaveCount(0)
    await page.getByRole('button', { name: 'Sans liste 5' }).click()
    await expect(names).toHaveCount(5)
    await page.getByRole('button', { name: 'Tous 60' }).click()
    await page
      .getByRole('searchbox', { name: 'Rechercher un dépôt ou une liste' })
      .fill('service-37')
    await expect(names).toHaveText(['acme/service-37'])
    await page.getByRole('button', { name: '3 automatismes de acme/service-37' }).click()
    await expect(page.getByRole('list', { name: 'Automatismes de acme/service-37' })).toBeVisible()
    expect(await horizontalOverflow(page)).toBe(0)
  })

  test('relie un dépôt au clavier sans toucher aux autres', async ({ page }) => {
    await mockApp(page)
    const writes = await mockGitHub(page)
    await page.goto(PATH)

    const link = page.getByRole('button', { name: 'Relier acme/sandbox' })
    await link.focus()
    await page.keyboard.press('Enter')
    const panel = page.getByRole('dialog', { name: 'acme/sandbox' })
    await expect(
      panel.getByRole('combobox', { name: 'Liste Girdra pour acme/sandbox' }),
    ).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'Aucune liste' })).toBeFocused()
    await page.keyboard.press('End')
    await expect(page.getByRole('option', { name: 'Site public' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(panel.getByRole('combobox', { name: /issue est fermée/ })).toHaveText('Terminé')

    const save = panel.getByRole('button', { name: 'Enregistrer' })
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
    const edit = page.getByRole('button', { name: 'Modifier acme/sandbox' })
    await expect(edit).toBeFocused()

    // Échap ferme le panneau sans rien enregistrer.
    await page.keyboard.press('Enter')
    await expect(panel).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(panel).toBeHidden()
    expect(writes).toHaveLength(1)
  })

  test('corrige puis supprime une règle depuis le dépôt', async ({ page }) => {
    await mockApp(page)
    const writes = await mockGitHub(page)
    await page.goto(PATH)

    await page.getByRole('button', { name: 'Modifier acme/mobile' }).click()
    const panel = page.getByRole('dialog', { name: 'acme/mobile' })
    await panel.getByRole('checkbox', { name: 'Workflow supprimé (n° 99)' }).click()
    await panel.getByRole('checkbox', { name: 'CI', exact: true }).click()
    await selectDropdown(
      panel.getByRole('combobox', { name: 'Statut cible de la règle 1 pour acme/mobile' }),
      'done',
    )
    await panel.getByRole('button', { name: 'Enregistrer' }).click()
    await expect(panel).toBeHidden()
    await expect(page.getByRole('list', { name: 'Automatismes de acme/mobile' })).toContainText(
      'Quand « CI » réussit sur la branche « main »',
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

    await page.getByRole('button', { name: 'Modifier acme/mobile' }).click()
    await panel.getByRole('button', { name: 'Supprimer la règle 1 pour acme/mobile' }).click()
    await panel.getByRole('button', { name: 'Enregistrer' }).click()
    await expect(page.getByRole('list', { name: 'Automatismes de acme/mobile' })).toContainText(
      'Quand une pull request contenant « Closes »',
    )
  })

  test('met une règle en pause puis la reprend sans perdre ses réglages', async ({ page }) => {
    await mockApp(page)
    const writes = await mockGitHub(page)
    await page.goto(PATH)
    const rule = {
      workflowIds: [10, 11],
      branch: 'main',
      sourceStatusIds: ['doing', 'testing'],
      targetStatusId: 'done',
    }
    const edit = page.getByRole('button', { name: 'Modifier acme/api' })
    const panel = page.getByRole('dialog', { name: 'acme/api' })
    const automations = page.getByRole('list', { name: 'Automatismes de acme/api' })

    await edit.click()
    await panel.getByRole('button', { name: 'Mettre en pause la règle 1 pour acme/api' }).click()
    await expect(panel).toContainText('Cette règle ne déplace plus aucune carte.')
    await panel.getByRole('button', { name: 'Enregistrer' }).click()
    await expect(panel).toBeHidden()
    expect(writes.at(-1)?.body.workflowRules).toEqual({ 'acme/api': [{ ...rule, paused: true }] })
    await expect(automations.getByRole('listitem').last()).toContainText('En pause : Quand « CI »')
    await expect(
      page.getByRole('button', { name: '3 automatismes, 1 en pause de acme/api' }),
    ).toBeVisible()
    expect(await horizontalOverflow(page)).toBe(0)

    await edit.click()
    await panel.getByRole('button', { name: 'Reprendre la règle 1 pour acme/api' }).click()
    await panel.getByRole('button', { name: 'Enregistrer' }).click()
    await expect(panel).toBeHidden()
    expect(writes.at(-1)?.body.workflowRules).toEqual({ 'acme/api': [rule] })
    await expect(automations).not.toContainText('En pause')
  })

  test('explique une première utilisation et une lecture en échec', async ({ page }) => {
    await mockApp(page)
    await mockGitHub(page, { repositories: sampleRepositories(), failures: [422] })
    await page.goto(PATH)
    await expect(page.getByRole('alert')).toContainText('L’autorisation GitHub a expiré.')
    await page.getByRole('button', { name: 'Réessayer' }).click()
    await expect(page.getByRole('heading', { name: 'acme/api' })).toBeVisible()

    await mockGitHub(page, { connectors: [] })
    await page.reload()
    await page.getByRole('button', { name: 'Configurer GitHub' }).click()
    await expect(
      page.getByRole('button', { name: 'Créer une App GitHub automatiquement' }),
    ).toBeVisible()
  })
})
