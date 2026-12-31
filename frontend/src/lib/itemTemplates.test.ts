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
  name: 'Site visit',
  itemType: 'task',
  description: 'To prepare',
  body: '',
  defaultStatus: 'in progress',
  fields: [
    { name: 'Priority', type: 'select', order: 2, options: ['High'] },
    { name: 'Budget', type: 'amount', order: 1, options: [] },
  ],
  relations: [],
  provenance: 'personal',
  version: 3,
  ...extra,
})
const field = (id: string, name: string, extra: Partial<OrganizationField> = {}) =>
  ({ id, listId: 'l1', name, type: 'text', version: 1, ...extra }) as OrganizationField

describe('item templates', () => {
  it('makes a template from an item with the definitions of the fields that are set', () => {
    const item = {
      id: 'i',
      listId: 'l1',
      type: 'Bug',
      title: ' Leak ',
      description: 'Under the sink',
      status: 'To do',
      fields: { f1: { type: 'text', text: 'x' } },
    } as unknown as OrganizationItem
    const input = templateFromItem(item, [field('f1', 'Lieu'), field('f2', 'Other')])
    expect(input).toMatchObject({ name: 'Leak', itemType: 'Bug', defaultStatus: 'To do' })
    expect(input.fields).toEqual([{ name: 'Lieu', type: 'text', order: 0, options: [] }])
  })

  it('duplicates by keeping the content and changing the name', () => {
    expect(duplicateOf(template())).toMatchObject({
      name: 'Site visit (copy)',
      itemType: 'task',
      defaultStatus: 'in progress',
    })
  })

  it('applies the status of the template only when the list has it, whatever the case', () => {
    const known = previewTemplate(template(), ['To do', 'In progress'], [])
    expect(known.status).toBe('In progress')
    const unknown = previewTemplate(template({ defaultStatus: 'Blocked' }), ['To do'], [])
    expect(unknown.status).toBeUndefined()
    expect(unknown.statusIgnored).toBe('Blocked')
  })

  it('tells which fields of the template already exist in the list, in the order of the template', () => {
    const preview = previewTemplate(template(), [], [field('f1', 'priority')])
    expect(preview.fields).toEqual([
      { name: 'Budget', present: false },
      { name: 'Priority', present: true },
    ])
  })

  it('offers no archived template and no arbitrary order', () => {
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
