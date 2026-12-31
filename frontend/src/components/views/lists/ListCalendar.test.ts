import { mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { LIST_CONTEXT_KEY, type ListContext } from '@/composables/useListContext'
import type { OrganizationItem } from '@/lib/api'
import ListCalendar from './ListCalendar.vue'

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-11-15T10:00:00Z'))
})
afterEach(() => {
  vi.useRealTimers()
})

const item = (id: string, dueAt?: string): OrganizationItem => ({
  id,
  listId: 'l',
  type: 'task',
  title: `Task ${id}`,
  description: '',
  status: 'To do',
  order: 1,
  version: 1,
  ...(dueAt ? { dueAt } : {}),
})

function mountCalendar(items: OrganizationItem[], open = vi.fn()) {
  const context = {
    statuses: computed(() => [{ id: '1', name: 'To do', group: 'active' as const }]),
    fields: computed(() => []),
    selectedItemId: ref(''),
    open,
    menuFor: () => [],
    runMenu: vi.fn(),
  } as unknown as ListContext
  return mount(ListCalendar, {
    props: { items },
    global: { provide: { [LIST_CONTEXT_KEY as unknown as string]: context } },
  })
}

describe('ListCalendar', () => {
  it('opens on the current month with today marked', () => {
    const wrapper = mountCalendar([])
    expect(wrapper.get('h3').text()).toBe('November 2026')
    expect(wrapper.get('[role="grid"]').attributes('aria-label')).toBe('Calendar November 2026')
    const todayCell = wrapper.get('[role="gridcell"][data-today="true"]')
    expect(todayCell.text()).toContain('15')
    // the name of the day is read by screen readers, only the number is shown
    expect(todayCell.get('.sr-only').text()).toContain('Today')
  })

  it('places each item on its day and opens it on click', async () => {
    const open = vi.fn()
    const wrapper = mountCalendar([item('a', '2026-11-02T00:00:00Z')], open)
    const cell = wrapper
      .findAll('[role="gridcell"]')
      .find((entry) => entry.text().includes('Task a'))!
    expect(cell.text()).toContain('2')
    await cell.get('button').trigger('click')
    expect(open).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }))
  })

  it('shows up to three items per day, then unfolds the rest', async () => {
    const many = ['a', 'b', 'c', 'd', 'e'].map((id) => item(id, '2026-11-10T00:00:00Z'))
    const wrapper = mountCalendar(many)
    const cell = () =>
      wrapper.findAll('[role="gridcell"]').find((entry) => entry.text().includes('Task a'))!
    expect(
      cell()
        .findAll('li')
        .filter((li) => li.text().includes('Task')),
    ).toHaveLength(3)
    const more = cell()
      .findAll('button')
      .find((button) => button.text().includes('+2 more'))!
    await more.trigger('click')
    expect(
      cell()
        .findAll('li')
        .filter((li) => li.text().includes('Task')),
    ).toHaveLength(5)
  })

  it('changes the month and says it on screen', async () => {
    const wrapper = mountCalendar([
      item('n', '2026-11-20T00:00:00Z'),
      item('a', '2026-12-24T00:00:00Z'),
    ])
    expect(wrapper.text()).toContain('1 other day with due dates in other months')
    await wrapper.get('button[aria-label="Next month"]').trigger('click')
    expect(wrapper.get('h3').text()).toBe('December 2026')
    expect(wrapper.text()).toContain('Task a')
    await wrapper.get('button[aria-label="Previous month"]').trigger('click')
    await wrapper.get('button[aria-label="Previous month"]').trigger('click')
    expect(wrapper.get('h3').text()).toBe('October 2026')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Today')!
      .trigger('click')
    expect(wrapper.get('h3').text()).toBe('November 2026')
  })

  it('opens on the nearest month that has a due date', () => {
    const wrapper = mountCalendar([
      item('a', '2027-01-12T00:00:00Z'),
      item('b', '2026-03-01T00:00:00Z'),
    ])
    // today: November 15, 2026; January 2027 is closer than March 2026
    expect(wrapper.get('h3').text()).toBe('January 2027')
  })

  it('keeps the items without a due date in a separate section', async () => {
    const open = vi.fn()
    const wrapper = mountCalendar([item('x')], open)
    const section = wrapper.get('section[aria-label="Items without a due date"]')
    expect(section.text()).toContain('Task x')
    await section.get('button').trigger('click')
    expect(open).toHaveBeenCalledOnce()
  })

  it('offers a daily agenda for narrow screens', () => {
    const wrapper = mountCalendar([item('a', '2026-11-16T00:00:00Z')])
    const agenda = wrapper.get('div.sm\\:hidden')
    expect(agenda.text()).toContain('Tomorrow')
    expect(agenda.text()).toContain('Task a')
  })
})
