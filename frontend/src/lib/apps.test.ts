import { describe, expect, it } from 'vitest'
import { APPS, findApp, pinnedApps, togglePinned } from './apps'

describe('apps', () => {
  it('déclare GitHub comme app intégrée avec ses sections', () => {
    const github = findApp('github')
    expect(github?.to).toBe('/apps/github')
    expect(github?.sections.map((section) => section.to)).toEqual([
      '/apps/github/pull-requests',
      '/apps/github/journal',
      '/apps/github/connecteur',
    ])
    expect(new Set(APPS.map((app) => app.id)).size).toBe(APPS.length)
  })

  it('garde l’ordre des épingles et ignore les apps inconnues', () => {
    expect(pinnedApps(['inconnue', 'github']).map((app) => app.id)).toEqual(['github'])
    expect(pinnedApps([])).toEqual([])
  })

  it('épingle en fin de rail et désépingle sans toucher aux autres', () => {
    expect(togglePinned(['inconnue'], 'github')).toEqual(['inconnue', 'github'])
    expect(togglePinned(['inconnue', 'github'], 'github')).toEqual(['inconnue'])
  })
})
