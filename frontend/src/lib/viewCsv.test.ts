import { describe, expect, it } from 'vitest'
import type { OrganizationField, OrganizationItem } from '@/lib/api'
import { buildViewCsv, exportFilename } from './viewCsv'

const fields: OrganizationField[] = [
  { id: 'price', name: 'Price', type: 'amount' } as OrganizationField,
  { id: 'note', name: 'Note', type: 'text' } as OrganizationField,
]
const item = {
  id: 'item-1',
  listId: 'list-1',
  type: 'task',
  title: 'Task; "important"',
  description: 'must not be exported',
  status: 'In progress',
  dueAt: '2026-12-24T23:30:00-02:00',
  order: 1,
  version: 1,
  fields: {
    price: { type: 'amount', amount: 12345 },
    note: { type: 'text', text: '=HYPERLINK("https://example.com")' },
  },
  source: { available: true, amountCents: 500 },
} as OrganizationItem

describe('CSV export of the views', () => {
  it('only exports the given columns and items, with readable amounts and dates', () => {
    const csv = buildViewCsv(
      [item],
      ['title', 'status', 'dueAt', 'amount', 'field:price'],
      (column) =>
        ({ title: 'Title', status: 'Status', dueAt: 'Due date', amount: 'Total' })[column] ??
        'Price',
      fields,
    )

    expect(csv).toContain('﻿"Title";"Status";"Due date";"Total";"Price"\r\n')
    expect(csv).toContain('"Task; ""important"""')
    expect(csv).toContain('"12/25/2026"')
    expect(csv).toContain('"€5.00";"€123.45"')
    expect(csv).not.toContain('description')
    expect(csv).not.toContain('Note')
  })

  it('protects the cells that could be read as formulas', () => {
    const csv = buildViewCsv([item], ['field:note'], () => 'Note', fields)
    expect(csv).toContain(`"'=HYPERLINK(""https://example.com"")"`)

    const minusFormula = {
      ...item,
      fields: { ...item.fields, note: { type: 'text', text: '-SUM(A1:A2)' } },
    } as OrganizationItem
    const protectedMinus = buildViewCsv([minusFormula], ['field:note'], () => 'Note', fields)
    expect(protectedMinus).toContain(`"'-SUM(A1:A2)"`)
  })

  it('keeps the negative numeric amounts without disabling the protection of the text', () => {
    const negative = {
      ...item,
      fields: { ...item.fields, price: { type: 'amount', amount: -30000 } },
      source: { available: true, amountCents: -30000 },
    } as OrganizationItem
    const csv = buildViewCsv([negative], ['amount', 'field:price'], () => 'Amount', fields)

    expect(csv).toContain('"-€300.00";"-€300.00"')
    expect(csv).not.toContain(`"'-€300.00"`)
  })

  it('creates a predictable file name without path characters', () => {
    expect(exportFilename('Étage / travaux', 'View — to do')).toBe('etage-travaux-view-to-do.csv')
  })
})
