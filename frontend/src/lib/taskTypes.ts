import type { Component } from 'vue'
import {
  Bug,
  CalendarClock,
  CircleCheck,
  FileText,
  Flag,
  Home,
  Lightbulb,
  Rocket,
  ShoppingCart,
  Star,
  Tag,
  Users,
  Wallet,
  Wrench,
} from '@/components/icons'
import type { TaskType } from '@/lib/api'
import { fold } from '@/lib/search'
import { toneOf, type Tone } from '@/lib/tones'
import { t } from '@/i18n'

export const BASE_TASK_TYPE_NAME = 'task'

export function defaultTaskTypeName(types: TaskType[]): string {
  const active = types.filter((type) => type.active && !type.archivedAt)
  return active.find((type) => type.defaultForLists)?.name ?? active[0]?.name ?? BASE_TASK_TYPE_NAME
}

/** Icons offered for an item type; the saved value is the name in lower case. */
export const TYPE_ICONS: Array<{ name: string; label: string; component: Component }> = [
  { name: 'check', label: t('icon.task'), component: CircleCheck },
  { name: 'bug', label: t('icon.bug'), component: Bug },
  { name: 'rocket', label: t('icon.milestone'), component: Rocket },
  { name: 'file-text', label: t('attachments.document'), component: FileText },
  { name: 'wrench', label: t('icon.maintenance'), component: Wrench },
  { name: 'shopping-cart', label: t('icon.purchase'), component: ShoppingCart },
  { name: 'wallet', label: t('icon.budget'), component: Wallet },
  { name: 'calendar', label: t('icon.reminder'), component: CalendarClock },
  { name: 'lightbulb', label: t('icon.idea'), component: Lightbulb },
  { name: 'users', label: t('icon.people'), component: Users },
  { name: 'home', label: t('icon.housing'), component: Home },
  { name: 'flag', label: t('icon.flag'), component: Flag },
  { name: 'star', label: t('icon.star'), component: Star },
  { name: 'tag', label: t('icon.tag'), component: Tag },
]

export const typeIconComponent = (name?: string): Component =>
  TYPE_ICONS.find((entry) => entry.name === name)?.component ?? Tag

/**
 * The configured type that matches the name carried by an item (without regard to case or accents).
 */
export function findTaskType(types: TaskType[], name: string): TaskType | undefined {
  const wanted = fold(name.trim())
  return wanted ? types.find((type) => fold(type.name) === wanted) : undefined
}

/** The base type is a stored value: it has a name for people even when nobody configured it. */
const baseLabel = (name: string) =>
  name === BASE_TASK_TYPE_NAME ? t('itemType.starter.task') : name

export type TypeStyle = { label: string; icon: Component; tone: Tone }

/** Label, icon and tone of a type; a free name without a configured type stays readable. */
export function typeStyle(types: TaskType[], name: string): TypeStyle {
  const type = findTaskType(types, name)
  return {
    label: type?.singularName || type?.name || baseLabel(name),
    icon: typeIconComponent(type?.icon),
    tone: toneOf(type?.color) ?? 'slate',
  }
}

/** Types offered for a list: the active types, then the free names already carried by its items. */
export function typeChoices(types: TaskType[], used: string[]): string[] {
  const names = types.filter((type) => type.active && !type.archivedAt).map((type) => type.name)
  const known = new Set(names.map((name) => fold(name)))
  const extra: string[] = []
  for (const name of used) {
    if (!name || known.has(fold(name))) continue
    known.add(fold(name))
    extra.push(name)
  }
  return [...names, ...extra]
}

/** Status suggested for a new item of the type, if it exists in the list. */
export function defaultStatusFor(
  types: TaskType[],
  typeName: string,
  listStatuses: Array<{ name: string }>,
): string {
  const wanted = findTaskType(types, typeName)?.statuses[0]
  return wanted && listStatuses.some((status) => status.name === wanted) ? wanted : ''
}

/** A list field belongs to the type when its name is among the fields associated with the type. */
export const belongsToType = (type: TaskType | undefined, fieldName: string): boolean =>
  Boolean(type?.fields.some((entry) => fold(entry) === fold(fieldName)))
