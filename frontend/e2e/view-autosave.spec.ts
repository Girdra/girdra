import { expect, test } from '@playwright/test'
import { mockViews } from './support/views'

const LIST_VIEW = 'house:install:list-1:list'

test.describe('Vues : filtres, tris et enregistrement automatique @bureau', () => {
  test('groupe des conditions avec des parenthèses logiques et restaure l’arborescence', async ({
    page,
  }) => {
    const api = await mockViews(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Liste' }).waitFor()
    await page.getByRole('button', { name: 'Filtrer' }).click()

    const root = page.getByRole('group', { name: 'Filtres de la vue' })
    await root.getByRole('button', { name: 'Ajouter un groupe' }).click()
    let groups = page.getByRole('group', { name: 'Groupe de conditions niveau 1' })
    await groups.nth(0).getByRole('button', { name: 'Ajouter une condition' }).click()
    await groups.nth(0).getByRole('button', { name: 'Ajouter une condition' }).click()

    await page.getByRole('combobox', { name: 'Champ du filtre 1' }).click()
    await page.getByRole('option', { name: 'Statut', exact: true }).click()
    await page.getByRole('checkbox', { name: 'En cours', exact: true }).click()
    await page.getByRole('combobox', { name: 'Champ du filtre 2' }).click()
    await page.getByRole('option', { name: 'Date d’achèvement' }).click()
    await page.getByRole('combobox', { name: 'Opérateur du filtre 2' }).click()
    await page.getByRole('option', { name: 'il y a plus de jours que' }).click()
    await page.getByRole('spinbutton', { name: 'Valeur du filtre 2' }).fill('3')

    await root.getByRole('button', { name: 'Ajouter un groupe' }).last().click()
    groups = page.getByRole('group', { name: 'Groupe de conditions niveau 1' })
    await groups.nth(1).getByRole('button', { name: 'Ajouter une condition' }).click()
    await groups.nth(1).getByRole('button', { name: 'Ajouter une condition' }).click()

    await page.getByRole('combobox', { name: 'Champ du filtre 3' }).click()
    await page.getByRole('option', { name: 'Statut', exact: true }).click()
    await page
      .getByRole('group', { name: 'Valeurs du filtre 3' })
      .getByRole('checkbox', { name: 'À faire', exact: true })
      .click()
    await page.getByRole('combobox', { name: 'Champ du filtre 4' }).click()
    await page.getByRole('option', { name: 'Échéance' }).click()
    await page.getByRole('combobox', { name: 'Opérateur du filtre 4' }).click()
    await page.getByRole('option', { name: 'est vide' }).click()

    await page.getByRole('combobox', { name: 'Combiner les filtres', exact: true }).click()
    await page.getByRole('option', { name: 'Au moins une condition (OU)' }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('Peindre le salon')).toBeVisible()
    await expect(page.getByText('Rédiger le devis')).toBeVisible()
    await expect(page.getByText('Réparer la fuite')).toBeHidden()

    await page.getByRole('button', { name: 'Options d’enregistrement' }).click()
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
    await page.getByRole('tab', { name: 'Liste' }).waitFor()
    await page.getByRole('button', { name: 'Filtrer 4' }).click()
    await expect(page.getByRole('group', { name: 'Groupe de conditions niveau 1' })).toHaveCount(2)
    await expect(
      page.getByRole('combobox', { name: 'Combiner les filtres', exact: true }),
    ).toContainText('Au moins une condition (OU)')
  })

  test('combine une date d’achèvement et un statut en ET ou en OU', async ({ page }) => {
    const api = await mockViews(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Liste' }).waitFor()
    await page.getByRole('button', { name: 'Filtrer' }).click()
    await page.getByRole('button', { name: 'Ajouter un filtre' }).click()
    await page.getByRole('combobox', { name: 'Champ du filtre 1' }).click()
    await page.getByRole('option', { name: 'Date d’achèvement' }).click()
    await page.getByRole('combobox', { name: 'Opérateur du filtre 1' }).click()
    await page.getByRole('option', { name: 'il y a plus de jours que' }).click()
    await page.getByRole('spinbutton', { name: 'Valeur du filtre 1' }).fill('3')

    await page.getByRole('button', { name: 'Ajouter un filtre' }).click()
    await page.getByRole('combobox', { name: 'Champ du filtre 2' }).click()
    await page.getByRole('option', { name: 'Statut', exact: true }).click()
    await page.getByRole('checkbox', { name: 'En cours', exact: true }).click()
    await expect(page.getByRole('combobox', { name: 'Combiner les filtres' })).toContainText(
      'Toutes les conditions (ET)',
    )

    await page.keyboard.press('Escape')
    await expect(page.getByText('Peindre le salon')).toBeVisible()
    await expect(page.getByText('Rédiger le devis')).toBeHidden()
    await expect(page.getByText('Changer la chaudière')).toBeHidden()
    await expect(page.getByText('Acheter des ampoules')).toBeHidden()

    await page.getByRole('button', { name: 'Options d’enregistrement' }).click()
    await page.getByRole('switch').click()
    await page.keyboard.press('Escape')

    await page.getByRole('button', { name: 'Filtrer 2' }).click()
    await page.getByRole('combobox', { name: 'Combiner les filtres' }).click()
    await page.getByRole('option', { name: 'Au moins une condition (OU)' }).click()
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
    await expect(page.getByText('Rédiger le devis')).toBeVisible()
    await expect(page.getByText('Changer la chaudière')).toBeVisible()
    await expect(page.getByText('Acheter des ampoules')).toBeVisible()
    await expect(page.getByText('Réparer la fuite')).toBeHidden()

    await page.reload()
    await page.getByRole('tab', { name: 'Liste' }).waitFor()
    await page.getByRole('button', { name: 'Filtrer 2' }).click()
    await expect(page.getByRole('combobox', { name: 'Combiner les filtres' })).toContainText(
      'Au moins une condition (OU)',
    )
  })

  test('n’enregistre jamais avec une version périmée et garde un changement fait juste avant de changer d’onglet', async ({
    page,
  }) => {
    const api = await mockViews(page, { putDelay: 600 })
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Liste' }).waitFor()

    // Un filtre encore vide ne modifie pas la vue.
    await page.getByRole('button', { name: 'Filtrer' }).click()
    await page.getByRole('button', { name: 'Ajouter un filtre' }).click()
    await expect(page.getByText('Vue modifiée')).toHaveCount(0)
    // Composants du design system, aucun contrôle natif.
    await expect(page.locator('[role="dialog"] select')).toHaveCount(0)
    await page.getByRole('combobox', { name: 'Champ du filtre 1' }).click()
    await page.getByRole('option', { name: 'Priorité' }).click()
    await page.getByRole('checkbox', { name: 'Haute' }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('Vue modifiée')).toBeVisible()
    await expect(page.getByRole('tab', { name: /Liste.*\(modifiée\)/ })).toBeVisible()

    await page.getByRole('button', { name: 'Options d’enregistrement' }).click()
    await page.getByRole('switch').click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('Enregistrement…')).toBeVisible()
    // Changement pendant l'enregistrement en cours, puis changement d'onglet immédiat.
    await page.waitForTimeout(800)
    await page.getByRole('button', { name: /Grouper/ }).click()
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
      { field: 'field:f-prio', operator: 'in', values: ['Haute'] },
    ])

    await page.reload()
    await page.getByRole('tab', { name: 'Liste' }).click()
    await expect(page.getByRole('button', { name: 'Grouper : Type' })).toBeVisible()
    await page.getByRole('button', { name: 'Filtrer 1' }).click()
    await expect(page.getByRole('checkbox', { name: 'Haute' })).toBeChecked()
  })

  test('masque les éléments terminés et ne propose que les réglages utiles au Board', async ({
    page,
  }) => {
    await mockViews(page)
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Liste' }).waitFor()
    await expect(page.getByText('Changer la chaudière')).toBeVisible()
    await page.getByRole('button', { name: 'Personnaliser' }).click()
    await page.getByRole('checkbox', { name: /Masquer les éléments terminés/ }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('Changer la chaudière')).toBeHidden()
    await expect(page.getByText('Rédiger le devis')).toBeVisible()

    await page.getByRole('tab', { name: 'Board' }).click()
    await expect(page.getByRole('button', { name: /Grouper/ })).toHaveCount(0)
    await page.getByRole('button', { name: 'Personnaliser' }).click()
    await expect(page.getByText('Densité')).toHaveCount(0)
    await page.getByRole('checkbox', { name: 'Terminé', exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('region', { name: 'Colonne Terminé' })).toHaveCount(0)
    await expect(page.getByRole('region', { name: 'Colonne En cours' })).toBeVisible()
  })
})
