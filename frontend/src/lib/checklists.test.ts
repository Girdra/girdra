import { describe, expect, it } from 'vitest'
import { checklistProgress, copyChecklists, itemChecklistProgress, move } from '@/lib/checklists'
import type { OrganizationItem } from '@/lib/api'

const checklists = [
  {
    id: 'c1',
    name: 'Boiler',
    entries: [
      { id: 'e1', text: 'Purger', checked: true },
      { id: 'e2', text: 'Filter', checked: false },
    ],
  },
  { id: 'c2', name: 'Empty', entries: [] },
]

describe('checklists', () => {
  it('counts the checked lines of all the checklists', () => {
    expect(checklistProgress(checklists)).toEqual({ done: 1, total: 2 })
    expect(checklistProgress(undefined)).toEqual({ done: 0, total: 0 })
  })

  it('prefers the loaded checklists to the progress of the server', () => {
    const item = { checklists, checklistProgress: { done: 5, total: 9 } } as OrganizationItem
    expect(itemChecklistProgress(item)).toEqual({ done: 1, total: 2 })
    expect(
      itemChecklistProgress({ checklistProgress: { done: 3, total: 7 } } as OrganizationItem),
    ).toEqual({
      done: 3,
      total: 7,
    })
  })

  it('copies unchecked and without an id', () => {
    expect(copyChecklists(checklists)[0]).toEqual({
      id: '',
      name: 'Boiler',
      entries: [
        { id: '', text: 'Purger', checked: false },
        { id: '', text: 'Filter', checked: false },
      ],
    })
  })

  it('reorders without changing the source', () => {
    const source = ['a', 'b', 'c']
    expect(move(source, 0, 2)).toEqual(['b', 'c', 'a'])
    expect(source).toEqual(['a', 'b', 'c'])
    expect(move(source, 0, 5)).toBe(source)
  })
})
