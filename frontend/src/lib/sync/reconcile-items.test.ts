import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import { reconcileReplicaItems } from './reconcile-items'

const item = (id: string, version: number, title = id): OrganizationItem => ({
  id,
  listId: 'list-1',
  type: 'task',
  title,
  description: '',
  status: 'À faire',
  order: 1,
  version,
})

describe('reconcileReplicaItems', () => {
  it('keeps an optimistic item while unrelated replica updates arrive', () => {
    const optimistic = {
      ...item('item-1', 1, 'Destination'),
      status: 'En cours',
      localWritePending: true,
    }
    const unchanged = item('item-2', 4, 'Second')
    const current = { 'list-1': [optimistic, unchanged] }
    const incoming = {
      'list-1': [item('item-1', 1, 'Source'), item('item-2', 5, 'Second modifié ailleurs')],
    }

    const reconciled = reconcileReplicaItems(current, ['list-1'], incoming)

    expect(reconciled['list-1']).toEqual([optimistic, item('item-2', 5, 'Second modifié ailleurs')])
    expect(reconciled['list-1']?.[0]).toBe(optimistic)
  })

  it('keeps a pending write even when a newer server version has not yet been confirmed', () => {
    const optimistic = {
      ...item('item-1', 1, 'Destination'),
      status: 'En cours',
      localWritePending: true,
    }
    const newerServerValue = { ...item('item-1', 2, 'Source mise à jour') }

    expect(
      reconcileReplicaItems({ 'list-1': [optimistic] }, ['list-1'], {
        'list-1': [newerServerValue],
      })['list-1'],
    ).toEqual([optimistic])
  })

  it('keeps a pending optimistic creation even before it appears in the replica', () => {
    const pending = { ...item('local-item', 1), localWritePending: true }

    expect(reconcileReplicaItems({ 'list-1': [pending] }, ['list-1'], {})['list-1']).toEqual([
      pending,
    ])
  })

  it('does not remove REST-loaded items from an incomplete cached replica', () => {
    const first = item('item-1', 1)
    const second = item('item-2', 1)
    const current = { 'list-1': [first, second] }

    expect(
      reconcileReplicaItems(current, ['list-1'], { 'list-1': [first] }, false)['list-1'],
    ).toEqual([first, second])
  })

  it('preserves the full REST description when a snapshot omits it', () => {
    const full = { ...item('item-1', 3), description: 'Description chargée par REST' }
    const partial = { ...item('item-1', 4, 'Titre canonique'), syncSnapshotPartial: true }

    expect(
      reconcileReplicaItems({ 'list-1': [full] }, ['list-1'], { 'list-1': [partial] })[
        'list-1'
      ]?.[0],
    ).toEqual({
      ...partial,
      description: full.description,
      syncSnapshotPartial: true,
    })
  })

  it('does not replace an unchanged list array', () => {
    const currentItem = item('item-1', 3)
    const current = { 'list-1': [currentItem] }

    expect(reconcileReplicaItems(current, ['list-1'], { 'list-1': [item('item-1', 3)] })).toBe(
      current,
    )
  })
})
