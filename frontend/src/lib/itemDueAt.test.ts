import { describe, expect, it } from 'vitest'
import { dueAtFromInputValue, dueAtInputValue } from './itemDueAt'

describe('due dates of the items', () => {
  it('keeps an old date at midnight UTC and lets it be cleared', () => {
    expect(dueAtInputValue('2027-01-02T00:00:00Z', 'America/Los_Angeles')).toBe('2027-01-02T00:00')
    expect(dueAtFromInputValue('2027-01-02T00:00', 'America/Los_Angeles')).toBe(
      '2027-01-02T00:00:00Z',
    )
    expect(dueAtFromInputValue('')).toBeUndefined()
  })

  it('keeps a date-only value on the same day in Los Angeles and Auckland', () => {
    const dueAt = '2026-07-15T00:00:00Z'

    for (const timeZone of ['America/Los_Angeles', 'Pacific/Auckland']) {
      expect(dueAtInputValue(dueAt, timeZone)).toBe('2026-07-15T00:00')
      expect(dueAtFromInputValue('2026-07-15T00:00', timeZone)).toBe('2026-07-15T00:00:00Z')
    }
  })

  it('converts a local time to UTC and reads it back without a shift', () => {
    const utc = dueAtFromInputValue('2027-01-02T09:30', 'America/Los_Angeles')
    expect(utc).toBe('2027-01-02T17:30:00.000Z')
    if (utc === null || utc === undefined) throw new Error('missing UTC conversion')
    expect(dueAtInputValue(utc, 'America/Los_Angeles')).toBe('2027-01-02T09:30')
  })

  it('shows the same instant at the local day and time in Los Angeles and Auckland', () => {
    const dueAt = '2026-11-28T23:30:00Z'

    expect(dueAtInputValue(dueAt, 'America/Los_Angeles')).toBe('2026-11-28T15:30')
    expect(dueAtInputValue(dueAt, 'Pacific/Auckland')).toBe('2026-11-29T12:30')
  })

  it('handles the valid times on both sides of the switch to daylight saving time', () => {
    expect(dueAtFromInputValue('2027-03-14T01:30', 'America/New_York')).toBe(
      '2027-03-14T06:30:00.000Z',
    )
    expect(dueAtFromInputValue('2027-03-14T03:30', 'America/New_York')).toBe(
      '2027-03-14T07:30:00.000Z',
    )
    expect(dueAtFromInputValue('2027-03-14T02:30', 'America/New_York')).toBeNull()
  })

  it('shows the instants after the return to standard time in the local zone', () => {
    expect(dueAtInputValue('2027-11-07T06:30:00Z', 'America/New_York')).toBe('2027-11-07T01:30')
    expect(dueAtFromInputValue('2027-11-07T01:30', 'America/New_York')).toBeNull()
  })
})
