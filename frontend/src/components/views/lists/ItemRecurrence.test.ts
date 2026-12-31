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
  title: 'Read',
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
  title: 'Read',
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
        { id: 'todo', name: 'To do', group: 'active' },
        { id: 'test', name: 'To test', group: 'active' },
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

describe('recurrence of an item', () => {
  it('invites to repeat an item without a rule', async () => {
    const wrapper = await mountSection()
    expect(wrapper.text()).toContain('does not repeat')
    wrapper.unmount()
  })

  it('requires an explicit choice between reusing and creating, and shows the due dates of the server', async () => {
    const wrapper = await mountSection()
    click(wrapper.element, 'Repeat')
    await settle()
    const submit = [...dialog().querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Turn on the recurrence'),
    ) as HTMLButtonElement
    expect(submit.disabled).toBe(true)
    expect(dialog().textContent).toContain('Choose what happens to the item')
    expect(dialog().textContent).toContain('Reuse the item')
    expect(dialog().textContent).toContain('Create a new item')
    // due dates come from the server, never computed here
    expect(mocks.previewRecurrence).toHaveBeenCalled()
    expect(dialog().querySelector('[aria-label="Next due dates"]')!.textContent).toContain(
      'March 9, 2026',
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
      { id: 'i1', listId: 'l1', title: 'Read', dueAt: '2026-03-04T00:00:00Z' },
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

  it('sums up the rule, shows its paused state and offers to resume it', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule({ paused: true })])
    const wrapper = await mountSection()
    expect(wrapper.text()).toContain('Every 2 weeks, on Monday and Thursday')
    expect(wrapper.text()).toContain('Paused')
    expect(wrapper.text()).toContain('no due date is created')
    mocks.changeRecurrenceRule.mockResolvedValue(rule({ version: 2 }))
    click(wrapper.element, 'Resume')
    await flushPromises()
    expect(mocks.changeRecurrenceRule).toHaveBeenCalledWith(expect.anything(), 'resume')
    expect(wrapper.text()).toContain('Active')
    wrapper.unmount()
  })

  it('says that a rule without an upcoming due date is over', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule({ maxCount: 2 })])
    mocks.previewRecurrence.mockResolvedValue([])
    const wrapper = await mountSection()
    expect(wrapper.text()).toContain('Ended')
    expect(wrapper.text()).toContain('No more due dates')
    wrapper.unmount()
  })

  it('reports an invalid recurrence refused by the server', async () => {
    const wrapper = await mountSection()
    click(wrapper.element, 'Repeat')
    await settle()
    const { ApiError } = await import('@/lib/api')
    mocks.previewRecurrence.mockRejectedValue(new ApiError('invalide', 422))
    const interval = dialog().querySelector<HTMLInputElement>('input[aria-label="Interval"]')!
    interval.value = '3'
    interval.dispatchEvent(new Event('input', { bubbles: true }))
    await settle()
    expect(dialog().querySelector('[role="alert"]')!.textContent).toContain('is not valid')
    wrapper.unmount()
  })

  it('stops the recurrence', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    const wrapper = await mountSection()
    mocks.changeRecurrenceRule.mockResolvedValue(rule({ archivedAt: 'x', version: 2 }))
    click(wrapper.element, 'Stop the recurrence')
    await flushPromises()
    expect(mocks.changeRecurrenceRule).toHaveBeenCalledWith(expect.anything(), 'archive')
    expect(wrapper.text()).toContain('does not repeat')
    wrapper.unmount()
  })
})
