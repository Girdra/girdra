import { externalUrl } from './externalUrl'
import type {
  CalendarAllDayReminder,
  CalendarTimedReminder,
  OrganizationFolder,
  OrganizationList,
  OrganizationSpace,
} from './api'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

/**
 * Reminders on offer, in line with the usual settings of calendars (day before at 9:00, 30 min
 * before).
 */
export const ALL_DAY_REMINDER_OPTIONS: { value: CalendarAllDayReminder; label: string }[] = [
  { value: 'none', label: t('reminder.none') },
  { value: 'same-day-9h', label: t('reminder.sameDay') },
  { value: 'day-before-9h', label: t('reminder.dayBefore9') },
  { value: 'week-before-9h', label: t('reminder.weekBefore9') },
]

export const TIMED_REMINDER_OPTIONS: { value: CalendarTimedReminder; label: string }[] = [
  { value: 'none', label: t('reminder.none') },
  { value: 'at-time', label: t('reminder.atTime') },
  { value: '15m', label: t('reminder.minutes15') },
  { value: '30m', label: t('reminder.minutes30') },
  { value: '1h', label: t('reminder.hour1') },
  { value: '1d', label: t('reminder.day1') },
]

export type CalendarListChoice = { id: string; label: string }
export type CalendarListGroup = { id: string; name: string; lists: CalendarListChoice[] }

const byOrder = <T extends { order?: number; name: string }>(a: T, b: T) =>
  (a.order ?? 0) - (b.order ?? 0) || compareText(a.name, b.name)

/**
 * Active lists grouped by space, in the order of the sidebar; the folder comes before the name of
 * the list. Lists without a known space form a last group.
 */
export function calendarGroups(
  lists: readonly OrganizationList[],
  spaces: readonly OrganizationSpace[],
  folders: readonly OrganizationFolder[],
): CalendarListGroup[] {
  const folderById = new Map(folders.map((folder) => [folder.id, folder]))
  const active = lists.filter((list) => !list.archivedAt)
  const choice = (list: OrganizationList): CalendarListChoice => {
    const folder = list.folderId ? folderById.get(list.folderId) : undefined
    return { id: list.id, label: folder ? `${folder.name} · ${list.name}` : list.name }
  }
  const sortLists = (values: OrganizationList[]) =>
    [...values]
      .sort((a, b) => {
        const fa = a.folderId ? folderById.get(a.folderId) : undefined
        const fb = b.folderId ? folderById.get(b.folderId) : undefined
        return (fa?.order ?? -1) - (fb?.order ?? -1) || byOrder(a, b)
      })
      .map(choice)

  const known = new Set(spaces.filter((space) => !space.archivedAt).map((space) => space.id))
  const groups: CalendarListGroup[] = [...spaces]
    .filter((space) => !space.archivedAt)
    .sort(byOrder)
    .map((space) => ({
      id: space.id,
      name: space.name,
      lists: sortLists(active.filter((list) => list.spaceId === space.id)),
    }))
    .filter((group) => group.lists.length > 0)

  const orphans = active.filter((list) => !list.spaceId || !known.has(list.spaceId))
  if (orphans.length)
    groups.push({ id: '', name: t('hierarchy.otherLists'), lists: sortLists(orphans) })
  return groups
}

/** One-click subscription links: webcal for Apple, adding pages of Google and Outlook. */
export function subscriptionLinks(url: string) {
  const safe = externalUrl(url)
  if (!safe) return null
  const webcal = safe.replace(/^https?:/, 'webcal:')
  return {
    webcal,
    google: `https://calendar.google.com/calendar/render?cid=${encodeURIComponent(webcal)}`,
    outlook: `https://outlook.live.com/calendar/0/addfromweb?url=${encodeURIComponent(safe)}&name=Girdra`,
  }
}
