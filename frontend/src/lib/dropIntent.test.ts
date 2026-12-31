import { describe, expect, it } from 'vitest'
import { dropIntent, MIN_CHILD_PX } from './dropIntent'

describe('dropIntent', () => {
  it('place avant, en enfant ou après selon la zone d’une ligne de 40 px', () => {
    expect(dropIntent(0, 40)).toBe('before')
    expect(dropIntent(11, 40)).toBe('before')
    expect(dropIntent(12, 40)).toBe('child')
    expect(dropIntent(20, 40)).toBe('child')
    expect(dropIntent(28, 40)).toBe('child')
    expect(dropIntent(29, 40)).toBe('after')
    expect(dropIntent(40, 40)).toBe('after')
  })

  it('ne crée jamais de lien près du bas : la zone sous la ligne reste un repositionnement', () => {
    for (let y = 30; y <= 36; y++) expect(dropIntent(y, 36)).toBe('after')
  })

  it('garde une zone enfant d’au moins 14 px sur une ligne compacte', () => {
    const height = 32
    const child = Array.from({ length: height + 1 }, (_, y) => y).filter(
      (y) => dropIntent(y, height) === 'child',
    )
    expect(child.length).toBeGreaterThanOrEqual(MIN_CHILD_PX - 1)
  })

  it('coupe en deux quand l’imbrication est impossible', () => {
    expect(dropIntent(19, 40, false)).toBe('before')
    expect(dropIntent(20, 40, false)).toBe('after')
  })

  it('gère une hauteur nulle sans lien', () => {
    expect(dropIntent(0, 0)).toBe('after')
    expect(dropIntent(-1, 0)).toBe('before')
  })
})
