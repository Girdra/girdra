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

describe('Calendar app', () => {
  it('is declared in the catalog of apps', () => {
    expect(findApp('calendrier')?.to).toBe('/apps/calendar')
  })

  it('groups the active lists by space, in the order of the sidebar', () => {
    const groups = calendarGroups(
      [
        list({ id: 'b', name: 'Works', spaceId: 'home', folderId: 'f', order: 2 }),
        list({ id: 'a', name: 'Groceries', spaceId: 'home', order: 1 }),
        list({ id: 'x', name: 'Archived', spaceId: 'home', archivedAt: '2026-01-01' }),
        list({ id: 'p', name: 'Girdra', spaceId: 'projets' }),
        list({ id: 'o', name: 'Orphan', spaceId: 'ancien' }),
      ],
      [
        space('projets', 'Projects', 2),
        space('home', 'Home', 1),
        space('ancien', 'Old', 0, '2026-01-01'),
      ],
      [folder('f', 'home', 'Building site', 0)],
    )

    expect(groups.map((group) => [group.name, group.lists.map((value) => value.label)])).toEqual([
      ['Home', ['Groceries', 'Building site · Works']],
      ['Projects', ['Girdra']],
      ['Other lists', ['Orphan']],
    ])
  })

  it('prepares the webcal, Google and Outlook subscription links', () => {
    const links = subscriptionLinks('https://home.example/api/calendar/hcal_x.ics')
    if (!links) throw new Error('Invalid calendar link')
    expect(links.webcal).toBe('webcal://home.example/api/calendar/hcal_x.ics')
    expect(links.google).toBe(
      'https://calendar.google.com/calendar/render?cid=webcal%3A%2F%2Fhome.example%2Fapi%2Fcalendar%2Fhcal_x.ics',
    )
    expect(links.outlook).toContain(
      encodeURIComponent('https://home.example/api/calendar/hcal_x.ics'),
    )
  })
})
