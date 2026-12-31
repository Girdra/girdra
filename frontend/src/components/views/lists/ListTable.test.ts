import { mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { LIST_CONTEXT_KEY, type ListContext } from '@/composables/useListContext'
import type { OrganizationItem } from '@/lib/api'
import ListTable from './ListTable.vue'

const item = (id: string, extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id,
  listId: 'l',
  type: 'task',
  title: `Task ${id}`,
  description: '',
  status: 'To do',
  order: 1,
  version: 1,
  ...extra,
})

function mountTable(props: Record<string, unknown> = {}) {
  const context = {
    editable: () => true,
    statuses: computed(() => [{ id: '1', name: 'To do', group: 'active' as const }]),
    fields: computed(() => []),
    selectedItemId: ref(''),
    renamingId: ref(''),
    pickingDueId: ref(''),
    endEdit: vi.fn(),
    open: vi.fn(),
    hrefFor: (entry: OrganizationItem) => `/item/${entry.id}`,
    rename: vi.fn(),
    setStatus: vi.fn(),
    setDueDay: vi.fn(),
    changeField: vi.fn(),
    invalidField: vi.fn(),
    menuFor: () => [],
    runMenu: vi.fn(),
  } as unknown as ListContext
  return mount(ListTable, {
    props: {
      items: [item('a'), item('b', { type: 'bug' })],
      columns: ['title', 'type', 'status'],
      columnIds: ['title', 'type', 'status'],
      fieldById: new Map(),
      columnLabel: (column: string) =>
        ({ title: 'Title', type: 'Type', status: 'Status' })[column] ?? column,
      readonly: false,
      sorts: [],
      ...props,
    },
    global: {
      provide: { [LIST_CONTEXT_KEY as unknown as string]: context },
      stubs: { RouterLink: { template: '<a><slot /></a>' } },
    },
  })
}

describe('ListTable', () => {
  it('shows the id to copy before the title', () => {
    const wrapper = mountTable({ items: [item('a', { publicId: 'HS-394' })] })
    const id = wrapper.get('button[aria-label="Copy the ID HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Task a') ?? 0,
    )
  })

  it('announces the sort state of each column', () => {
    const wrapper = mountTable({ sorts: [{ field: 'title', direction: 'desc' }] })
    const headers = wrapper.findAll('th[aria-sort]')
    expect(headers.map((header) => header.attributes('aria-sort'))).toEqual([
      'descending',
      'none',
      'none',
    ])
  })

  it('asks for a sort on a click on a header', async () => {
    const wrapper = mountTable()
    await wrapper.get('button[aria-label="Sort by Status"]').trigger('click')
    expect(wrapper.emitted('sort')).toEqual([['status']])
  })

  it('shows the server totals and the average of the currency columns', () => {
    const wrapper = mountTable({
      columns: ['title', 'field:price'],
      columnIds: ['title', 'field:price'],
      fieldById: new Map([['price', { id: 'price', name: 'Price', type: 'amount' }]]),
      columnLabel: (column: string) => (column === 'field:price' ? 'Price' : 'Title'),
      totals: { 'field:price': { sumCents: 12_350, averageCents: 6_175, count: 2 } },
      groupTotals: {
        'In progress': { 'field:price': { sumCents: 12_350, averageCents: 6_175, count: 2 } },
      },
    })
    expect(wrapper.find('tfoot').text()).toContain('€123.50')
    expect(wrapper.find('tfoot').text()).toContain('Avg. €61.75')
    expect(wrapper.find('tfoot').text()).toContain('Group: In progress')
  })

  it('shares the width between the visible columns and gives more room to the title', () => {
    const wrapper = mountTable({ columns: ['title', 'status', 'dueAt', 'type'] })
    const headers = wrapper.findAll('thead th[aria-sort]')
    const widths = headers.map((header) => header.attributes('style'))
    // Depending on the CSS environment, calc() is kept as it is or simplified to a percentage.
    const share = (style: string | undefined) => {
      const factor = style?.match(/calc\(([\d.]+)\s*\*/)?.[1]
      if (factor) return Number(factor)
      return Number(style?.match(/calc\(([\d.]+)%/)?.[1]) / 100
    }
    expect(share(widths[0])).toBeCloseTo(0.4)
    expect(widths.slice(1).map(share)).toEqual([0.2, 0.2, 0.2].map((v) => expect.closeTo(v)))
  })

  it('shows the type of each item and only offers to add a field on an editable list', async () => {
    const wrapper = mountTable()
    expect(wrapper.findAll('tbody tr').length).toBe(2)
    expect(wrapper.text()).toContain('bug')
    await wrapper.get('button[aria-label="Add a field"]').trigger('click')
    expect(wrapper.emitted('addField')).toHaveLength(1)
    const readonly = mountTable({ readonly: true })
    expect(readonly.find('button[aria-label="Add a field"]').exists()).toBe(false)
  })

  it('mounts only a window of rows and shows the rest on demand', async () => {
    const items = Array.from({ length: 230 }, (_, index) => item(`t${index}`))
    const wrapper = mountTable({ items })

    expect(wrapper.findAll('tbody tr')).toHaveLength(101)
    const more = wrapper.get('tbody tr:last-child button')
    expect(more.text()).toContain('Show 130 more')

    await more.trigger('click')

    expect(wrapper.findAll('tbody tr')).toHaveLength(230)
  })
})
