import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OrganizationItem, RecurrenceRule } from '@/lib/api'

const mocks = vi.hoisted(() => ({
  listRecurrenceRules: vi.fn(),
  saveRecurrenceRule: vi.fn(),
  changeRecurrenceRule: vi.fn(),
  previewRecurrence: vi.fn(),
}))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  },
  api: mocks,
}))
const ItemRecurrence = (await import('./ItemRecurrence.vue')).default

const item = {
  id: 'i1',
  listId: 'l1',
  title: 'Relever',
  dueAt: '2026-03-04T00:00:00Z',
} as OrganizationItem
const rule = (extra: Partial<RecurrenceRule> = {}): RecurrenceRule => ({
  id: 'r1',
  target: 'task',
  targetId: 'i1',
  frequency: 'weekly',
  interval: 2,
  weekdays: [1, 4],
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
  version: 1,
  archivedAt: null,
  ...extra,
})
const settle = async () => {
  await flushPromises()
  await vi.advanceTimersByTimeAsync(360)
  await flushPromises()
}
const mountSection = async () => {
  const wrapper = mount(ItemRecurrence, {
    props: {
      item,
      statuses: [
        { id: 'todo', name: 'À faire', group: 'active' },
        { id: 'test', name: 'À tester', group: 'active' },
      ],
    },
    attachTo: document.body,
  })
  await flushPromises()
  return wrapper
}
const dialog = () => document.body.querySelector('[role="dialog"]')!
const click = (root: ParentNode, text: string) =>
  [...root.querySelectorAll('button')].find((button) => button.textContent?.includes(text))!.click()

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  for (const mock of Object.values(mocks)) mock.mockReset()
  mocks.listRecurrenceRules.mockResolvedValue([])
  mocks.previewRecurrence.mockResolvedValue(['2026-03-09T00:00:00Z'])
})
afterEach(() => {
  vi.useRealTimers()
  document.body.innerHTML = ''
})

describe('récurrence d’un élément', () => {
  it('invite à répéter un élément sans règle', async () => {
    const wrapper = await mountSection()
    expect(wrapper.text()).toContain('ne se répète pas')
    wrapper.unmount()
  })

  it('exige un choix explicite entre réutiliser et créer, et affiche les échéances du serveur', async () => {
    const wrapper = await mountSection()
    click(wrapper.element, 'Répéter')
    await settle()
    const submit = [...dialog().querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Activer la récurrence'),
    ) as HTMLButtonElement
    expect(submit.disabled).toBe(true)
    expect(dialog().textContent).toContain('Choisissez ce que devient la tâche')
    expect(dialog().textContent).toContain('Réutiliser la tâche')
    expect(dialog().textContent).toContain('Créer une nouvelle tâche')
    // les échéances viennent du serveur, jamais calculées ici
    expect(mocks.previewRecurrence).toHaveBeenCalled()
    expect(dialog().querySelector('[aria-label="Prochaines échéances"]')!.textContent).toContain(
      '9 mars 2026',
    )

    const radio = dialog().querySelector<HTMLInputElement>(
      'input[name="recurrence-mode"][value="new_task"]',
    )!
    radio.click()
    await flushPromises()
    expect(submit.disabled).toBe(false)
    mocks.saveRecurrenceRule.mockResolvedValue(rule({ strategy: 'new_task', interval: 1 }))
    dialog()
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { cancelable: true }))
    await settle()
    expect(mocks.saveRecurrenceRule).toHaveBeenCalledWith(
      { id: 'i1', listId: 'l1', title: 'Relever', dueAt: '2026-03-04T00:00:00Z' },
      expect.objectContaining({
        frequency: 'weekly',
        interval: 1,
        strategy: 'new_task',
        startAt: '2026-03-04T00:00:00Z',
      }),
      undefined,
    )
    expect(wrapper.text()).toContain('Active')
    wrapper.unmount()
  })

  it('résume la règle, affiche son état en pause et propose la reprise', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule({ paused: true })])
    const wrapper = await mountSection()
    expect(wrapper.text()).toContain('Toutes les 2 semaines, le lundi et jeudi')
    expect(wrapper.text()).toContain('En pause')
    expect(wrapper.text()).toContain('aucune échéance n’est produite')
    mocks.changeRecurrenceRule.mockResolvedValue(rule({ version: 2 }))
    click(wrapper.element, 'Reprendre')
    await flushPromises()
    expect(mocks.changeRecurrenceRule).toHaveBeenCalledWith(expect.anything(), 'resume')
    expect(wrapper.text()).toContain('Active')
    wrapper.unmount()
  })

  it('dit qu’une règle sans échéance à venir est terminée', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule({ maxCount: 2 })])
    mocks.previewRecurrence.mockResolvedValue([])
    const wrapper = await mountSection()
    expect(wrapper.text()).toContain('Terminée')
    expect(wrapper.text()).toContain('Plus aucune échéance à venir')
    wrapper.unmount()
  })

  it('signale une récurrence invalide refusée par le serveur', async () => {
    const wrapper = await mountSection()
    click(wrapper.element, 'Répéter')
    await settle()
    const { ApiError } = await import('@/lib/api')
    mocks.previewRecurrence.mockRejectedValue(new ApiError('invalide', 422))
    const interval = dialog().querySelector<HTMLInputElement>('input[aria-label="Intervalle"]')!
    interval.value = '3'
    interval.dispatchEvent(new Event('input', { bubbles: true }))
    await settle()
    expect(dialog().querySelector('[role="alert"]')!.textContent).toContain('n’est pas valide')
    wrapper.unmount()
  })

  it('arrête la récurrence', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    const wrapper = await mountSection()
    mocks.changeRecurrenceRule.mockResolvedValue(rule({ archivedAt: 'x', version: 2 }))
    click(wrapper.element, 'Arrêter la récurrence')
    await flushPromises()
    expect(mocks.changeRecurrenceRule).toHaveBeenCalledWith(expect.anything(), 'archive')
    expect(wrapper.text()).toContain('ne se répète pas')
    wrapper.unmount()
  })
})
