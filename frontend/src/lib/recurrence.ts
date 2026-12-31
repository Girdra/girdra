import type {
  RecurrenceFrequency,
  RecurrenceInput,
  RecurrenceMode,
  RecurrenceRule,
  RecurrenceWeekday,
} from '@/lib/api'

/**
 * Formulaire de récurrence : il ne fait que traduire des choix en règle serveur et une règle en
 * phrase. Les échéances elles-mêmes viennent toujours du serveur (`previewRecurrence`).
 */
export type RecurrenceForm = {
  frequency: RecurrenceFrequency
  interval: number
  weekdays: RecurrenceWeekday[]
  /** Mois et année : un jour du mois (`day`) ou le n-ième jour de semaine (`position`). */
  by: 'day' | 'position'
  dayOfMonth: number
  ordinal: number
  positionWeekday: RecurrenceWeekday
  month: number
  /** Jour de départ (UTC), `AAAA-MM-JJ`. */
  start: string
  end: 'never' | 'date' | 'count'
  endDate: string
  count: number
  /** Vide tant que la personne n'a pas choisi : le choix est explicite. */
  mode: RecurrenceMode | ''
  triggerStatus: string
}

export const WEEKDAY_ORDER: RecurrenceWeekday[] = [1, 2, 3, 4, 5, 6, 0]
export const WEEKDAY_LABEL: Record<RecurrenceWeekday, string> = {
  0: 'dimanche',
  1: 'lundi',
  2: 'mardi',
  3: 'mercredi',
  4: 'jeudi',
  5: 'vendredi',
  6: 'samedi',
}
export const MONTH_LABEL = [
  'janvier',
  'février',
  'mars',
  'avril',
  'mai',
  'juin',
  'juillet',
  'août',
  'septembre',
  'octobre',
  'novembre',
  'décembre',
]
export const ORDINALS: Array<{ value: number; label: string }> = [
  { value: 1, label: 'premier' },
  { value: 2, label: 'deuxième' },
  { value: 3, label: 'troisième' },
  { value: 4, label: 'quatrième' },
  { value: -1, label: 'dernier' },
]
export const MODES: Array<{ mode: RecurrenceMode; label: string; help: string }> = [
  {
    mode: 'reuse_task',
    label: 'Réutiliser la tâche',
    help: 'La même tâche est rouverte à chaque échéance : une seule tâche, tout son historique reste au même endroit.',
  },
  {
    mode: 'new_task',
    label: 'Créer une nouvelle tâche',
    help: 'Chaque échéance crée une tâche distincte : la précédente reste terminée telle quelle.',
  },
]
export const UNIT_LABEL: Record<RecurrenceFrequency, [string, string]> = {
  daily: ['jour', 'jours'],
  weekly: ['semaine', 'semaines'],
  monthly: ['mois', 'mois'],
  yearly: ['année', 'ans'],
}

/** Jour `AAAA-MM-JJ` d'un instant ISO (UTC). */
export const dayOf = (iso?: string | null) => (iso ? iso.slice(0, 10) : '')

const pad = (value: number) => String(value).padStart(2, '0')

/** Jour courant au format `AAAA-MM-JJ`, en UTC comme le serveur. */
export function todayUtc(now = new Date()) {
  return `${now.getUTCFullYear()}-${pad(now.getUTCMonth() + 1)}-${pad(now.getUTCDate())}`
}

export function emptyForm(start = todayUtc()): RecurrenceForm {
  const date = new Date(`${start}T00:00:00Z`)
  return {
    frequency: 'weekly',
    interval: 1,
    weekdays: [date.getUTCDay() as RecurrenceWeekday],
    by: 'day',
    dayOfMonth: date.getUTCDate(),
    ordinal: 1,
    positionWeekday: date.getUTCDay() as RecurrenceWeekday,
    month: date.getUTCMonth() + 1,
    start,
    end: 'never',
    endDate: '',
    count: 10,
    mode: '',
    triggerStatus: '',
  }
}

export function formFromRule(rule: RecurrenceRule): RecurrenceForm {
  const base = emptyForm(dayOf(rule.startAt))
  return {
    ...base,
    frequency: rule.frequency,
    interval: rule.interval,
    weekdays: rule.weekdays.length ? [...rule.weekdays] : base.weekdays,
    by: rule.position ? 'position' : 'day',
    dayOfMonth: rule.dayOfMonth || base.dayOfMonth,
    ordinal: rule.position?.Ordinal ?? base.ordinal,
    positionWeekday: rule.position?.Weekday ?? base.positionWeekday,
    month: rule.month || base.month,
    end: rule.endAt ? 'date' : rule.maxCount > 0 ? 'count' : 'never',
    endDate: dayOf(rule.endAt),
    count: rule.maxCount || base.count,
    mode: rule.strategy,
    triggerStatus: rule.triggerStatus ?? '',
  }
}

/** Règle envoyée au serveur ; seuls les sélecteurs de la fréquence choisie sont transmis. */
export function ruleInputFromForm(form: RecurrenceForm): RecurrenceInput {
  const input: RecurrenceInput = {
    frequency: form.frequency,
    interval: Math.max(1, Math.trunc(form.interval) || 1),
    startAt: `${form.start}T00:00:00Z`,
  }
  if (form.frequency === 'weekly') input.weekdays = [...form.weekdays].sort(byWeek)
  if (form.frequency === 'monthly' || form.frequency === 'yearly') {
    if (form.by === 'position') {
      input.position = { Ordinal: form.ordinal, Weekday: form.positionWeekday }
    } else input.dayOfMonth = form.dayOfMonth
  }
  if (form.frequency === 'yearly') input.month = form.month
  if (form.end === 'date' && form.endDate) input.endAt = `${form.endDate}T00:00:00Z`
  if (form.end === 'count') input.maxCount = Math.max(1, Math.trunc(form.count) || 1)
  if (form.mode) input.strategy = form.mode
  if (form.mode === 'new_task' && form.triggerStatus) input.triggerStatus = form.triggerStatus
  return input
}

const byWeek = (a: RecurrenceWeekday, b: RecurrenceWeekday) =>
  WEEKDAY_ORDER.indexOf(a) - WEEKDAY_ORDER.indexOf(b)

/** Pourquoi le formulaire ne peut pas être enregistré, ou `undefined`. */
export function formProblem(form: RecurrenceForm): string | undefined {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(form.start)) return 'Choisissez le jour de départ.'
  if (form.interval < 1 || !Number.isFinite(form.interval))
    return 'L’intervalle doit être au moins 1.'
  if (form.frequency === 'weekly' && !form.weekdays.length) return 'Choisissez au moins un jour.'
  if (form.end === 'date') {
    if (!form.endDate) return 'Choisissez la date de fin.'
    if (form.endDate <= form.start) return 'La fin doit être après le départ.'
  }
  if (form.end === 'count' && form.count < 1) return 'Le nombre d’occurrences doit être au moins 1.'
  if (!form.mode) return 'Choisissez ce que devient la tâche à chaque échéance.'
  return undefined
}

const joinList = (items: string[]) =>
  items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} et ${items.at(-1)}`

/** Phrase lisible de la règle ; le détail des dates reste celui du serveur. */
export function describeRecurrence(
  rule: Pick<
    RecurrenceInput,
    | 'frequency'
    | 'interval'
    | 'weekdays'
    | 'dayOfMonth'
    | 'position'
    | 'month'
    | 'endAt'
    | 'maxCount'
  >,
): string {
  const n = rule.interval
  const every = (unit: RecurrenceFrequency, feminine = false) =>
    n === 1
      ? `${feminine ? 'Chaque' : 'Chaque'} ${UNIT_LABEL[unit][0]}`
      : `${feminine ? 'Toutes' : 'Tous'} les ${n} ${UNIT_LABEL[unit][1]}`
  let text = ''
  if (rule.frequency === 'daily') text = every('daily')
  if (rule.frequency === 'weekly') {
    const days = [...(rule.weekdays ?? [])].sort(byWeek).map((day) => WEEKDAY_LABEL[day])
    text = `${every('weekly', true)}${days.length ? `, le ${joinList(days)}` : ''}`
  }
  const where = () => {
    if (rule.position) {
      const ordinal = ORDINALS.find((entry) => entry.value === rule.position!.Ordinal)?.label
      return `le ${ordinal ?? rule.position.Ordinal} ${WEEKDAY_LABEL[rule.position.Weekday]}`
    }
    return rule.dayOfMonth ? `le ${rule.dayOfMonth === 1 ? '1er' : rule.dayOfMonth}` : ''
  }
  if (rule.frequency === 'monthly') text = `${every('monthly')}, ${where()}`
  if (rule.frequency === 'yearly') {
    text =
      `${every('yearly')}, ${where()} ${rule.month ? `de ${MONTH_LABEL[rule.month - 1]}` : ''}`.trim()
  }
  if (rule.endAt) text += `, jusqu’au ${formatDay(dayOf(rule.endAt))}`
  else if (rule.maxCount) text += `, ${rule.maxCount} fois`
  return text
}

export function formatDay(day: string) {
  if (!day) return ''
  return new Date(`${day}T00:00:00Z`).toLocaleDateString('fr-FR', {
    timeZone: 'UTC',
    weekday: 'short',
    day: 'numeric',
    month: 'long',
    year: 'numeric',
  })
}

export type RecurrenceState = 'active' | 'paused' | 'archived' | 'ended'

/** État d'une règle : actif, en pause ou archivé (une règle sans prochaine occurrence est terminée). */
export function recurrenceState(rule: RecurrenceRule, upcoming: number): RecurrenceState {
  if (rule.archivedAt) return 'archived'
  if (rule.paused) return 'paused'
  return upcoming === 0 ? 'ended' : 'active'
}
