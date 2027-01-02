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
} from '@/components/icons'
import type { MenuEntry } from '@/lib/itemMenu'
import type { GirdraNotification, InboxPreferences, InboxTab } from '@/types/api'
import { t } from '@/i18n'
import { formatDate, formatRelative } from '@/i18n/format'

export const INBOX_TABS: Array<{ id: InboxTab; label: string }> = [
  { id: 'primary', label: t('inbox.tab.primary') },
  { id: 'other', label: t('inbox.tab.other') },
  { id: 'later', label: t('inbox.tab.later') },
  { id: 'cleared', label: t('inbox.tab.cleared') },
  { id: 'all', label: t('panel.all') },
]

type EventMeta = { label: string; icon: Component }

/** Known Inbox events; an unknown type stays readable with a bell. */
const EVENTS: Record<string, EventMeta> = {
  mention: { label: t('inbox.type.mention'), icon: AtSign },
  comment: { label: t('panel.comment'), icon: MessageSquare },
  'comment.reply': { label: t('inbox.type.reply'), icon: Reply },
  'comment.assigned': { label: t('inbox.type.assignedComment'), icon: MessageSquare },
  'task.assigned': { label: t('inbox.type.assignment'), icon: UserRound },
  'item.assigned': { label: t('inbox.type.assignment'), icon: UserRound },
  'assignee.changed': { label: t('inbox.type.assignmentChanged'), icon: UserRound },
  share: { label: t('inbox.type.share'), icon: Share2 },
  reaction: { label: t('inbox.type.reaction'), icon: Smile },
  'item.created': { label: t('nav.newItem.title'), icon: CirclePlus },
  'status.changed': { label: t('inbox.type.statusChanged'), icon: CircleDot },
  'title.changed': { label: t('inbox.type.titleChanged'), icon: Pencil },
  'field.changed': { label: t('inbox.type.fieldChanged'), icon: SlidersHorizontal },
  'subtask.created': { label: t('links.subitem'), icon: ListPlus },
  'follower.added': { label: t('inbox.type.newFollower'), icon: Eye },
  'dependency.resolved': { label: t('inbox.type.blockerDone'), icon: LockOpen },
  'due.reminder': { label: t('inbox.type.dueReminder'), icon: CalendarClock },
  'recurrence.due': { label: t('recurrence.title'), icon: Repeat },
}

export function eventMeta(type: string): EventMeta {
  return (
    EVENTS[type] ??
    (type.startsWith('due') ? EVENTS['due.reminder']! : undefined) ??
    (type.startsWith('recurrence') ? EVENTS['recurrence.due']! : undefined) ?? {
      label: t('inbox.notification'),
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

/** Times suggested to snooze a notification; “This evening” only exists before 18:00. */
export function snoozeChoices(
  now = new Date(),
): Array<{ id: string; label: string; until: string }> {
  const choices = [
    { id: 'hour', label: t('inbox.snooze.hour'), date: new Date(now.getTime() + 3_600_000) },
    ...(now.getHours() < 18
      ? [{ id: 'evening', label: t('inbox.snooze.evening'), date: at(now, 0, 18) }]
      : []),
    { id: 'tomorrow', label: t('inbox.snooze.tomorrow'), date: at(now, 1, 9) },
    {
      id: 'monday',
      label: t('inbox.snooze.monday'),
      date: at(now, (8 - now.getDay()) % 7 || 7, 9),
    },
  ]
  return choices.map(({ id, label, date }) => ({ id, label, until: date.toISOString() }))
}

/** Actions menu of a notification (Inbox row). */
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
      label: notification.route ? t('inbox.pane.open') : t('inbox.seeDetails'),
      icon: ExternalLink,
    },
    {
      kind: 'action',
      id: 'toggle-read',
      label: notification.readAt ? t('inbox.row.markUnread') : t('inbox.row.markRead'),
      icon: Check,
    },
  ]
  if (!cleared && tab !== 'later') {
    entries.push({
      kind: 'sub',
      id: 'snooze',
      label: t('inbox.tab.later'),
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
      ? { kind: 'action', id: 'restore', label: t('common.restore'), icon: RotateCcw }
      : { kind: 'action', id: 'archive', label: t('common.clear'), icon: Trash2, danger: true },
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
  if (dayKey(date) === dayKey(now)) return t('date.today')
  const yesterday = new Date(now)
  yesterday.setDate(now.getDate() - 1)
  if (dayKey(date) === dayKey(yesterday)) return t('date.yesterday')
  return formatDate(date, { dateStyle: 'long' })
}

/** Groups notifications that are already sorted, by date, by context (the item) or not at all. */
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
        ? notification.context?.itemTitle ||
          (notification.itemId ? t('common.item') : t('inbox.noContext'))
        : dayLabel(notification.createdAt, now)
    const key = groupBy === 'context' ? `${notification.itemId ?? ''}|${label}` : label
    const group = groups.get(key) ?? { key, label, items: [] }
    group.items.push(notification)
    groups.set(key, group)
  }
  return [...groups.values()]
}

/** Notification to select once `id` has left the list: the next one, otherwise the previous one. */
export function neighbourOf(ordered: GirdraNotification[], id: string): string | undefined {
  const index = ordered.findIndex((entry) => entry.id === id)
  if (index < 0) return undefined
  return (ordered[index + 1] ?? ordered[index - 1])?.id
}

/** “5 min ago”, “yesterday”, otherwise the date: a quick read in the list. */
export function relativeTime(iso: string, now = new Date()): string {
  const seconds = Math.round((now.getTime() - Date.parse(iso)) / 1000)
  if (seconds < 60) return t('inbox.justNow')
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return formatRelative(-minutes, 'minute', 'short')
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return formatRelative(-hours, 'hour', 'short')
  const days = Math.floor(hours / 24)
  if (days < 7) return formatRelative(-days, 'day', 'short')
  return formatDate(iso, { day: 'numeric', month: 'short' })
}
