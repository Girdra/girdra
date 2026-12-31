import { describe, expect, it } from 'vitest'
import { finalIndex, treeDropIntent } from './treeDrop'

describe('treeDropIntent', () => {
  it('place avant ou après un élément du même type, selon la moitié visée', () => {
    for (const kind of ['space', 'folder', 'list'] as const) {
      expect(treeDropIntent(kind, kind, 3, 28)).toBe('before')
      expect(treeDropIntent(kind, kind, 20, 28)).toBe('after')
    }
  })

  it('range dans la ligne visée sur toute sa hauteur quand elle peut contenir l’élément', () => {
    for (const offset of [0, 14, 27]) {
      expect(treeDropIntent('list', 'folder', offset, 28)).toBe('inside')
      expect(treeDropIntent('list', 'space', offset, 28)).toBe('inside')
      expect(treeDropIntent('folder', 'space', offset, 28)).toBe('inside')
    }
  })

  it('refuse un dépôt qui ne respecte pas la hiérarchie', () => {
    expect(treeDropIntent('space', 'folder', 10, 28)).toBeNull()
    expect(treeDropIntent('space', 'list', 10, 28)).toBeNull()
    expect(treeDropIntent('folder', 'list', 10, 28)).toBeNull()
  })

  it('sans mesure, garde le dépôt « avant » historique', () => {
    expect(treeDropIntent('list', 'list', 0, 0)).toBe('before')
  })
})

describe('finalIndex', () => {
  it('compte l’élément déplacé parmi ses frères', () => {
    // a b c d : déplacer a avant d → b c a d (indice 2) ; après d → b c d a (indice 3)
    expect(finalIndex(0, 3, 'before')).toBe(2)
    expect(finalIndex(0, 3, 'after')).toBe(3)
    // d avant b → a d b c (indice 1) ; après b → a b d c (indice 2)
    expect(finalIndex(3, 1, 'before')).toBe(1)
    expect(finalIndex(3, 1, 'after')).toBe(2)
  })

  it('ne change rien quand l’élément reste à sa place', () => {
    expect(finalIndex(1, 2, 'before')).toBeNull() // b avant c : déjà là
    expect(finalIndex(2, 1, 'after')).toBeNull() // c après b : déjà là
    expect(finalIndex(1, 1, 'before')).toBeNull()
    expect(finalIndex(-1, 1, 'before')).toBeNull()
  })
})
