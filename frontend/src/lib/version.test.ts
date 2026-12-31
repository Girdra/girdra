import { describe, expect, it } from 'vitest'
import { FRONT_VERSION, sourceUrl, versionsDiffer } from './version'

describe('version', () => {
  it('vaut dev hors build d’image', () => {
    expect(FRONT_VERSION).toBe('dev')
  })

  it('ne signale un écart que si les deux versions sont connues et différentes', () => {
    expect(versionsDiffer('1a2b3c4', '1a2b3c4')).toBe(false)
    expect(versionsDiffer('1a2b3c4', '9f8e7d6')).toBe(true)
    expect(versionsDiffer('1a2b3c4', null)).toBe(false)
    expect(versionsDiffer('dev', '9f8e7d6')).toBe(false)
    expect(versionsDiffer('1a2b3c4', 'dev')).toBe(false)
  })
  it('mène au code source du commit publié, ou au dépôt si le commit est inconnu', () => {
    expect(sourceUrl('1.2.3+1a2b3c4d5e6f')).toBe(
      'https://github.com/NyeKo-ItL/girdra/tree/1a2b3c4d5e6f',
    )
    expect(sourceUrl('dev')).toBe('https://github.com/NyeKo-ItL/girdra')
  })
})
