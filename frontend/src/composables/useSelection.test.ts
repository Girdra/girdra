import { describe, expect, it } from 'vitest'
import { useSelection } from './useSelection'

const order = ['a', 'b', 'c', 'd', 'e']

describe('useSelection', () => {
  it('adds and removes an item', () => {
    const selection = useSelection()
    selection.toggle('b')
    selection.toggle('d')
    expect(selection.count.value).toBe(2)
    expect(selection.selected.value.has('b')).toBe(true)
    selection.toggle('b')
    expect([...selection.ids.value]).toEqual(['d'])
  })

  it('selects a range with Shift, in display order', () => {
    const selection = useSelection()
    selection.toggle('b', order)
    selection.toggle('e', order, true)
    expect(selection.ids.value).toEqual(['b', 'c', 'd', 'e'])
    selection.toggle('a', order, true)
    expect(new Set(selection.ids.value)).toEqual(new Set(['a', 'b', 'c', 'd', 'e']))
  })

  it('handles Shift without a starting point as a plain click', () => {
    const selection = useSelection()
    selection.toggle('c', order, true)
    expect(selection.ids.value).toEqual(['c'])
  })

  it('selects all, clears all, keeps only what is still displayed', () => {
    const selection = useSelection()
    selection.setAll(order)
    selection.retain(['a', 'c'])
    expect(selection.ids.value).toEqual(['a', 'c'])
    selection.clear()
    expect(selection.count.value).toBe(0)
  })
})
