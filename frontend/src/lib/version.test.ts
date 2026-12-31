import { describe, expect, it } from 'vitest'
import { FRONT_VERSION, sourceUrl, versionsDiffer } from './version'

describe('version', () => {
  it('is dev outside an image build', () => {
    expect(FRONT_VERSION).toBe('dev')
  })

  it('reports a difference only when both versions are known and different', () => {
    expect(versionsDiffer('1a2b3c4', '1a2b3c4')).toBe(false)
    expect(versionsDiffer('1a2b3c4', '9f8e7d6')).toBe(true)
    expect(versionsDiffer('1a2b3c4', null)).toBe(false)
    expect(versionsDiffer('dev', '9f8e7d6')).toBe(false)
    expect(versionsDiffer('1a2b3c4', 'dev')).toBe(false)
  })
  it('leads to the source of the published commit, or to the repository when the commit is unknown', () => {
    expect(sourceUrl('1.2.3+1a2b3c4d5e6f')).toBe(
      'https://github.com/NyeKo-ItL/girdra/tree/1a2b3c4d5e6f',
    )
    expect(sourceUrl('dev')).toBe('https://github.com/NyeKo-ItL/girdra')
  })
})
