import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import { normalizeItem, safeText } from './itemData'

describe('normalizeItem', () => {
  it('replaces the missing texts by empty strings', () => {
    const item = normalizeItem({ id: 'a', version: 1 } as unknown as OrganizationItem)
    expect(item).toMatchObject({ id: 'a', listId: '', title: '', status: '', fields: {} })
    expect(item.source).toBeUndefined()
  })

  it('normalizes the source without inventing its availability', () => {
    const item = normalizeItem({
      id: 'a',
      source: { available: 'oui' as never, title: 5 as never },
    } as unknown as OrganizationItem)
    expect(item.source).toMatchObject({ available: false, title: '', status: '', date: '' })
  })

  it('keeps the valid fields as they are', () => {
    const fields = { f: { type: 'text', text: 'x' } }
    expect(
      normalizeItem({ id: 'a', title: 'T', fields } as unknown as OrganizationItem).fields,
    ).toBe(fields)
    expect(safeText(undefined)).toBe('')
  })
})
