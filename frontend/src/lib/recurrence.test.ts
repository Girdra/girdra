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
  title: 'Relever',
  paused: false,
  version: 3,
  archivedAt: null,
  ...extra,
})

describe('formulaire de récurrence', () => {
  it('part du jour choisi et exige un mode explicite', () => {
    const form = emptyForm('2026-03-04')
    expect(form).toMatchObject({
      frequency: 'weekly',
      weekdays: [3],
      dayOfMonth: 4,
      month: 3,
      mode: '',
    })
    expect(formProblem(form)).toContain('ce que devient la tâche')
    expect(formProblem({ ...form, mode: 'new_task' })).toBeUndefined()
  })

  it('n’envoie que les sélecteurs de la fréquence choisie', () => {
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

  it('gère la fin par date ou par nombre d’occurrences', () => {
    const form = { ...emptyForm('2026-03-02'), mode: 'reuse_task' as const }
    expect(ruleInputFromForm({ ...form, end: 'date', endDate: '2026-06-01' }).endAt).toBe(
      '2026-06-01T00:00:00Z',
    )
    expect(ruleInputFromForm({ ...form, end: 'count', count: 4 }).maxCount).toBe(4)
    expect(formProblem({ ...form, end: 'date', endDate: '2026-03-01' })).toContain(
      'après le départ',
    )
    expect(formProblem({ ...form, weekdays: [] })).toContain('au moins un jour')
  })

  it('relit une règle du serveur dans le formulaire', () => {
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

  it('décrit la règle en français', () => {
    expect(describeRecurrence({ frequency: 'daily', interval: 1 })).toBe('Chaque jour')
    expect(describeRecurrence({ frequency: 'daily', interval: 3 })).toBe('Tous les 3 jours')
    expect(describeRecurrence({ frequency: 'weekly', interval: 2, weekdays: [4, 1] })).toBe(
      'Toutes les 2 semaines, le lundi et jeudi',
    )
    expect(
      describeRecurrence({
        frequency: 'monthly',
        interval: 1,
        position: { Ordinal: -1, Weekday: 5 },
      }),
    ).toBe('Chaque mois, le dernier vendredi')
    expect(
      describeRecurrence({
        frequency: 'yearly',
        interval: 1,
        dayOfMonth: 1,
        month: 5,
        maxCount: 3,
      }),
    ).toBe('Chaque année, le 1er de mai, 3 fois')
  })

  it('inclut le statut déclencheur uniquement pour une nouvelle tâche', () => {
    const form = {
      ...emptyForm('2026-03-02'),
      mode: 'new_task' as const,
      triggerStatus: 'À tester',
    }
    expect(ruleInputFromForm(form).triggerStatus).toBe('À tester')
    expect(
      ruleInputFromForm({ ...form, mode: 'reuse_task', triggerStatus: '' }).triggerStatus,
    ).toBeUndefined()
  })

  it('distingue actif, en pause, archivé et terminé', () => {
    expect(recurrenceState(rule(), 3)).toBe('active')
    expect(recurrenceState(rule(), 0)).toBe('ended')
    expect(recurrenceState(rule({ paused: true }), 3)).toBe('paused')
    expect(recurrenceState(rule({ archivedAt: 'x', paused: true }), 3)).toBe('archived')
  })
})
