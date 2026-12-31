import type { ListStatus } from '@/lib/api'
import { t } from '@/i18n'

/** Icon shape of a status: each one stands out without its color. */
export type StatusKind = 'todo' | 'doing' | 'review' | 'done' | 'blocked' | 'later'

export const STATUS_KIND_LABEL: Record<StatusKind, string> = {
  todo: t('status.kind.todo'),
  doing: t('runs.state.running'),
  review: t('status.kind.review'),
  done: t('common.done'),
  blocked: t('status.kind.blocked'),
  later: t('inbox.tab.later'),
}

type StatusDefinition = { name: string; group?: ListStatus['group'] }

/**
 * Shape of a status of a list, from its group and its place in the workflow, whatever its name:
 * the active statuses fill up from the first (empty) to the last one of three or more (three quarters).
 */
export function statusKind(statuses: readonly StatusDefinition[], name = ''): StatusKind {
  const status = statuses.find((entry) => entry.name === name)
  if (!status?.group) return legacyStatusKind(name)
  if (status.group === 'done') return 'done'
  if (status.group === 'closed') return 'later'
  const active = statuses.filter((entry) => entry.group === 'active')
  const position = active.indexOf(status)
  if (position === 0) return 'todo'
  return active.length > 2 && position === active.length - 1 ? 'review' : 'doing'
}

/**
 * The only place that reads the meaning of a status from its name: old items and projected lists
 * carry statuses without any definition, hence without a group. Do not add names or translations:
 * a status defined by a list has a group.
 */
function legacyStatusKind(name: string): StatusKind {
  const label = name.toLowerCase()
  if (/bloqu|blocked|attente|waiting/.test(label)) return 'blocked'
  if (/revue|review|valid/.test(label)) return 'review'
  if (/cours|doing|progress|démarr|demarr/.test(label)) return 'doing'
  if (/plus tard|later|backlog|someday/.test(label)) return 'later'
  return 'todo'
}
