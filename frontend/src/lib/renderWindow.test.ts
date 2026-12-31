import { describe, expect, it } from 'vitest'
import { renderWindow, useRenderLimits } from './renderWindow'

const rows = Array.from({ length: 10 }, (_, index) => ({ id: `r${index}` }))

describe('renderWindow', () => {
  it('renders everything under the limit', () => {
    expect(renderWindow(rows, 20).map((entry) => entry.index)).toEqual([
      0, 1, 2, 3, 4, 5, 6, 7, 8, 9,
    ])
  })

  it('cuts off after the limit and keeps the original rank', () => {
    const shown = renderWindow(rows, 3)

    expect(shown.map((entry) => entry.row.id)).toEqual(['r0', 'r1', 'r2'])
    expect(shown.map((entry) => entry.index)).toEqual([0, 1, 2])
  })

  it('keeps a required row beyond the limit, at its place', () => {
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
  it('extends the limit of a single key', () => {
    const { limitOf, showMore } = useRenderLimits(100, 200)

    showMore('todo')

    expect(limitOf('todo')).toBe(300)
    expect(limitOf('done')).toBe(100)
  })
})
