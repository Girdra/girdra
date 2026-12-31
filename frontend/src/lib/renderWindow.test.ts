import { describe, expect, it } from 'vitest'
import { renderWindow, useRenderLimits } from './renderWindow'

const rows = Array.from({ length: 10 }, (_, index) => ({ id: `r${index}` }))

describe('renderWindow', () => {
  it('rend tout en dessous de la limite', () => {
    expect(renderWindow(rows, 20).map((entry) => entry.index)).toEqual([
      0, 1, 2, 3, 4, 5, 6, 7, 8, 9,
    ])
  })

  it('tronque après la limite en gardant le rang d’origine', () => {
    const shown = renderWindow(rows, 3)

    expect(shown.map((entry) => entry.row.id)).toEqual(['r0', 'r1', 'r2'])
    expect(shown.map((entry) => entry.index)).toEqual([0, 1, 2])
  })

  it('garde une ligne imposée au-delà de la limite, à sa place', () => {
    const shown = renderWindow(rows, 3, (row) => row.id === 'r7')

    expect(shown.map((entry) => `${entry.index}:${entry.row.id}`)).toEqual([
      '0:r0',
      '1:r1',
      '2:r2',
      '7:r7',
    ])
  })
})

describe('useRenderLimits', () => {
  it('étend la limite d’une seule clé', () => {
    const { limitOf, showMore } = useRenderLimits(100, 200)

    showMore('todo')

    expect(limitOf('todo')).toBe(300)
    expect(limitOf('done')).toBe(100)
  })
})
