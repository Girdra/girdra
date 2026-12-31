import { describe, expect, it } from 'vitest'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from './api'
import { findApp } from './apps'
import { calendarGroups, subscriptionLinks } from './calendarApp'

const list = (value: Partial<OrganizationList> & { id: string; name: string }) =>
  ({
    ownerId: 'me',
    description: '',
    domain: '',
    icon: '',
    color: '',
    visibility: 'private',
    commands: [],
    version: 1,
    ...value,
  }) as OrganizationList
const space = (id: string, name: string, order: number, archivedAt?: string) =>
  ({
    id,
    name,
    order,
    ownerId: 'me',
    description: '',
    icon: '',
    color: '',
    version: 1,
    archivedAt,
  }) as OrganizationSpace
const folder = (id: string, spaceId: string, name: string, order: number) =>
  ({
    id,
    spaceId,
    name,
    order,
    ownerId: 'me',
    icon: '',
    color: '',
    version: 1,
  }) as OrganizationFolder

describe('app Calendrier', () => {
  it('est déclarée dans le catalogue des apps', () => {
    expect(findApp('calendrier')?.to).toBe('/apps/calendrier')
  })

  it('regroupe les listes actives par espace, dans l’ordre de la barre latérale', () => {
    const groups = calendarGroups(
      [
        list({ id: 'b', name: 'Travaux', spaceId: 'maison', folderId: 'f', order: 2 }),
        list({ id: 'a', name: 'Courses', spaceId: 'maison', order: 1 }),
        list({ id: 'x', name: 'Archivée', spaceId: 'maison', archivedAt: '2026-01-01' }),
        list({ id: 'p', name: 'Girdra', spaceId: 'projets' }),
        list({ id: 'o', name: 'Orpheline', spaceId: 'ancien' }),
      ],
      [
        space('projets', 'Projets', 2),
        space('maison', 'Maison', 1),
        space('ancien', 'Ancien', 0, '2026-01-01'),
      ],
      [folder('f', 'maison', 'Chantier', 0)],
    )

    expect(groups.map((group) => [group.name, group.lists.map((value) => value.label)])).toEqual([
      ['Maison', ['Courses', 'Chantier · Travaux']],
      ['Projets', ['Girdra']],
      ['Autres listes', ['Orpheline']],
    ])
  })

  it('prépare les liens d’abonnement webcal, Google et Outlook', () => {
    const links = subscriptionLinks('https://maison.example/api/calendar/hcal_x.ics')
    if (!links) throw new Error('Lien de calendrier invalide')
    expect(links.webcal).toBe('webcal://maison.example/api/calendar/hcal_x.ics')
    expect(links.google).toBe(
      'https://calendar.google.com/calendar/render?cid=webcal%3A%2F%2Fmaison.example%2Fapi%2Fcalendar%2Fhcal_x.ics',
    )
    expect(links.outlook).toContain(
      encodeURIComponent('https://maison.example/api/calendar/hcal_x.ics'),
    )
  })
})
