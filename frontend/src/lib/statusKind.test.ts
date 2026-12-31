import { describe, expect, it } from 'vitest'
import type { ListStatus, OrganizationField } from '@/lib/api'
import { boardColumns, completionFor, statusRank } from '@/lib/board'
import { priorityField, priorityLevel } from '@/lib/priority'
import { statusKind } from '@/lib/statusKind'

const workflow = (names: [string, string, string, string, string]): ListStatus[] =>
  names.map((name, index) => ({
    id: `s${index}`,
    name,
    color: 'gray',
    group: (['active', 'active', 'active', 'done', 'closed'] as const)[index]!,
  }))

const vocabularies = {
  English: workflow(['To do', 'In progress', 'In review', 'Done', 'Closed']),
  French: workflow(['À faire', 'En cours', 'En revue', 'Terminé', 'Fermé']),
  custom: workflow(['Lune', 'Mars', 'Terminé ?', 'En cours de rangement', 'Backlog']),
}

describe.each(Object.entries(vocabularies))('a list with %s statuses', (_, statuses) => {
  const names = statuses.map((status) => status.name)

  it('gets the same icons from the groups and the order', () => {
    expect(names.map((name) => statusKind(statuses, name))).toEqual([
      'todo',
      'doing',
      'review',
      'done',
      'later',
    ])
  })

  it('completes an item only in the done and closed groups', () => {
    expect(names.map((name) => completionFor(statuses, name) !== null)).toEqual([
      false,
      false,
      false,
      true,
      true,
    ])
  })

  it('keeps the workflow order', () => {
    expect(boardColumns(statuses, []).map((column) => column.key)).toEqual(names)
    expect(names.map((name) => statusRank(statuses, name))).toEqual([0, 1, 2, 3, 4])
  })
})

describe('statusKind', () => {
  it('has no last step when there are only two active statuses', () => {
    const statuses = vocabularies.English.filter((status) => status.name !== 'In review')
    expect(statusKind(statuses, 'In progress')).toBe('doing')
  })

  it.each([
    ['À faire', 'todo'],
    ['En cours', 'doing'],
    ['En revue', 'review'],
    ['Bloqué par le syndic', 'blocked'],
    ['Plus tard', 'later'],
    ['', 'todo'],
  ] as const)('reads the name %s only when the status has no group', (name, kind) => {
    expect(statusKind([], name)).toBe(kind)
    expect(statusKind([{ name }], name)).toBe(kind)
  })
})

describe('priorityLevel', () => {
  it.each([
    ['English', ['Urgent', 'High', 'Normal', 'Low']],
    ['French', ['Urgente', 'Haute', 'Normale', 'Basse']],
    ['custom', ['P0', 'P1', 'P2', 'P3']],
  ])('follows the rank of %s options', (_, options) => {
    expect(options.map((option) => priorityLevel(options, option))).toEqual([
      'urgent',
      'high',
      'normal',
      'low',
    ])
  })

  it('has no level for an option the list does not offer', () => {
    expect(priorityLevel(['Urgent', 'High'], 'Urgente')).toBeUndefined()
    expect(priorityLevel(undefined, 'Urgente')).toBeUndefined()
  })
})

describe('priorityField', () => {
  it('is found by its provenance, not by its name', () => {
    const field = (value: Partial<OrganizationField>) => value as OrganizationField
    const custom = field({ id: 'custom', name: 'Priorité', type: 'select', options: ['A', 'B'] })
    const standard = field({ id: 'standard', name: 'Rang', provenance: 'standard:priority' })
    expect(priorityField([custom, standard])?.id).toBe('standard')
    expect(priorityField([custom])).toBeUndefined()
  })
})
