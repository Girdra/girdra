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

describe('colonnes de champs', () => {
  it('référence un champ par un identifiant préfixé', () => {
    expect(fieldColumn('abc')).toBe('field:abc')
    expect(isFieldColumn('field:abc')).toBe(true)
    expect(isFieldColumn('title')).toBe(false)
    expect(fieldIdOf('field:abc')).toBe('abc')
  })

  it('ne garde que les champs vivants et gérés, dans leur ordre', () => {
    const live = liveFields([
      field('text', { id: 'b', order: 2 }),
      field('text', { id: 'old', archivedAt: '2026-01-01T00:00:00Z' }),
      field('relation', { id: 'rel' }),
      field('number', { id: 'a', order: 1 }),
    ])
    expect(live.map((entry) => entry.id)).toEqual(['rel', 'a', 'b'])
  })

  it('garde Tags comme champ standard distinct de Choix multiples', () => {
    expect(
      liveFields([field('tags'), field('multi-select', { id: 'choices' })]).map(
        (entry) => entry.type,
      ),
    ).toEqual(['multi-select', 'tags'])
  })

  it('explicite les euros pour la colonne financière système', () => {
    expect(fieldLabel(field('amount', { name: 'amountCents' }))).toBe('Montant (€)')
    expect(fieldLabel(field('amount', { name: 'Budget moyen' }))).toBe('Budget moyen (€)')
  })
})

describe('affichage et saisie des valeurs', () => {
  it('affiche chaque type lisiblement', () => {
    expect(fieldDisplay(undefined)).toBe('')
    expect(fieldDisplay({ type: 'text', text: 'Bois' })).toBe('Bois')
    expect(fieldDisplay({ type: 'number', number: 2.5 })).toBe('2,5')
    expect(fieldDisplay({ type: 'amount', amount: 123456 })).toMatch(/1\s?234,56\s?€/)
    expect(fieldDisplay({ type: 'date', date: '2026-11-02T00:00:00Z' })).toBe('02/11/2026')
    expect(fieldDisplay({ type: 'checkbox', checkbox: true })).toBe('Oui')
    expect(fieldDisplay({ type: 'select', option: 'Haute' })).toBe('Haute')
    expect(
      fieldDisplay({
        type: 'relation',
        relation: { domain: 'maintenance', id: 'task-1', label: 'Changer le filtre' },
      }),
    ).toBe('Changer le filtre')
    expect(
      fieldDisplay({ type: 'relation', relation: { domain: 'maintenance', id: 'task-1' } }),
    ).toBe('task-1')
  })

  it('prépare la valeur d’un champ de saisie', () => {
    expect(fieldDraft({ type: 'amount', amount: 1250 })).toBe('12.50')
    expect(fieldDraft({ type: 'date', date: '2026-11-02T00:00:00Z' })).toBe('2026-11-02')
    expect(fieldDraft({ type: 'number', number: 3 })).toBe('3')
    expect(fieldDraft(undefined)).toBe('')
  })

  it('convertit la saisie en valeur, la vide ou la refuse', () => {
    expect(fieldValueFrom(field('text'), ' Bois ')).toEqual({ type: 'text', text: 'Bois' })
    expect(fieldValueFrom(field('text'), '  ')).toBeNull()
    expect(fieldValueFrom(field('number'), '2,5')).toEqual({ type: 'number', number: 2.5 })
    expect(fieldValueFrom(field('number'), 'abc')).toBeUndefined()
    expect(fieldValueFrom(field('amount'), '12,34')).toEqual({ type: 'amount', amount: 1234 })
    expect(fieldValueFrom(field('amount'), '0,1')).toEqual({ type: 'amount', amount: 10 })
    expect(fieldValueFrom(field('date'), '2026-11-02')).toEqual({
      type: 'date',
      date: '2026-11-02T00:00:00Z',
    })
    expect(fieldValueFrom(field('date'), '02/11/2026')).toBeUndefined()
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

describe('tri par champ', () => {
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

  it('trie les nombres naturellement et place les valeurs vides en dernier dans les deux sens', () => {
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

  it('trie et filtre les montants avec des centimes entiers et un filtre en euros', () => {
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
