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
  title: `Tâche ${id}`,
  description: '',
  status: 'À faire',
  order: 1,
  version: 1,
  ...(dueAt ? { dueAt } : {}),
})

function mountCalendar(items: OrganizationItem[], open = vi.fn()) {
  const context = {
    statuses: computed(() => [{ id: '1', name: 'À faire', group: 'active' as const }]),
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
  it('ouvre sur le mois courant avec aujourd’hui repéré', () => {
    const wrapper = mountCalendar([])
    expect(wrapper.get('h3').text()).toBe('novembre 2026')
    expect(wrapper.get('[role="grid"]').attributes('aria-label')).toBe('Calendrier novembre 2026')
    const todayCell = wrapper.get('[role="gridcell"][data-today="true"]')
    expect(todayCell.text()).toContain('15')
    // le nom du jour est lu par les lecteurs d'écran, le chiffre seul est affiché
    expect(todayCell.get('.sr-only').text()).toContain('Aujourd’hui')
  })

  it('place chaque élément à son jour et l’ouvre au clic', async () => {
    const open = vi.fn()
    const wrapper = mountCalendar([item('a', '2026-11-02T00:00:00Z')], open)
    const cell = wrapper
      .findAll('[role="gridcell"]')
      .find((entry) => entry.text().includes('Tâche a'))!
    expect(cell.text()).toContain('2')
    await cell.get('button').trigger('click')
    expect(open).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }))
  })

  it('limite à trois éléments par jour puis déplie le reste', async () => {
    const many = ['a', 'b', 'c', 'd', 'e'].map((id) => item(id, '2026-11-10T00:00:00Z'))
    const wrapper = mountCalendar(many)
    const cell = () =>
      wrapper.findAll('[role="gridcell"]').find((entry) => entry.text().includes('Tâche a'))!
    expect(
      cell()
        .findAll('li')
        .filter((li) => li.text().includes('Tâche')),
    ).toHaveLength(3)
    const more = cell()
      .findAll('button')
      .find((button) => button.text().includes('+2 autres'))!
    await more.trigger('click')
    expect(
      cell()
        .findAll('li')
        .filter((li) => li.text().includes('Tâche')),
    ).toHaveLength(5)
  })

  it('change de mois et le dit à l’écran', async () => {
    const wrapper = mountCalendar([
      item('n', '2026-11-20T00:00:00Z'),
      item('a', '2026-12-24T00:00:00Z'),
    ])
    expect(wrapper.text()).toContain('1 autre jour avec échéance dans d’autres mois')
    await wrapper.get('button[aria-label="Mois suivant"]').trigger('click')
    expect(wrapper.get('h3').text()).toBe('décembre 2026')
    expect(wrapper.text()).toContain('Tâche a')
    await wrapper.get('button[aria-label="Mois précédent"]').trigger('click')
    await wrapper.get('button[aria-label="Mois précédent"]').trigger('click')
    expect(wrapper.get('h3').text()).toBe('octobre 2026')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Aujourd’hui')!
      .trigger('click')
    expect(wrapper.get('h3').text()).toBe('novembre 2026')
  })

  it('s’ouvre sur le mois le plus proche qui a une échéance', () => {
    const wrapper = mountCalendar([
      item('a', '2027-01-12T00:00:00Z'),
      item('b', '2026-03-01T00:00:00Z'),
    ])
    // aujourd'hui : 15 novembre 2026 ; janvier 2027 est plus proche que mars 2026
    expect(wrapper.get('h3').text()).toBe('janvier 2027')
  })

  it('garde les éléments sans échéance dans une section à part', async () => {
    const open = vi.fn()
    const wrapper = mountCalendar([item('x')], open)
    const section = wrapper.get('section[aria-label="Éléments sans échéance"]')
    expect(section.text()).toContain('Tâche x')
    await section.get('button').trigger('click')
    expect(open).toHaveBeenCalledOnce()
  })

  it('propose un agenda par jour pour les écrans étroits', () => {
    const wrapper = mountCalendar([item('a', '2026-11-16T00:00:00Z')])
    const agenda = wrapper.get('div.sm\\:hidden')
    expect(agenda.text()).toContain('Demain')
    expect(agenda.text()).toContain('Tâche a')
  })
})
