import { describe, expect, it } from 'vitest'
import { externalHost, externalUrl } from './externalUrl'

describe('liens externes', () => {
  it('refuse les protocoles exécutables, les identifiants et les adresses invalides', () => {
    for (const value of [
      'javascript:alert(1)',
      'data:text/html,test',
      'https://user@example.com',
      'invalid',
    ]) {
      expect(externalUrl(value)).toBeUndefined()
      expect(externalHost(value)).toBe('')
    }
  })
  it('accepte les liens web', () => {
    expect(externalUrl('https://github.com/a')).toBe('https://github.com/a')
    expect(externalHost('https://github.com/a')).toBe('github.com')
  })
})
