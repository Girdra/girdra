import type {
  RecurrenceFrequency,
  RecurrenceInput,
  RecurrenceMode,
  RecurrenceRule,
  RecurrenceWeekday,
} from '@/lib/api'
import { t } from '@/i18n'
import { formatDate, formatList, monthNames, weekdayNames } from '@/i18n/format'

/**
 * Recurrence form: it only translates choices into a server rule and a rule into a sentence. The
 * due dates themselves always come from the server (`previewRecurrence`).
 */
export type RecurrenceForm = {
  frequency: RecurrenceFrequency
  interval: number
  weekdays: RecurrenceWeekday[]
  /** Month and year: a day of the month (`day`) or the n-th weekday (`position`). */
  by: 'day' | 'position'
  dayOfMonth: number
  ordinal: number
  positionWeekday: RecurrenceWeekday
  month: number
  /** Start day (UTC), `YYYY-MM-DD`. */
  start: string
  end: 'never' | 'date' | 'count'
  endDate: string
  count: number
  /** Empty as long as the person has not chosen: the choice is explicit. */
  mode: RecurrenceMode | ''
  triggerStatus: string
}

export const WEEKDAY_ORDER: RecurrenceWeekday[] = [1, 2, 3, 4, 5, 6, 0]
/** Names of the days by number, Sunday being 0. */
export const WEEKDAY_LABEL = weekdayNames('long')
export const WEEKDAY_SHORT_LABEL = weekdayNames('short')
export const MONTH_LABEL = monthNames()
export const ORDINALS: Array<{ value: number; label: string }> = [
  { value: 1, label: t('recurrence.ordinal.first') },
  { value: 2, label: t('recurrence.ordinal.second') },
  { value: 3, label: t('recurrence.ordinal.third') },
  { value: 4, label: t('recurrence.ordinal.fourth') },
  { value: -1, label: t('recurrence.ordinal.last') },
]
export const MODES: Array<{ mode: RecurrenceMode; label: string; help: string }> = [
  {
    mode: 'reuse_task',
    label: t('recurrence.mode.reuse'),
    help: t('recurrence.mode.reuseHint'),
  },
  {
    mode: 'new_task',
    label: t('recurrence.mode.new'),
    help: t('recurrence.mode.newHint'),
  },
]
export function unitLabel(frequency: RecurrenceFrequency, count: number): string {
  if (frequency === 'daily') return t('recurrence.unit.day', { count })
  if (frequency === 'weekly') return t('recurrence.unit.week', { count })
  if (frequency === 'monthly') return t('recurrence.unit.month', { count })
  return t('recurrence.unit.year', { count })
}

/** `YYYY-MM-DD` day of an ISO instant (UTC). */
export const dayOf = (iso?: string | null) => (iso ? iso.slice(0, 10) : '')

const pad = (value: number) => String(value).padStart(2, '0')

/** Current day as `YYYY-MM-DD`, in UTC like the server. */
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

/** Rule sent to the server; only the selectors of the chosen frequency are sent. */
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

/** Why the form cannot be saved, or `undefined`. */
export function formProblem(form: RecurrenceForm): string | undefined {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(form.start)) return t('recurrence.problem.start')
  if (form.interval < 1 || !Number.isFinite(form.interval)) return t('recurrence.problem.interval')
  if (form.frequency === 'weekly' && !form.weekdays.length) return t('recurrence.problem.weekday')
  if (form.end === 'date') {
    if (!form.endDate) return t('recurrence.problem.endDate')
    if (form.endDate <= form.start) return t('recurrence.problem.endBeforeStart')
  }
  if (form.end === 'count' && form.count < 1) return t('recurrence.problem.count')
  if (!form.mode) return t('recurrence.problem.mode')
  return undefined
}

type DescribedRule = Pick<
  RecurrenceInput,
  'frequency' | 'interval' | 'weekdays' | 'dayOfMonth' | 'position' | 'month' | 'endAt' | 'maxCount'
>

function describeSchedule(rule: DescribedRule): string {
  const count = rule.interval
  if (rule.frequency === 'daily') return t('recurrence.every.day', { count })
  if (rule.frequency === 'weekly') {
    const every = t('recurrence.every.week', { count })
    const days = [...(rule.weekdays ?? [])].sort(byWeek).map((day) => WEEKDAY_LABEL[day]!)
    return days.length ? t('recurrence.on.weekdays', { every, days: formatList(days) }) : every
  }
  const every =
    rule.frequency === 'monthly'
      ? t('recurrence.every.month', { count })
      : t('recurrence.every.year', { count })
  const month = rule.frequency === 'yearly' && rule.month ? rule.month : 0
  if (rule.position) {
    const { Ordinal, Weekday } = rule.position
    const ordinal = ORDINALS.find((entry) => entry.value === Ordinal)?.label ?? String(Ordinal)
    const weekday = WEEKDAY_LABEL[Weekday]
    return month
      ? t('recurrence.on.positionOfMonth', {
          every,
          ordinal,
          weekday,
          month: MONTH_LABEL[month - 1],
        })
      : t('recurrence.on.position', { every, ordinal, weekday })
  }
  if (!rule.dayOfMonth) return every
  if (!month) return t('recurrence.on.monthDay', { every, day: rule.dayOfMonth })
  // 2024 is a leap year: February 29 exists.
  const date = formatDate(Date.UTC(2024, month - 1, rule.dayOfMonth), {
    month: 'long',
    day: 'numeric',
    timeZone: 'UTC',
  })
  return t('recurrence.on.date', { every, date })
}

/** Readable sentence of the rule; the exact dates always come from the server. */
export function describeRecurrence(described: DescribedRule): string {
  const rule = describeSchedule(described)
  if (described.endAt)
    return t('recurrence.until', { rule, date: formatDay(dayOf(described.endAt)) })
  if (described.maxCount) return t('recurrence.times', { rule, count: described.maxCount })
  return rule
}

export const formatDay = (day: string): string =>
  day
    ? formatDate(`${day}T00:00:00Z`, {
        timeZone: 'UTC',
        weekday: 'short',
        day: 'numeric',
        month: 'long',
        year: 'numeric',
      })
    : ''

export type RecurrenceState = 'active' | 'paused' | 'archived' | 'ended'

/** State of a rule: active, paused or archived (a rule without a next occurrence is finished). */
export function recurrenceState(rule: RecurrenceRule, upcoming: number): RecurrenceState {
  if (rule.archivedAt) return 'archived'
  if (rule.paused) return 'paused'
  return upcoming === 0 ? 'ended' : 'active'
}
