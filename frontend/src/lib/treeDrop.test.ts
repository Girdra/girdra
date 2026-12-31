import { describe, expect, it } from 'vitest'
import { finalIndex, treeDropIntent } from './treeDrop'

describe('treeDropIntent', () => {
  it('places before or after an item of the same type, depending on the half aimed at', () => {
    for (const kind of ['space', 'folder', 'list'] as const) {
      expect(treeDropIntent(kind, kind, 3, 28)).toBe('before')
      expect(treeDropIntent(kind, kind, 20, 28)).toBe('after')
    }
  })

  it('puts into the row aimed at on its whole height when it can contain the item', () => {
    for (const offset of [0, 14, 27]) {
      expect(treeDropIntent('list', 'folder', offset, 28)).toBe('inside')
      expect(treeDropIntent('list', 'space', offset, 28)).toBe('inside')
      expect(treeDropIntent('folder', 'space', offset, 28)).toBe('inside')
    }
  })

  it('refuses a drop that does not respect the hierarchy', () => {
    expect(treeDropIntent('space', 'folder', 10, 28)).toBeNull()
    expect(treeDropIntent('space', 'list', 10, 28)).toBeNull()
    expect(treeDropIntent('folder', 'list', 10, 28)).toBeNull()
  })

  it('without a measure, keeps the old “before” drop', () => {
    expect(treeDropIntent('list', 'list', 0, 0)).toBe('before')
  })
})

describe('finalIndex', () => {
  it('counts the moved item among its siblings', () => {
    // a b c d: move a before d → b c a d (index 2); after d → b c d a (index 3)
    expect(finalIndex(0, 3, 'before')).toBe(2)
    expect(finalIndex(0, 3, 'after')).toBe(3)
    // d before b → a d b c (index 1); after b → a b d c (index 2)
    expect(finalIndex(3, 1, 'before')).toBe(1)
    expect(finalIndex(3, 1, 'after')).toBe(2)
  })

  it('changes nothing when the item stays at its place', () => {
    expect(finalIndex(1, 2, 'before')).toBeNull() // b before c: already there
    expect(finalIndex(2, 1, 'after')).toBeNull() // c after b: already there
    expect(finalIndex(1, 1, 'before')).toBeNull()
    expect(finalIndex(-1, 1, 'before')).toBeNull()
  })
})
