import { describe, expect, it } from 'vitest'
import type { OrganizationField, OrganizationItem } from '@/lib/api'
import { buildViewCsv, exportFilename } from './viewCsv'

const fields: OrganizationField[] = [
  { id: 'price', name: 'Prix', type: 'amount' } as OrganizationField,
  { id: 'note', name: 'Note', type: 'text' } as OrganizationField,
]
const item = {
  id: 'item-1',
  listId: 'list-1',
  type: 'task',
  title: 'Tâche; "importante"',
  description: 'ne doit pas être exportée',
  status: 'En cours',
  dueAt: '2026-12-24T23:30:00-02:00',
  order: 1,
  version: 1,
  fields: {
    price: { type: 'amount', amount: 12345 },
    note: { type: 'text', text: '=HYPERLINK("https://example.com")' },
  },
  source: { available: true, amountCents: 500 },
} as OrganizationItem

describe('export CSV des vues', () => {
  it('exporte seulement les colonnes et items passés, avec montants/date lisibles en français', () => {
    const csv = buildViewCsv(
      [item],
      ['title', 'status', 'dueAt', 'amount', 'field:price'],
      (column) =>
        ({ title: 'Titre', status: 'Statut', dueAt: 'Échéance', amount: 'Total' })[column] ??
        'Prix',
      fields,
    )

    expect(csv).toContain('\uFEFF"Titre";"Statut";"Échéance";"Total";"Prix"\r\n')
    expect(csv).toContain('"Tâche; ""importante"""')
    expect(csv).toContain('"25/12/2026"')
    expect(csv).toContain('"5,00 €";"123,45 €"')
    expect(csv).not.toContain('description')
    expect(csv).not.toContain('Note')
  })

  it('protège les cellules susceptibles d’être interprétées comme des formules', () => {
    const csv = buildViewCsv([item], ['field:note'], () => 'Note', fields)
    expect(csv).toContain(`"'=HYPERLINK(""https://example.com"")"`)

    const minusFormula = {
      ...item,
      fields: { ...item.fields, note: { type: 'text', text: '-SUM(A1:A2)' } },
    } as OrganizationItem
    const protectedMinus = buildViewCsv([minusFormula], ['field:note'], () => 'Note', fields)
    expect(protectedMinus).toContain(`"'-SUM(A1:A2)"`)
  })

  it('préserve les montants négatifs numériques sans désactiver la protection du texte', () => {
    const negative = {
      ...item,
      fields: { ...item.fields, price: { type: 'amount', amount: -30000 } },
      source: { available: true, amountCents: -30000 },
    } as OrganizationItem
    const csv = buildViewCsv([negative], ['amount', 'field:price'], () => 'Montant', fields)

    expect(csv).toContain('"-300,00 €";"-300,00 €"')
    expect(csv).not.toContain(`"'-300,00 €"`)
  })

  it('crée un nom de fichier prévisible sans caractères de chemin', () => {
    expect(exportFilename('Étage / travaux', 'Vue — à faire')).toBe('etage-travaux-vue-a-faire.csv')
  })
})
