import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import {
  emptyListMessage,
  relationPath,
  sourceActionLabel,
  sourcePath,
  sourceUnavailableLabel,
} from './sourceLinks'

const linked = (extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id: 'i',
  listId: 'l',
  type: 'task',
  title: 'T',
  description: '',
  status: '',
  order: 1,
  version: 1,
  sourceRef: { domain: 'item', id: 'p1' },
  source: { available: true, listId: 'source-list', itemId: 'p1' },
  ...extra,
})

describe('sourceLinks', () => {
  it('opens a relation to an item at its address without a business domain', () => {
    expect(relationPath({ domain: 'item', id: 'equipment-1' })).toEqual({
      path: '/lists',
      query: { item: 'equipment-1' },
    })
  })

  it('leads to a generic source in scope', () => {
    expect(sourcePath(linked())).toEqual({
      path: '/lists',
      query: { listId: 'source-list', item: 'p1' },
    })
    expect(sourcePath(linked({ sourceRef: { domain: 'follow_up_list', id: 'f1' } }))).toEqual({
      path: '/lists',
      query: { listId: 'f1' },
    })
  })

  it('does not route the relations of the business domains out of scope', () => {
    expect(relationPath({ domain: 'follow_up_list', id: 'l1' })).toEqual({
      path: '/lists',
      query: { listId: 'l1' },
    })
    expect(relationPath({ domain: 'purchases', id: 'p1' })).toBeUndefined()
    expect(relationPath({ domain: 'patrimony', id: 'p1' })).toBeUndefined()
    expect(relationPath({ domain: 'unknown', id: 'x' })).toBeUndefined()
  })

  it('offers no link for a missing, archived or unknown source', () => {
    expect(sourcePath(linked({ source: { available: false } }))).toBeUndefined()
    expect(sourcePath(linked({ source: { available: true, archived: true } }))).toBeUndefined()
    expect(sourcePath(linked({ sourceRef: { domain: 'inconnu', id: 'x' } }))).toBeUndefined()
    expect(sourcePath({ ...linked(), sourceRef: undefined as never })).toBeUndefined()
  })

  it('explains why the source is unavailable', () => {
    expect(sourceUnavailableLabel(linked({ source: { available: true, archived: true } }))).toBe(
      'Source archived',
    )
    expect(sourceUnavailableLabel(linked({ source: { available: false } }))).toBe(
      'Source unavailable',
    )
    expect(sourceUnavailableLabel(linked())).toBe('The linked source is available as read only.')
  })

  it('uses generic labels for a source in scope', () => {
    expect(sourceActionLabel(linked())).toBe('Open the linked item')
    expect(sourceActionLabel(linked({ sourceRef: { domain: 'x', id: 'y' } }))).toBe(
      'Open the linked item',
    )
    expect(emptyListMessage()).toBe('No items.')
  })
})
