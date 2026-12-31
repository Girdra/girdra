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
    status: 'Not started',
    order: 1024,
    version,
  }) as OrganizationItem

describe('upsertItemById', () => {
  it('replaces a live echo in place and removes any duplicate of the same card', () => {
    const first = item('new', 1)
    const staleDuplicate = item('new', 1)
    const updated = item('new', 2)
    const other = item('other', 1)

    const result = upsertItemById({ 'list-1': [first, other, staleDuplicate] }, updated)

    expect(result['list-1']).toEqual([updated, other])
  })

  it('adds a missing card at the end of its list', () => {
    const existing = item('existing', 1)
    const created = item('created', 1)

    expect(upsertItemById({ 'list-1': [existing] }, created)['list-1']).toEqual([existing, created])
  })
})

describe('markSummaryItems', () => {
  it('marks a light list item as partial when it is unknown or its version changed', () => {
    const marked = markSummaryItems(
      [item('a', 1), item('b', 2)],
      [{ ...item('b', 1), description: 'Old one' }],
    )

    expect(marked.map((entry) => entry.syncSnapshotPartial)).toEqual([true, true])
    expect(marked[1]!.description).toBe('')
  })

  it('takes the description of a full read of the same version', () => {
    const [marked] = markSummaryItems(
      [{ ...item('a', 3), syncSnapshotPartial: true, depth: 1 }],
      [{ ...item('a', 3), description: 'Text read when opening' }],
    )

    expect(marked!.description).toBe('Text read when opening')
    expect(marked!.syncSnapshotPartial).toBeUndefined()
    expect(marked!.depth).toBe(1)
  })

  it('does not present a read that is already partial as complete', () => {
    const [marked] = markSummaryItems(
      [item('a', 3)],
      [{ ...item('a', 3), syncSnapshotPartial: true }],
    )

    expect(marked!.syncSnapshotPartial).toBe(true)
  })
})
