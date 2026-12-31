import { describe, expect, it } from 'vitest'
import { APPS, findApp, pinnedApps, togglePinned } from './apps'

describe('apps', () => {
  it('declares GitHub as a built-in app with its sections', () => {
    const github = findApp('github')
    expect(github?.to).toBe('/apps/github')
    expect(github?.sections.map((section) => section.to)).toEqual([
      '/apps/github/pull-requests',
      '/apps/github/log',
      '/apps/github/connector',
    ])
    expect(new Set(APPS.map((app) => app.id)).size).toBe(APPS.length)
  })

  it('keeps the order of the pins and ignores the unknown apps', () => {
    expect(pinnedApps(['inconnue', 'github']).map((app) => app.id)).toEqual(['github'])
    expect(pinnedApps([])).toEqual([])
  })

  it('pins at the end of the rail and unpins without touching the others', () => {
    expect(togglePinned(['inconnue'], 'github')).toEqual(['inconnue', 'github'])
    expect(togglePinned(['inconnue', 'github'], 'github')).toEqual(['inconnue'])
  })
})
