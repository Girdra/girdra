import { describe, expect, it } from 'vitest'
import { dayFromNow } from './dates'

describe('dayFromNow', () => {
  const now = new Date(2026, 9, 30, 23, 59)
  it('counts in local calendar days, without a UTC shift', () => {
    expect(dayFromNow(0, now)).toBe('2026-10-30')
    expect(dayFromNow(1, now)).toBe('2026-10-31')
    expect(dayFromNow(7, now)).toBe('2026-11-06')
  })
  it('goes through the change of year', () => {
    expect(dayFromNow(2, new Date(2026, 11, 31))).toBe('2027-01-02')
  })
})
