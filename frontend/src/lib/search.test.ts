import { describe, expect, it } from 'vitest'
import { fold, matches } from './search'

describe('recherche', () => {
  it('ignore accents et majuscules', () => {
    expect(fold('Éléphant À Côté')).toBe('elephant a cote')
    expect(matches('Créer un élément', 'element')).toBe(true)
    expect(matches('Créer un élément', 'ELEMENT creer')).toBe(true)
  })

  it('exige tous les mots', () => {
    expect(matches('Nouveau devis', 'nouveau achat')).toBe(false)
    expect(matches('Nouveau devis', '')).toBe(true)
  })
})
