import { describe, expect, it } from 'vitest'
import { checklistProgress, copyChecklists, itemChecklistProgress, move } from '@/lib/checklists'
import type { OrganizationItem } from '@/lib/api'

const checklists = [
  {
    id: 'c1',
    name: 'Chaudière',
    entries: [
      { id: 'e1', text: 'Purger', checked: true },
      { id: 'e2', text: 'Filtre', checked: false },
    ],
  },
  { id: 'c2', name: 'Vide', entries: [] },
]

describe('checklists', () => {
  it('compte les lignes cochées de toutes les checklists', () => {
    expect(checklistProgress(checklists)).toEqual({ done: 1, total: 2 })
    expect(checklistProgress(undefined)).toEqual({ done: 0, total: 0 })
  })

  it('préfère les checklists chargées à la progression du serveur', () => {
    const item = { checklists, checklistProgress: { done: 5, total: 9 } } as OrganizationItem
    expect(itemChecklistProgress(item)).toEqual({ done: 1, total: 2 })
    expect(
      itemChecklistProgress({ checklistProgress: { done: 3, total: 7 } } as OrganizationItem),
    ).toEqual({
      done: 3,
      total: 7,
    })
  })

  it('copie décochée et sans identifiant', () => {
    expect(copyChecklists(checklists)[0]).toEqual({
      id: '',
      name: 'Chaudière',
      entries: [
        { id: '', text: 'Purger', checked: false },
        { id: '', text: 'Filtre', checked: false },
      ],
    })
  })

  it('réordonne sans muter la source', () => {
    const source = ['a', 'b', 'c']
    expect(move(source, 0, 2)).toEqual(['b', 'c', 'a'])
    expect(source).toEqual(['a', 'b', 'c'])
    expect(move(source, 0, 5)).toBe(source)
  })
})
