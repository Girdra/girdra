import { describe, expect, it } from 'vitest'
import type { GirdraNotification } from '@/types/api'
import {
  eventMeta,
  groupNotifications,
  neighbourOf,
  notificationMenu,
  orderNotifications,
  relativeTime,
  snoozeChoices,
} from './inbox'

const notice = (id: string, createdAt: string, extra: Partial<GirdraNotification> = {}) =>
  ({
    id,
    type: 'mention',
    severity: 'info',
    title: id,
    body: '',
    createdAt,
    ...extra,
  }) as GirdraNotification
const noon = new Date(2026, 9, 14, 12, 0, 0) // mercredi 14 octobre 2026

describe('Inbox', () => {
  it('names the known events and keeps the others readable', () => {
    expect(eventMeta('mention').label).toBe('Mention')
    expect(eventMeta('comment.reply').label).toBe('Reply')
    expect(eventMeta('recurrence.due').label).toBe('Recurrence')
    expect(eventMeta('due.soon').label).toBe('Due date reminder')
    expect(eventMeta('autre.chose').label).toBe('Notification')
  })

  it('offers snooze times that make sense for the current time', () => {
    const choices = snoozeChoices(noon)
    expect(choices.map((choice) => choice.id)).toEqual(['hour', 'evening', 'tomorrow', 'monday'])
    expect(new Date(choices[1]!.until).getHours()).toBe(18)
    expect(new Date(choices[2]!.until).getDate()).toBe(15)
    expect(new Date(choices[3]!.until).getDay()).toBe(1)
    const night = snoozeChoices(new Date(2026, 9, 14, 20, 0, 0))
    expect(night.map((choice) => choice.id)).not.toContain('evening')
    // Monday suggests the next Monday, never today
    const monday = snoozeChoices(new Date(2026, 9, 12, 8, 0, 0))
    expect(new Date(monday.at(-1)!.until).getDate()).toBe(19)
  })

  it('adapts the menu to the tab and the read state', () => {
    const ids = (tab: Parameters<typeof notificationMenu>[1], read = false) =>
      notificationMenu(notice('a', '2026-10-14T10:00:00Z', read ? { readAt: 'x' } : {}), tab, noon)
        .filter((entry) => entry.kind !== 'separator')
        .map((entry) => entry.id)
    expect(ids('primary')).toEqual(['open', 'toggle-read', 'snooze', 'archive'])
    expect(ids('later')).toEqual(['open', 'toggle-read', 'archive'])
    expect(ids('cleared')).toEqual(['open', 'toggle-read', 'restore'])
    const read = notificationMenu(
      notice('a', '2026-10-14T10:00:00Z', { readAt: 'x' }),
      'primary',
      noon,
    )
    expect(read[1]).toMatchObject({ label: 'Mark as unread' })
  })

  it('sorts from newest to oldest or the reverse', () => {
    const list = [notice('old', '2026-10-01T10:00:00Z'), notice('new', '2026-10-10T10:00:00Z')]
    expect(orderNotifications(list, 'newest').map((entry) => entry.id)).toEqual(['new', 'old'])
    expect(orderNotifications(list, 'oldest').map((entry) => entry.id)).toEqual(['old', 'new'])
  })

  it('groups by date with Today and Yesterday, by context or not at all', () => {
    const list = [
      notice('a', new Date(2026, 9, 14, 9).toISOString(), {
        itemId: 'i1',
        context: { itemTitle: 'Cuisine' },
      }),
      notice('b', new Date(2026, 9, 13, 9).toISOString(), {
        itemId: 'i1',
        context: { itemTitle: 'Cuisine' },
      }),
      notice('c', new Date(2026, 8, 1, 9).toISOString()),
    ]
    expect(groupNotifications(list, 'date', noon).map((group) => group.label)).toEqual([
      'Today',
      'Yesterday',
      'September 1, 2026',
    ])
    const byContext = groupNotifications(list, 'context', noon)
    expect(byContext.map((group) => [group.label, group.items.length])).toEqual([
      ['Cuisine', 2],
      ['No context', 1],
    ])
    expect(groupNotifications(list, 'none', noon)).toHaveLength(1)
  })

  it('keeps the context: the neighbour takes the place of a handled notification', () => {
    const list = [notice('a', 'x'), notice('b', 'x'), notice('c', 'x')]
    expect(neighbourOf(list, 'a')).toBe('b')
    expect(neighbourOf(list, 'c')).toBe('b')
    expect(neighbourOf([notice('a', 'x')], 'a')).toBeUndefined()
    expect(neighbourOf(list, 'inconnue')).toBeUndefined()
  })

  it('tells the elapsed time simply', () => {
    const iso = (minutes: number) => new Date(noon.getTime() - minutes * 60_000).toISOString()
    expect(relativeTime(iso(0), noon)).toBe('just now')
    expect(relativeTime(iso(5), noon)).toBe('5 min. ago')
    expect(relativeTime(iso(180), noon)).toBe('3 hr. ago')
    expect(relativeTime(iso(60 * 30), noon)).toBe('yesterday')
    expect(relativeTime(iso(60 * 24 * 3), noon)).toBe('3 days ago')
  })
})
