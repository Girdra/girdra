import { describe, expect, it } from 'vitest'
import { formatHomeDeadlineDate, homeDeadlineBucket, postponeHomeDeadline } from './homeDeadlines'

describe('due dates of the home page', () => {
  it('sorts the instants by local day and keeps the day of old date-only due dates', () => {
    const now = new Date('2026-11-28T01:09:00Z')

    expect(homeDeadlineBucket('2026-11-28T23:30:00Z', now, 'Europe/Paris')).toBe('week')
    expect(homeDeadlineBucket('2026-11-28T00:00:00Z', now, 'Europe/Paris')).toBe('today')
    expect(formatHomeDeadlineDate('2026-11-28T23:30:00Z', 'Europe/Paris')).toContain('Nov 29, 2026')
    expect(formatHomeDeadlineDate('2026-11-28T00:00:00Z', 'Europe/Paris')).toContain('Nov 28, 2026')
  })

  it('groups and shows the due dates by local day in Los Angeles and Auckland', () => {
    const dateOnly = '2026-07-15T00:00:00Z'
    const instant = '2026-11-28T23:30:00Z'
    const afterDateOnly = new Date('2026-07-16T12:00:00Z')
    const beforeInstant = new Date('2026-11-28T22:00:00Z')

    for (const timeZone of ['America/Los_Angeles', 'Pacific/Auckland']) {
      expect(homeDeadlineBucket(dateOnly, afterDateOnly, timeZone)).toBe('overdue')
      expect(formatHomeDeadlineDate(dateOnly, timeZone)).toContain('Jul 15, 2026')
      expect(homeDeadlineBucket(instant, beforeInstant, timeZone)).toBe('today')
    }

    expect(formatHomeDeadlineDate(instant, 'America/Los_Angeles')).toContain('Nov 28, 2026')
    expect(formatHomeDeadlineDate(instant, 'Pacific/Auckland')).toContain('Nov 29, 2026')
  })

  it('postpones a due date by calendar days and keeps the local time', () => {
    expect(postponeHomeDeadline('2027-03-24T10:00:00Z', 7, 'Europe/Paris')).toBe(
      '2027-03-31T09:00:00.000Z',
    )
    expect(postponeHomeDeadline('2027-03-24T00:00:00Z', 7, 'Europe/Paris')).toBe(
      '2027-03-31T00:00:00.000Z',
    )
  })

  it('refuses a postponement that would fall on a missing local time', () => {
    expect(postponeHomeDeadline('2027-03-21T01:30:00Z', 7, 'Europe/Paris')).toBeNull()
  })
})
