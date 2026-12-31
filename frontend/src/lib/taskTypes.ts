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
} from '@lucide/vue'
import type { TaskType } from '@/lib/api'
import { fold } from '@/lib/search'
import { toneOf, type Tone } from '@/lib/tones'

export const BASE_TASK_TYPE_NAME = 'task'

export function defaultTaskTypeName(types: TaskType[]): string {
  const active = types.filter((type) => type.active && !type.archivedAt)
  return active.find((type) => type.defaultForLists)?.name ?? active[0]?.name ?? BASE_TASK_TYPE_NAME
}

/** Icônes proposées à un type de tâche ; la valeur enregistrée est le nom en minuscules. */
export const TYPE_ICONS: Array<{ name: string; label: string; component: Component }> = [
  { name: 'check', label: 'Tâche', component: CircleCheck },
  { name: 'bug', label: 'Bug', component: Bug },
  { name: 'rocket', label: 'Jalon', component: Rocket },
  { name: 'file-text', label: 'Document', component: FileText },
  { name: 'wrench', label: 'Entretien', component: Wrench },
  { name: 'shopping-cart', label: 'Achat', component: ShoppingCart },
  { name: 'wallet', label: 'Budget', component: Wallet },
  { name: 'calendar', label: 'Rappel', component: CalendarClock },
  { name: 'lightbulb', label: 'Idée', component: Lightbulb },
  { name: 'users', label: 'Personnes', component: Users },
  { name: 'home', label: 'Logement', component: Home },
  { name: 'flag', label: 'Drapeau', component: Flag },
  { name: 'star', label: 'Étoile', component: Star },
  { name: 'tag', label: 'Étiquette', component: Tag },
]

export const typeIconComponent = (name?: string): Component =>
  TYPE_ICONS.find((entry) => entry.name === name)?.component ?? Tag

/** Le type configuré qui correspond au nom porté par un item (sans tenir compte de la casse ni des accents). */
export function findTaskType(types: TaskType[], name: string): TaskType | undefined {
  const wanted = fold(name.trim())
  return wanted ? types.find((type) => fold(type.name) === wanted) : undefined
}

export type TypeStyle = { label: string; icon: Component; tone: Tone }

/** Libellé, icône et teinte d'un type ; un nom libre sans type configuré reste lisible. */
export function typeStyle(types: TaskType[], name: string): TypeStyle {
  const type = findTaskType(types, name)
  return {
    label: type?.singularName || type?.name || name,
    icon: typeIconComponent(type?.icon),
    tone: toneOf(type?.color) ?? 'slate',
  }
}

/** Types proposés pour une liste : les types actifs, puis les noms libres déjà portés par ses items. */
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

/** Statut proposé à un nouvel item du type, s'il existe dans la liste. */
export function defaultStatusFor(
  types: TaskType[],
  typeName: string,
  listStatuses: Array<{ name: string }>,
): string {
  const wanted = findTaskType(types, typeName)?.statuses[0]
  return wanted && listStatuses.some((status) => status.name === wanted) ? wanted : ''
}

/** Un champ de liste appartient au type quand son nom figure dans les champs associés du type. */
export const belongsToType = (type: TaskType | undefined, fieldName: string): boolean =>
  Boolean(type?.fields.some((entry) => fold(entry) === fold(fieldName)))
