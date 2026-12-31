import { describe, expect, it } from 'vitest'
import type { OrganizationField, OrganizationItem } from '@/lib/api'
import { applyViewState, defaultViewState } from '@/lib/listViews'
import {
  fieldColumn,
  fieldDisplay,
  fieldDraft,
  fieldIdOf,
  fieldLabel,
  fieldSortValue,
  fieldValueFrom,
  isFieldColumn,
  liveFields,
} from './customFields'

const field = (type: string, extra: Partial<OrganizationField> = {}): OrganizationField => ({
  id: 'f1',
  listId: 'l1',
  name: 'Champ',
  type,
  version: 1,
  ...extra,
})

describe('field columns', () => {
  it('refers to a field with a prefixed id', () => {
    expect(fieldColumn('abc')).toBe('field:abc')
    expect(isFieldColumn('field:abc')).toBe(true)
    expect(isFieldColumn('title')).toBe(false)
    expect(fieldIdOf('field:abc')).toBe('abc')
  })

  it('only keeps the live and supported fields, in their order', () => {
    const live = liveFields([
      field('text', { id: 'b', order: 2 }),
      field('text', { id: 'old', archivedAt: '2026-01-01T00:00:00Z' }),
      field('relation', { id: 'rel' }),
      field('number', { id: 'a', order: 1 }),
    ])
    expect(live.map((entry) => entry.id)).toEqual(['rel', 'a', 'b'])
  })

  it('keeps Tags as a standard field distinct from Multiple choice', () => {
    expect(
      liveFields([field('tags'), field('multi-select', { id: 'choices' })]).map(
        (entry) => entry.type,
      ),
    ).toEqual(['multi-select', 'tags'])
  })

  it('names the euros for the system financial column', () => {
    expect(fieldLabel(field('amount', { name: 'amountCents' }))).toBe('Amount (€)')
    expect(fieldLabel(field('amount', { name: 'Budget moyen' }))).toBe('Budget moyen (€)')
  })
})

describe('display and input of the values', () => {
  it('shows each type in a readable way', () => {
    expect(fieldDisplay(undefined)).toBe('')
    expect(fieldDisplay({ type: 'text', text: 'Wood' })).toBe('Wood')
    expect(fieldDisplay({ type: 'number', number: 2.5 })).toBe('2.5')
    expect(fieldDisplay({ type: 'amount', amount: 123456 })).toBe('€1,234.56')
    expect(fieldDisplay({ type: 'date', date: '2026-11-02T00:00:00Z' })).toBe('Nov 2, 2026')
    expect(fieldDisplay({ type: 'checkbox', checkbox: true })).toBe('Yes')
    expect(fieldDisplay({ type: 'select', option: 'High' })).toBe('High')
    expect(
      fieldDisplay({
        type: 'relation',
        relation: { domain: 'maintenance', id: 'task-1', label: 'Replace the filter' },
      }),
    ).toBe('Replace the filter')
    expect(
      fieldDisplay({ type: 'relation', relation: { domain: 'maintenance', id: 'task-1' } }),
    ).toBe('task-1')
  })

  it('prepares the value of an input field', () => {
    expect(fieldDraft({ type: 'amount', amount: 1250 })).toBe('12.50')
    expect(fieldDraft({ type: 'date', date: '2026-11-02T00:00:00Z' })).toBe('2026-11-02')
    expect(fieldDraft({ type: 'number', number: 3 })).toBe('3')
    expect(fieldDraft(undefined)).toBe('')
  })

  it('converts the input to a value, clears it or refuses it', () => {
    expect(fieldValueFrom(field('text'), ' Wood ')).toEqual({ type: 'text', text: 'Wood' })
    expect(fieldValueFrom(field('text'), '  ')).toBeNull()
    expect(fieldValueFrom(field('number'), '2.5')).toEqual({ type: 'number', number: 2.5 })
    expect(fieldValueFrom(field('number'), 'abc')).toBeUndefined()
    expect(fieldValueFrom(field('amount'), '12,34')).toEqual({ type: 'amount', amount: 1234 })
    expect(fieldValueFrom(field('amount'), '0,1')).toEqual({ type: 'amount', amount: 10 })
    expect(fieldValueFrom(field('date'), '2026-11-02')).toEqual({
      type: 'date',
      date: '2026-11-02T00:00:00Z',
    })
    expect(fieldValueFrom(field('date'), 'Nov 2, 2026')).toBeUndefined()
    expect(fieldValueFrom(field('checkbox'), true)).toEqual({ type: 'checkbox', checkbox: true })
    expect(fieldValueFrom(field('checkbox'), false)).toBeNull()
    expect(fieldValueFrom(field('select', { options: ['A', 'B'] }), 'B')).toEqual({
      type: 'select',
      option: 'B',
    })
    expect(fieldValueFrom(field('select', { options: ['A'] }), 'Z')).toBeUndefined()
    expect(fieldValueFrom(field('multi-select', { options: ['A', 'B'] }), 'B\nA')).toEqual({
      type: 'multi-select',
      options: ['B', 'A'],
    })
    expect(fieldValueFrom(field('tags', { options: ['A', 'B'] }), 'B\nA\nB')).toEqual({
      type: 'tags',
      options: ['A', 'B'],
    })
    expect(fieldValueFrom(field('tags', { options: ['A'] }), 'B')).toBeUndefined()
    expect(fieldValueFrom(field('pull-request'), ' Acme/girdra#42 ')).toEqual({
      type: 'pull-request',
      text: 'Acme/girdra#42',
    })
  })
})

describe('sort by field', () => {
  const item = (id: string, value?: OrganizationItem['fields']): OrganizationItem => ({
    id,
    listId: 'l1',
    type: 'task',
    title: id,
    description: '',
    status: '',
    order: 0,
    version: 1,
    ...(value ? { fields: value } : {}),
  })

  it('sorts the numbers naturally and puts the empty values last in both directions', () => {
    const items = [
      item('vide'),
      item('dix', { f1: { type: 'number', number: 10 } }),
      item('deux', { f1: { type: 'number', number: 2 } }),
    ]
    const state = (direction: 'asc' | 'desc') => ({
      ...defaultViewState('table'),
      sorts: [{ field: 'field:f1', direction }],
    })
    expect(applyViewState(items, state('asc')).map((entry) => entry.id)).toEqual([
      'deux',
      'dix',
      'vide',
    ])
    expect(applyViewState(items, state('desc')).map((entry) => entry.id)).toEqual([
      'dix',
      'deux',
      'vide',
    ])
    expect(fieldSortValue(items[0]!, 'f1')).toBe('')
  })

  it('sorts and filters the amounts with whole cents and a filter in euros', () => {
    const items = [
      item('centimes', { amount: { type: 'amount', amount: 101 } }),
      item('vide'),
      item('euros', { amount: { type: 'amount', amount: 12500 } }),
    ]
    expect(fieldSortValue(items[0]!, 'amount')).toBe(101)
    const filtered = (amount: string) =>
      applyViewState(items, {
        ...defaultViewState('table'),
        filters: [{ field: 'field:amount', operator: 'eq', values: [amount] }],
      }).map((entry) => entry.id)

    expect(filtered('125.00')).toEqual(['euros'])
    expect(filtered('1.01')).toEqual(['centimes'])
    expect(filtered('1.1')).toEqual([])
  })
})
