import { describe, expect, it } from 'vitest'
import type { ItemTemplate, OrganizationField, OrganizationItem } from '@/lib/api'
import {
  duplicateOf,
  isPersonalTemplate,
  previewTemplate,
  templateFromItem,
  usableTemplates,
} from './itemTemplates'

const template = (extra: Partial<ItemTemplate> = {}): ItemTemplate => ({
  id: 't1',
  name: 'Visite de chantier',
  itemType: 'task',
  description: 'À préparer',
  body: '',
  defaultStatus: 'en cours',
  fields: [
    { name: 'Priorité', type: 'select', order: 2, options: ['Haute'] },
    { name: 'Budget', type: 'amount', order: 1, options: [] },
  ],
  relations: [],
  provenance: 'personal',
  version: 3,
  ...extra,
})
const field = (id: string, name: string, extra: Partial<OrganizationField> = {}) =>
  ({ id, listId: 'l1', name, type: 'text', version: 1, ...extra }) as OrganizationField

describe('modèles d’items', () => {
  it('tire un modèle d’un item avec les définitions des champs renseignés', () => {
    const item = {
      id: 'i',
      listId: 'l1',
      type: 'Bug',
      title: ' Fuite ',
      description: 'Sous l’évier',
      status: 'À faire',
      fields: { f1: { type: 'text', text: 'x' } },
    } as unknown as OrganizationItem
    const input = templateFromItem(item, [field('f1', 'Lieu'), field('f2', 'Autre')])
    expect(input).toMatchObject({ name: 'Fuite', itemType: 'Bug', defaultStatus: 'À faire' })
    expect(input.fields).toEqual([{ name: 'Lieu', type: 'text', order: 0, options: [] }])
  })

  it('duplique en gardant le contenu et en distinguant le nom', () => {
    expect(duplicateOf(template())).toMatchObject({
      name: 'Visite de chantier (copie)',
      itemType: 'task',
      defaultStatus: 'en cours',
    })
  })

  it('n’applique le statut du modèle que si la liste le connaît, sans tenir compte de la casse', () => {
    const known = previewTemplate(template(), ['À faire', 'En cours'], [])
    expect(known.status).toBe('En cours')
    const unknown = previewTemplate(template({ defaultStatus: 'Bloqué' }), ['À faire'], [])
    expect(unknown.status).toBeUndefined()
    expect(unknown.statusIgnored).toBe('Bloqué')
  })

  it('dit quels champs du modèle existent déjà dans la liste, dans l’ordre du modèle', () => {
    const preview = previewTemplate(template(), [], [field('f1', 'priorité')])
    expect(preview.fields).toEqual([
      { name: 'Budget', present: false },
      { name: 'Priorité', present: true },
    ])
  })

  it('ne propose ni modèle archivé ni ordre arbitraire', () => {
    const list = usableTemplates([
      template({ id: 'b', name: 'B' }),
      template({ id: 'x', name: 'X', archivedAt: '2026-01-01' }),
      template({ id: 'a', name: 'A' }),
    ])
    expect(list.map((entry) => entry.id)).toEqual(['a', 'b'])
    expect(isPersonalTemplate(template({ provenance: '' }))).toBe(true)
    expect(isPersonalTemplate(template({ provenance: 'catalogue' }))).toBe(false)
  })
})
