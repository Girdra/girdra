import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import { markSummaryItems, upsertItemById } from './itemCollection'

const item = (id: string, version: number): OrganizationItem =>
  ({
    id,
    listId: 'list-1',
    type: 'task',
    title: id,
    description: '',
    status: 'Non commencé',
    order: 1024,
    version,
  }) as OrganizationItem

describe('upsertItemById', () => {
  it('remplace un écho live à sa place et supprime tout doublon de la même carte', () => {
    const first = item('new', 1)
    const staleDuplicate = item('new', 1)
    const updated = item('new', 2)
    const other = item('other', 1)

    const result = upsertItemById({ 'list-1': [first, other, staleDuplicate] }, updated)

    expect(result['list-1']).toEqual([updated, other])
  })

  it('ajoute une carte absente à la fin de sa liste', () => {
    const existing = item('existing', 1)
    const created = item('created', 1)

    expect(upsertItemById({ 'list-1': [existing] }, created)['list-1']).toEqual([existing, created])
  })
})

describe('markSummaryItems', () => {
  it('marque partiel un item de liste allégée inconnu ou dont la version a changé', () => {
    const marked = markSummaryItems(
      [item('a', 1), item('b', 2)],
      [{ ...item('b', 1), description: 'Ancienne' }],
    )

    expect(marked.map((entry) => entry.syncSnapshotPartial)).toEqual([true, true])
    expect(marked[1]!.description).toBe('')
  })

  it('reprend la description d’une lecture complète de la même version', () => {
    const [marked] = markSummaryItems(
      [{ ...item('a', 3), syncSnapshotPartial: true, depth: 1 }],
      [{ ...item('a', 3), description: 'Texte lu à l’ouverture' }],
    )

    expect(marked!.description).toBe('Texte lu à l’ouverture')
    expect(marked!.syncSnapshotPartial).toBeUndefined()
    expect(marked!.depth).toBe(1)
  })

  it('ne présente pas comme complète une lecture déjà partielle', () => {
    const [marked] = markSummaryItems(
      [item('a', 3)],
      [{ ...item('a', 3), syncSnapshotPartial: true }],
    )

    expect(marked!.syncSnapshotPartial).toBe(true)
  })
})
