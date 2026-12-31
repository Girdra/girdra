import { describe, expect, it } from 'vitest'
import { fold, matches } from './search'

describe('recherche', () => {
  it('ignores accents and capitals', () => {
    expect(fold('Éléphant À Côté')).toBe('elephant a cote')
    expect(matches('Créer un élément', 'element')).toBe(true)
    expect(matches('Créer un élément', 'ELEMENT creer')).toBe(true)
  })

  it('requires all the words', () => {
    expect(matches('New quote', 'new purchase')).toBe(false)
    expect(matches('New quote', '')).toBe(true)
  })
})
