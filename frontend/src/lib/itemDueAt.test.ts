import { describe, expect, it } from 'vitest'
import { dueAtFromInputValue, dueAtInputValue } from './itemDueAt'

describe('échéances des items', () => {
  it('préserve une date historique à minuit UTC et permet son effacement', () => {
    expect(dueAtInputValue('2027-01-02T00:00:00Z', 'America/Los_Angeles')).toBe('2027-01-02T00:00')
    expect(dueAtFromInputValue('2027-01-02T00:00', 'America/Los_Angeles')).toBe(
      '2027-01-02T00:00:00Z',
    )
    expect(dueAtFromInputValue('')).toBeUndefined()
  })

  it('garde une date seule au même jour à Los Angeles et Auckland', () => {
    const dueAt = '2026-07-15T00:00:00Z'

    for (const timeZone of ['America/Los_Angeles', 'Pacific/Auckland']) {
      expect(dueAtInputValue(dueAt, timeZone)).toBe('2026-07-15T00:00')
      expect(dueAtFromInputValue('2026-07-15T00:00', timeZone)).toBe('2026-07-15T00:00:00Z')
    }
  })

  it('convertit un horaire local vers UTC et le relit sans décalage', () => {
    const utc = dueAtFromInputValue('2027-01-02T09:30', 'America/Los_Angeles')
    expect(utc).toBe('2027-01-02T17:30:00.000Z')
    if (utc === null || utc === undefined) throw new Error('conversion UTC absente')
    expect(dueAtInputValue(utc, 'America/Los_Angeles')).toBe('2027-01-02T09:30')
  })

  it('affiche un même instant au jour et à l’heure locaux à Los Angeles et Auckland', () => {
    const dueAt = '2026-11-28T23:30:00Z'

    expect(dueAtInputValue(dueAt, 'America/Los_Angeles')).toBe('2026-11-28T15:30')
    expect(dueAtInputValue(dueAt, 'Pacific/Auckland')).toBe('2026-11-29T12:30')
  })

  it('gère les horaires valides de part et d’autre du passage à l’heure d’été', () => {
    expect(dueAtFromInputValue('2027-03-14T01:30', 'America/New_York')).toBe(
      '2027-03-14T06:30:00.000Z',
    )
    expect(dueAtFromInputValue('2027-03-14T03:30', 'America/New_York')).toBe(
      '2027-03-14T07:30:00.000Z',
    )
    expect(dueAtFromInputValue('2027-03-14T02:30', 'America/New_York')).toBeNull()
  })

  it('affiche les instants après le retour à l’heure standard dans le fuseau local', () => {
    expect(dueAtInputValue('2027-11-07T06:30:00Z', 'America/New_York')).toBe('2027-11-07T01:30')
    expect(dueAtFromInputValue('2027-11-07T01:30', 'America/New_York')).toBeNull()
  })
})
