import { externalUrl } from './externalUrl'
import type {
  CalendarAllDayReminder,
  CalendarTimedReminder,
  OrganizationFolder,
  OrganizationList,
  OrganizationSpace,
} from './api'

/** Rappels proposés, alignés sur les réglages habituels des agendas (veille à 9 h, 30 min avant). */
export const ALL_DAY_REMINDER_OPTIONS: { value: CalendarAllDayReminder; label: string }[] = [
  { value: 'none', label: 'Aucun rappel' },
  { value: 'same-day-9h', label: 'Le jour même à 9 h' },
  { value: 'day-before-9h', label: 'La veille à 9 h' },
  { value: 'week-before-9h', label: 'Une semaine avant à 9 h' },
]

export const TIMED_REMINDER_OPTIONS: { value: CalendarTimedReminder; label: string }[] = [
  { value: 'none', label: 'Aucun rappel' },
  { value: 'at-time', label: 'À l’heure de l’échéance' },
  { value: '15m', label: '15 minutes avant' },
  { value: '30m', label: '30 minutes avant' },
  { value: '1h', label: '1 heure avant' },
  { value: '1d', label: '1 jour avant' },
]

export type CalendarListChoice = { id: string; label: string }
export type CalendarListGroup = { id: string; name: string; lists: CalendarListChoice[] }

const byOrder = <T extends { order?: number; name: string }>(a: T, b: T) =>
  (a.order ?? 0) - (b.order ?? 0) || a.name.localeCompare(b.name, 'fr')

/**
 * Listes actives regroupées par espace, dans l'ordre de la barre latérale ; le dossier préfixe
 * le nom de la liste. Les listes sans espace connu forment un dernier groupe.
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
  if (orphans.length) groups.push({ id: '', name: 'Autres listes', lists: sortLists(orphans) })
  return groups
}

/** Liens d'abonnement en un clic : webcal pour Apple, pages d'ajout de Google et Outlook. */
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
