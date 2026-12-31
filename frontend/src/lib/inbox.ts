import type { Component } from 'vue'
import {
  AtSign,
  Bell,
  CalendarClock,
  Check,
  CircleDot,
  CirclePlus,
  Clock,
  Eye,
  ExternalLink,
  ListPlus,
  LockOpen,
  MessageSquare,
  Pencil,
  Reply,
  Repeat,
  RotateCcw,
  Share2,
  SlidersHorizontal,
  Smile,
  Trash2,
  UserRound,
} from '@lucide/vue'
import type { MenuEntry } from '@/lib/itemMenu'
import type { GirdraNotification, InboxPreferences, InboxTab } from '@/types/api'

export const INBOX_TABS: Array<{ id: InboxTab; label: string }> = [
  { id: 'primary', label: 'Principal' },
  { id: 'other', label: 'Autre' },
  { id: 'later', label: 'Plus tard' },
  { id: 'cleared', label: 'Effacé' },
  { id: 'all', label: 'Tout' },
]

type EventMeta = { label: string; icon: Component }

/** Événements connus de l'Inbox ; un type inconnu reste lisible avec une cloche. */
const EVENTS: Record<string, EventMeta> = {
  mention: { label: 'Mention', icon: AtSign },
  comment: { label: 'Commentaire', icon: MessageSquare },
  'comment.reply': { label: 'Réponse', icon: Reply },
  'comment.assigned': { label: 'Commentaire assigné', icon: MessageSquare },
  'task.assigned': { label: 'Assignation', icon: UserRound },
  'item.assigned': { label: 'Assignation', icon: UserRound },
  'assignee.changed': { label: 'Assignation modifiée', icon: UserRound },
  share: { label: 'Partage', icon: Share2 },
  reaction: { label: 'Réaction', icon: Smile },
  'item.created': { label: 'Nouvel élément', icon: CirclePlus },
  'status.changed': { label: 'Statut modifié', icon: CircleDot },
  'title.changed': { label: 'Titre modifié', icon: Pencil },
  'field.changed': { label: 'Champ modifié', icon: SlidersHorizontal },
  'subtask.created': { label: 'Sous-élément', icon: ListPlus },
  'follower.added': { label: 'Nouvel abonné', icon: Eye },
  'dependency.resolved': { label: 'Bloquant terminé', icon: LockOpen },
  'due.reminder': { label: 'Rappel d’échéance', icon: CalendarClock },
  'recurrence.due': { label: 'Récurrence', icon: Repeat },
}

export function eventMeta(type: string): EventMeta {
  return (
    EVENTS[type] ??
    (type.startsWith('due') ? EVENTS['due.reminder']! : undefined) ??
    (type.startsWith('recurrence') ? EVENTS['recurrence.due']! : undefined) ?? {
      label: 'Notification',
      icon: Bell,
    }
  )
}

const at = (base: Date, days: number, hour: number) => {
  const date = new Date(base)
  date.setDate(date.getDate() + days)
  date.setHours(hour, 0, 0, 0)
  return date
}

/** Échéances proposées pour reporter une notification ; « Ce soir » n'existe qu'avant 18 h. */
export function snoozeChoices(
  now = new Date(),
): Array<{ id: string; label: string; until: string }> {
  const choices = [
    { id: 'hour', label: 'Dans 1 heure', date: new Date(now.getTime() + 3_600_000) },
    ...(now.getHours() < 18 ? [{ id: 'evening', label: 'Ce soir', date: at(now, 0, 18) }] : []),
    { id: 'tomorrow', label: 'Demain matin', date: at(now, 1, 9) },
    { id: 'monday', label: 'Lundi prochain', date: at(now, (8 - now.getDay()) % 7 || 7, 9) },
  ]
  return choices.map(({ id, label, date }) => ({ id, label, until: date.toISOString() }))
}

/** Menu d'actions d'une notification (ligne de l'Inbox). */
export function notificationMenu(
  notification: GirdraNotification,
  tab: InboxTab,
  now = new Date(),
): MenuEntry[] {
  const cleared = tab === 'cleared'
  const entries: MenuEntry[] = [
    {
      kind: 'action',
      id: 'open',
      label: notification.route ? 'Ouvrir l’élément' : 'Voir le détail',
      icon: ExternalLink,
    },
    {
      kind: 'action',
      id: 'toggle-read',
      label: notification.readAt ? 'Marquer comme non lue' : 'Marquer comme lue',
      icon: Check,
    },
  ]
  if (!cleared && tab !== 'later') {
    entries.push({
      kind: 'sub',
      id: 'snooze',
      label: 'Plus tard',
      icon: Clock,
      options: snoozeChoices(now).map((choice) => ({
        id: `snooze:${choice.id}`,
        label: choice.label,
      })),
    })
  }
  entries.push({ kind: 'separator', id: 's1' })
  entries.push(
    cleared
      ? { kind: 'action', id: 'restore', label: 'Restaurer', icon: RotateCcw }
      : { kind: 'action', id: 'archive', label: 'Effacer', icon: Trash2, danger: true },
  )
  return entries
}

export const orderNotifications = (
  notifications: GirdraNotification[],
  sort: InboxPreferences['sort'],
) =>
  [...notifications].sort(
    (a, b) => (sort === 'newest' ? -1 : 1) * (Date.parse(a.createdAt) - Date.parse(b.createdAt)),
  )

export type NotificationGroup = { key: string; label: string; items: GirdraNotification[] }

const dayKey = (date: Date) => `${date.getFullYear()}-${date.getMonth() + 1}-${date.getDate()}`

function dayLabel(iso: string, now: Date) {
  const date = new Date(iso)
  if (dayKey(date) === dayKey(now)) return 'Aujourd’hui'
  const yesterday = new Date(now)
  yesterday.setDate(now.getDate() - 1)
  if (dayKey(date) === dayKey(yesterday)) return 'Hier'
  return new Intl.DateTimeFormat('fr-FR', { dateStyle: 'long' }).format(date)
}

/** Regroupe des notifications déjà triées, par date, par contexte (l'élément) ou pas du tout. */
export function groupNotifications(
  ordered: GirdraNotification[],
  groupBy: InboxPreferences['groupBy'],
  now = new Date(),
): NotificationGroup[] {
  if (groupBy === 'none') return [{ key: 'all', label: '', items: ordered }]
  const groups = new Map<string, NotificationGroup>()
  for (const notification of ordered) {
    const label =
      groupBy === 'context'
        ? notification.context?.itemTitle || (notification.itemId ? 'Élément' : 'Sans contexte')
        : dayLabel(notification.createdAt, now)
    const key = groupBy === 'context' ? `${notification.itemId ?? ''}|${label}` : label
    const group = groups.get(key) ?? { key, label, items: [] }
    group.items.push(notification)
    groups.set(key, group)
  }
  return [...groups.values()]
}

/** Notification à sélectionner une fois `id` sorti de la liste : la suivante, sinon la précédente. */
export function neighbourOf(ordered: GirdraNotification[], id: string): string | undefined {
  const index = ordered.findIndex((entry) => entry.id === id)
  if (index < 0) return undefined
  return (ordered[index + 1] ?? ordered[index - 1])?.id
}

/** « il y a 5 min », « hier », sinon la date : une lecture rapide dans la liste. */
export function relativeTime(iso: string, now = new Date()): string {
  const seconds = Math.round((now.getTime() - Date.parse(iso)) / 1000)
  if (seconds < 60) return 'à l’instant'
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `il y a ${minutes} min`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `il y a ${hours} h`
  const days = Math.floor(hours / 24)
  if (days === 1) return 'hier'
  if (days < 7) return `il y a ${days} j`
  return new Intl.DateTimeFormat('fr-FR', { day: 'numeric', month: 'short' }).format(new Date(iso))
}
