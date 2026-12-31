import { describe, expect, it } from 'vitest'
import { useSelection } from './useSelection'

const order = ['a', 'b', 'c', 'd', 'e']

describe('useSelection', () => {
  it('ajoute et retire un élément', () => {
    const selection = useSelection()
    selection.toggle('b')
    selection.toggle('d')
    expect(selection.count.value).toBe(2)
    expect(selection.selected.value.has('b')).toBe(true)
    selection.toggle('b')
    expect([...selection.ids.value]).toEqual(['d'])
  })

  it('sélectionne une plage avec Maj, dans l’ordre d’affichage', () => {
    const selection = useSelection()
    selection.toggle('b', order)
    selection.toggle('e', order, true)
    expect(selection.ids.value).toEqual(['b', 'c', 'd', 'e'])
    selection.toggle('a', order, true)
    expect(new Set(selection.ids.value)).toEqual(new Set(['a', 'b', 'c', 'd', 'e']))
  })

  it('traite Maj sans point de départ comme un simple clic', () => {
    const selection = useSelection()
    selection.toggle('c', order, true)
    expect(selection.ids.value).toEqual(['c'])
  })

  it('tout sélectionner, tout effacer, ne garder que ce qui reste affiché', () => {
    const selection = useSelection()
    selection.setAll(order)
    selection.retain(['a', 'c'])
    expect(selection.ids.value).toEqual(['a', 'c'])
    selection.clear()
    expect(selection.count.value).toBe(0)
  })
})
