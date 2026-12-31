import { describe, expect, it } from 'vitest'
import { dropIntent, MIN_CHILD_PX } from './dropIntent'

describe('dropIntent', () => {
  it('places before, as a child or after depending on the zone of a 40 px row', () => {
    expect(dropIntent(0, 40)).toBe('before')
    expect(dropIntent(11, 40)).toBe('before')
    expect(dropIntent(12, 40)).toBe('child')
    expect(dropIntent(20, 40)).toBe('child')
    expect(dropIntent(28, 40)).toBe('child')
    expect(dropIntent(29, 40)).toBe('after')
    expect(dropIntent(40, 40)).toBe('after')
  })

  it('never creates a link near the bottom: the zone under the row stays a repositioning', () => {
    for (let y = 30; y <= 36; y++) expect(dropIntent(y, 36)).toBe('after')
  })

  it('keeps a child zone of at least 14 px on a compact row', () => {
    const height = 32
    const child = Array.from({ length: height + 1 }, (_, y) => y).filter(
      (y) => dropIntent(y, height) === 'child',
    )
    expect(child.length).toBeGreaterThanOrEqual(MIN_CHILD_PX - 1)
  })

  it('splits in two when nesting is impossible', () => {
    expect(dropIntent(19, 40, false)).toBe('before')
    expect(dropIntent(20, 40, false)).toBe('after')
  })

  it('handles a zero height without a link', () => {
    expect(dropIntent(0, 0)).toBe('after')
    expect(dropIntent(-1, 0)).toBe('before')
  })
})
