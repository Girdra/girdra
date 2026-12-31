import { describe, expect, it } from 'vitest'
import { formatHomeDeadlineDate, homeDeadlineBucket, postponeHomeDeadline } from './homeDeadlines'

describe('échéances de l’accueil', () => {
  it('classe les instants par jour local et garde le jour des échéances historiques date-seule', () => {
    const now = new Date('2026-11-28T01:09:00Z')

    expect(homeDeadlineBucket('2026-11-28T23:30:00Z', now, 'Europe/Paris')).toBe('week')
    expect(homeDeadlineBucket('2026-11-28T00:00:00Z', now, 'Europe/Paris')).toBe('today')
    expect(formatHomeDeadlineDate('2026-11-28T23:30:00Z', 'Europe/Paris')).toContain('29 nov. 2026')
    expect(formatHomeDeadlineDate('2026-11-28T00:00:00Z', 'Europe/Paris')).toContain('28 nov. 2026')
  })

  it('groupe et affiche les échéances selon le jour local à Los Angeles et Auckland', () => {
    const dateOnly = '2026-07-15T00:00:00Z'
    const instant = '2026-11-28T23:30:00Z'
    const afterDateOnly = new Date('2026-07-16T12:00:00Z')
    const beforeInstant = new Date('2026-11-28T22:00:00Z')

    for (const timeZone of ['America/Los_Angeles', 'Pacific/Auckland']) {
      expect(homeDeadlineBucket(dateOnly, afterDateOnly, timeZone)).toBe('overdue')
      expect(formatHomeDeadlineDate(dateOnly, timeZone)).toContain('15 juil. 2026')
      expect(homeDeadlineBucket(instant, beforeInstant, timeZone)).toBe('today')
    }

    expect(formatHomeDeadlineDate(instant, 'America/Los_Angeles')).toContain('28 nov. 2026')
    expect(formatHomeDeadlineDate(instant, 'Pacific/Auckland')).toContain('29 nov. 2026')
  })

  it('reporte une échéance d’un nombre de jours calendaires en gardant l’heure locale', () => {
    expect(postponeHomeDeadline('2027-03-24T10:00:00Z', 7, 'Europe/Paris')).toBe(
      '2027-03-31T09:00:00.000Z',
    )
    expect(postponeHomeDeadline('2027-03-24T00:00:00Z', 7, 'Europe/Paris')).toBe(
      '2027-03-31T00:00:00.000Z',
    )
  })

  it('refuse un report qui tomberait sur une heure locale inexistante', () => {
    expect(postponeHomeDeadline('2027-03-21T01:30:00Z', 7, 'Europe/Paris')).toBeNull()
  })
})
