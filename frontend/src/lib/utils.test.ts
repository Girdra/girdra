import { describe, expect, it } from 'vitest'
import { euros, toCents, variancePresentation } from './utils'

describe('amounts', () => {
  it('formats the cents in euros', () => expect(euros(129950)).toContain('€1,299.50'))
  it('converts the quote form to cents without a floating point error', () =>
    expect(toCents('1299.50')).toBe(129950))
  it('presents a negative variance as a saving', () =>
    expect(variancePresentation(-2500)).toMatchObject({
      favorable: true,
      label: expect.stringContaining('under budget'),
    }))
  it('presents a positive variance as an overrun', () =>
    expect(variancePresentation(2500)).toMatchObject({
      favorable: false,
      label: expect.stringContaining('over budget'),
    }))
})
