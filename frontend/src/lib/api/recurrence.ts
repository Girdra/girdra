import { json, query, request } from '@/lib/api/client'
import { activeWorkspaceId } from '@/lib/workspaceScope'

/** Jour de la semaine comme le serveur le compte : 0 = dimanche … 6 = samedi. */
export type RecurrenceWeekday = 0 | 1 | 2 | 3 | 4 | 5 | 6
export type RecurrenceFrequency = 'daily' | 'weekly' | 'monthly' | 'yearly'
/** `reuse_task` rouvre la même tâche à chaque échéance, `new_task` en crée une nouvelle. */
export type RecurrenceMode = 'reuse_task' | 'new_task'
/** L'item d'une récurrence : de quoi remplir la règle (liste, titre) sans copier d'autres données. */
export type RecurrenceTarget = {
  id: string
  listId: string
  title: string
  dueAt?: string
  workspaceId?: string
}
/** Place d'un jour dans le mois : 1 à 4, ou -1 pour le dernier (clés Go historiques). */
export type RecurrencePosition = { Ordinal: number; Weekday: RecurrenceWeekday }
export type RecurrenceInput = {
  frequency: RecurrenceFrequency
  interval: number
  weekdays?: RecurrenceWeekday[]
  dayOfMonth?: number
  position?: RecurrencePosition
  month?: number
  startAt: string
  endAt?: string
  maxCount?: number
  strategy?: RecurrenceMode
  triggerStatus?: string
  idempotencyKey?: string
}
export type RecurrenceRule = {
  id: string
  target: 'task' | 'invoice'
  targetId: string
  listId: string
  title: string
  frequency: RecurrenceFrequency
  interval: number
  weekdays: RecurrenceWeekday[]
  dayOfMonth: number
  position: RecurrencePosition | null
  month: number
  startAt: string
  endAt: string | null
  maxCount: number
  strategy: RecurrenceMode
  triggerStatus?: string
  paused: boolean
  version: number
  archivedAt: string | null
}
/** Les écritures répondent avec les clés Go historiques (`ID`, `TargetID`…) : on normalise. */
const ruleFromWire = (raw: Record<string, unknown>): RecurrenceRule => {
  const pick = <T>(camel: string, pascal: string, fallback: T): T =>
    ((raw[camel] ?? raw[pascal]) as T | undefined) ?? fallback
  return {
    id: pick('id', 'ID', ''),
    target: pick('target', 'Target', 'task'),
    targetId: pick('targetId', 'TargetID', ''),
    listId: pick('listId', 'ListID', ''),
    title: pick('title', 'Title', ''),
    frequency: pick('frequency', 'Frequency', 'daily'),
    interval: pick('interval', 'Interval', 1),
    weekdays: pick('weekdays', 'Weekdays', []) ?? [],
    dayOfMonth: pick('dayOfMonth', 'DayOfMonth', 0),
    position: pick('position', 'Position', null),
    month: pick('month', 'Month', 0),
    startAt: pick('startAt', 'StartAt', ''),
    endAt: pick('endAt', 'EndAt', null),
    maxCount: pick('maxCount', 'MaxCount', 0),
    strategy: pick('strategy', 'Strategy', 'new_task') || 'new_task',
    triggerStatus: pick('triggerStatus', 'TriggerStatus', ''),
    paused: pick('paused', 'Paused', false),
    version: pick('version', 'Version', 1),
    archivedAt: pick('archivedAt', 'ArchivedAt', null),
  }
}
export const listRecurrenceRules = async (targetId: string, archived = false) => {
  const rules = await request<Array<Record<string, unknown>>>(
    `/v1/recurrence-rules${query({ target: 'task', targetId, archived })}`,
  )
  return Array.isArray(rules) ? rules.map(ruleFromWire) : []
}
/** Corps d'une règle : l'item cible, son espace, son fuseau (UTC, comme les jours de l'éditeur). */
const recurrenceBody = (target: RecurrenceTarget, input: RecurrenceInput) => ({
  workspaceId: target.workspaceId ?? activeWorkspaceId.value,
  target: 'task',
  targetId: target.id,
  listId: target.listId,
  title: target.title,
  timezone: 'UTC',
  ...(input.strategy === 'reuse_task' ? { itemId: target.id } : {}),
  ...input,
})
/** Crée la règle d'un item, ou en enregistre une nouvelle version (`rule` fournie). */
export const saveRecurrenceRule = async (
  target: RecurrenceTarget,
  input: RecurrenceInput,
  rule?: RecurrenceRule,
) =>
  ruleFromWire(
    await request<Record<string, unknown>>(
      rule ? `/v1/recurrence-rules/${encodeURIComponent(rule.id)}` : '/v1/recurrence-rules',
      json(rule ? 'PUT' : 'POST', {
        ...recurrenceBody(target, input),
        ...(rule ? { paused: rule.paused, version: rule.version } : {}),
      }),
    ),
  )
export const changeRecurrenceRule = async (
  rule: RecurrenceRule,
  action: 'pause' | 'resume' | 'archive' | 'restore',
) =>
  ruleFromWire(
    await request<Record<string, unknown>>(
      `/v1/recurrence-rules/${encodeURIComponent(rule.id)}/${action}`,
      json('POST', { version: rule.version }),
    ),
  )
/** Prochaines occurrences d'un brouillon, calculées par le serveur (jamais par le client). */
export const previewRecurrence = async (
  target: RecurrenceTarget,
  input: RecurrenceInput,
  from?: string,
  count = 5,
) =>
  (
    await request<{ occurrences: string[] }>(
      '/v1/recurrence-rules/preview',
      json('POST', { rule: recurrenceBody(target, input), ...(from ? { from } : {}), count }),
    )
  ).occurrences ?? []
