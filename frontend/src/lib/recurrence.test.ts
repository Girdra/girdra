import { describe, expect, it } from 'vitest'
import type { RecurrenceRule } from '@/lib/api'
import {
  describeRecurrence,
  emptyForm,
  formFromRule,
  formProblem,
  recurrenceState,
  ruleInputFromForm,
} from './recurrence'

const rule = (extra: Partial<RecurrenceRule> = {}): RecurrenceRule => ({
  id: 'r1',
  target: 'task',
  targetId: 'i1',
  frequency: 'weekly',
  interval: 2,
  weekdays: [4, 1],
  dayOfMonth: 0,
  position: null,
  month: 0,
  startAt: '2026-03-02T00:00:00Z',
  endAt: null,
  maxCount: 0,
  strategy: 'reuse_task',
  triggerStatus: '',
  listId: 'l1',
  title: 'Read',
  paused: false,
  version: 3,
  archivedAt: null,
  ...extra,
})

describe('recurrence form', () => {
  it('starts from the chosen day and requires an explicit mode', () => {
    const form = emptyForm('2026-03-04')
    expect(form).toMatchObject({
      frequency: 'weekly',
      weekdays: [3],
      dayOfMonth: 4,
      month: 3,
      mode: '',
    })
    expect(formProblem(form)).toContain('what happens to the item')
    expect(formProblem({ ...form, mode: 'new_task' })).toBeUndefined()
  })

  it('only sends the selectors of the chosen frequency', () => {
    const form = { ...emptyForm('2026-03-02'), mode: 'new_task' as const }
    expect(ruleInputFromForm({ ...form, frequency: 'daily', interval: 3 })).toEqual({
      frequency: 'daily',
      interval: 3,
      startAt: '2026-03-02T00:00:00Z',
      strategy: 'new_task',
    })
    expect(
      ruleInputFromForm({ ...form, frequency: 'weekly', weekdays: [0, 1, 5] }).weekdays,
    ).toEqual([1, 5, 0])
    const monthly = ruleInputFromForm({
      ...form,
      frequency: 'monthly',
      by: 'position',
      ordinal: -1,
      positionWeekday: 5,
    })
    expect(monthly.position).toEqual({ Ordinal: -1, Weekday: 5 })
    expect(monthly.dayOfMonth).toBeUndefined()
    expect(monthly.weekdays).toBeUndefined()
    const yearly = ruleInputFromForm({
      ...form,
      frequency: 'yearly',
      by: 'day',
      month: 7,
      dayOfMonth: 14,
    })
    expect(yearly).toMatchObject({ month: 7, dayOfMonth: 14 })
  })

  it('handles the end by date or by number of occurrences', () => {
    const form = { ...emptyForm('2026-03-02'), mode: 'reuse_task' as const }
    expect(ruleInputFromForm({ ...form, end: 'date', endDate: '2026-06-01' }).endAt).toBe(
      '2026-06-01T00:00:00Z',
    )
    expect(ruleInputFromForm({ ...form, end: 'count', count: 4 }).maxCount).toBe(4)
    expect(formProblem({ ...form, end: 'date', endDate: '2026-03-01' })).toContain(
      'after the start',
    )
    expect(formProblem({ ...form, weekdays: [] })).toContain('at least one day')
  })

  it('reads a rule of the server into the form', () => {
    const form = formFromRule(rule({ endAt: '2026-12-01T00:00:00Z' }))
    expect(form).toMatchObject({
      frequency: 'weekly',
      interval: 2,
      weekdays: [4, 1],
      end: 'date',
      endDate: '2026-12-01',
      mode: 'reuse_task',
      start: '2026-03-02',
    })
    expect(ruleInputFromForm(form).startAt).toBe('2026-03-02T00:00:00Z')
  })

  it('describes the rule in words', () => {
    expect(describeRecurrence({ frequency: 'daily', interval: 1 })).toBe('Every day')
    expect(describeRecurrence({ frequency: 'daily', interval: 3 })).toBe('Every 3 days')
    expect(describeRecurrence({ frequency: 'weekly', interval: 2, weekdays: [4, 1] })).toBe(
      'Every 2 weeks, on Monday and Thursday',
    )
    expect(
      describeRecurrence({
        frequency: 'monthly',
        interval: 1,
        position: { Ordinal: -1, Weekday: 5 },
      }),
    ).toBe('Every month, on the last Friday')
    expect(
      describeRecurrence({
        frequency: 'yearly',
        interval: 1,
        dayOfMonth: 1,
        month: 5,
        maxCount: 3,
      }),
    ).toBe('Every year, on May 1, 3 times')
  })

  it('includes the trigger status only for a new task', () => {
    const form = {
      ...emptyForm('2026-03-02'),
      mode: 'new_task' as const,
      triggerStatus: 'To test',
    }
    expect(ruleInputFromForm(form).triggerStatus).toBe('To test')
    expect(
      ruleInputFromForm({ ...form, mode: 'reuse_task', triggerStatus: '' }).triggerStatus,
    ).toBeUndefined()
  })

  it('tells active, paused, archived and finished apart', () => {
    expect(recurrenceState(rule(), 3)).toBe('active')
    expect(recurrenceState(rule(), 0)).toBe('ended')
    expect(recurrenceState(rule({ paused: true }), 3)).toBe('paused')
    expect(recurrenceState(rule({ archivedAt: 'x', paused: true }), 3)).toBe('archived')
  })
})
