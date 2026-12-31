import { describe, expect, it } from 'vitest'
import { euros, toCents, variancePresentation } from './utils'

describe('montants', () => {
  it('formate les centimes en euros', () => expect(euros(129950)).toContain('1 299,50'))
  it('convertit le formulaire devis en centimes sans erreur flottante', () =>
    expect(toCents('1299.50')).toBe(129950))
  it('présente une variance négative comme une économie', () =>
    expect(variancePresentation(-2500)).toMatchObject({
      favorable: true,
      label: expect.stringContaining('sous le budget'),
    }))
  it('présente une variance positive comme un dépassement', () =>
    expect(variancePresentation(2500)).toMatchObject({
      favorable: false,
      label: expect.stringContaining('au-dessus du budget'),
    }))
})
