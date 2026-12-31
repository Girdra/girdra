import { describe, expect, it } from 'vitest'
import { FRONT_VERSION, versionsDiffer } from './version'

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
})
