import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LIST_CONTEXT_KEY, type ListContext } from '@/composables/useListContext'
import type { OrganizationItem } from '@/lib/api'
import { groupItems } from '@/lib/listViews'
import ListRows from './ListRows.vue'

afterEach(() => {
  document.body.innerHTML = ''
})
// Unmounts before the DOM is emptied: the folding timers do not touch a detached tree.
enableAutoUnmount(afterEach)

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
// parent ─ child ─ grandchild; other
const all = [
  item('p', { isParent: true }),
  item('c', { parentId: 'p', depth: 1, isParent: true }),
  item('g', { parentId: 'c', depth: 2 }),
  item('o', { status: 'Done' }),
]
const statuses = [
  { id: '1', name: 'To do', group: 'active' as const },
  { id: '2', name: 'Done', group: 'done' as const },
]

let grabbed = ref<{ target?: string } | null>(null)

function mountRows(props: Record<string, unknown> = {}, context: Partial<ListContext> = {}) {
  grabbed = ref<{ target?: string } | null>(null)
  const sortable = {
    announcement: ref(''),
    grabbed,
    zoneProps: () => ({}),
    itemProps: (id: string) => ({ 'data-dnd-id': id }),
    indicatorAt: () => false,
    isChildTarget: (id: string) => grabbed.value?.target === id,
  }
  const ctx: ListContext = {
    editable: () => true,
    statuses: computed(() => statuses),
    fields: computed(() => []),
    selectedItemId: ref(''),
    renamingId: ref(''),
    pickingDueId: ref(''),
    endEdit: vi.fn(),
    open: vi.fn(),
    rename: vi.fn(),
    setStatus: vi.fn(),
    setDueDay: vi.fn(),
    changeField: vi.fn(),
    invalidField: vi.fn(),
    menuFor: () => [],
    runMenu: vi.fn(),
    ...context,
  }
  return mount(ListRows, {
    attachTo: document.body,
    props: {
      groups: groupItems(all, 'status', {
        statusOrder: ['To do', 'Done'],
        includeStatuses: ['To do', 'Done'],
      }),
      all,
      sortable,
      columnIds: ['title', 'status', 'dueAt'],
      density: 'comfortable',
      groupBy: 'status',
      childrenMode: 'separate',
      fieldColumns: [],
      emptyMessage: 'No items.',
      selected: new Set<string>(),
      canAdd: true,
      ...props,
    },
    global: {
      provide: { [LIST_CONTEXT_KEY as unknown as string]: ctx },
      stubs: { RouterLink: { template: '<a><slot /></a>' } },
    },
  })
}
describe('ListRows', () => {
  it('shows the totals and subtotals of the server in the List view', () => {
    const wrapper = mountRows({
      amountColumnIds: ['field:price'],
      fieldColumns: [{ id: 'price', name: 'Amount', type: 'amount' }],
      totals: { 'field:price': { sumCents: 12_350, averageCents: 6_175, count: 2 } },
      groupTotals: {
        'To do': { 'field:price': { sumCents: 12_350, averageCents: 6_175, count: 2 } },
      },
    })
    const footer = wrapper.get('[aria-label="Financial totals of the view"]')
    expect(footer.text()).toContain('Totals of the view')
    expect(footer.text()).toContain('€123.50')
    expect(footer.text()).toContain('To do')
    wrapper.unmount()
  })

  it('shows the number of attachments', () => {
    const wrapper = mountRows({ attachmentCounts: { p: 1 } })
    expect(wrapper.find('[aria-label="1 attachment"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows the immutable id before the title and copies it on click', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const wrapper = mountRows({
      all: [item('p', { publicId: 'HS-394' })],
      groups: groupItems([item('p', { publicId: 'HS-394' })], 'status'),
    })
    const id = wrapper.get('button[aria-label="Copy the ID HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Task p') ?? 0,
    )
    await id.trigger('click')
    expect(writeText).toHaveBeenCalledWith('HS-394')
  })

  it('groups by status with the number of items, and folds a group', async () => {
    const wrapper = mountRows()
    const toggle = wrapper.get('h4 button[aria-expanded]')
    expect(toggle.text()).toContain('To do')
    expect(toggle.text()).toContain('3')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    await toggle.trigger('click')
    expect(wrapper.get('h4 button[aria-expanded]').attributes('aria-expanded')).toBe('false')
    expect(wrapper.findAll('ul')[0]!.attributes('style')).toContain('display: none')
  })

  it('folds the empty groups automatically and keeps their add button reachable', async () => {
    const wrapper = mountRows({
      groups: groupItems(all, 'status', {
        statusOrder: ['To do', 'Done', 'Empty'],
        includeStatuses: ['To do', 'Done', 'Empty'],
      }),
    })
    const empty = wrapper
      .findAll('h4 button[aria-expanded]')
      .find((button) => button.text().includes('Empty'))!
    expect(empty.attributes('aria-expanded')).toBe('false')
    expect(empty.element.closest('h4')?.nextElementSibling?.getAttribute('style')).toContain(
      'display: none',
    )
    await empty.trigger('click')
    expect(empty.attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('button[aria-label="Add to Empty"]').exists()).toBe(true)
  })

  it('shows the parent, the children counter and the indentation in separate rows', () => {
    const wrapper = mountRows()
    expect(wrapper.text()).toContain('↳ Task p')
    expect(wrapper.get('[aria-label="1 sub-item"]').text()).toBe('1')
    expect(
      wrapper
        .get('[aria-label="Title of Task g: Task g. Edit"]')
        .element.closest('span[style]')
        ?.getAttribute('style'),
    ).toContain('40px')
  })

  it('puts the children under their parent in tree mode and folds them', async () => {
    const wrapper = mountRows({ childrenMode: 'tree' })
    const fold = (title: string) => wrapper.get(`button[aria-label$="the sub-items of ${title}"]`)
    expect(fold('Task p').attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('[aria-label^="Title of Task g"]').exists()).toBe(true)
    await fold('Task p').trigger('click')
    expect(wrapper.find('[aria-label^="Title of Task c"]').exists()).toBe(false)
    expect(fold('Task p').attributes('aria-expanded')).toBe('false')
  })

  it('binds drag and drop to each row, whatever the mode of the children', () => {
    for (const childrenMode of ['separate', 'roots', 'grouped', 'tree']) {
      const wrapper = mountRows({ childrenMode })
      expect(wrapper.find('li[data-dnd-id="o"]').exists()).toBe(true)
      wrapper.unmount()
    }
  })

  it('shows the future child: highlight, one level of indent and label', async () => {
    const wrapper = mountRows({ childrenMode: 'tree' })
    expect(wrapper.find('[data-testid="child-drop-preview"]').exists()).toBe(false)
    grabbed.value = { target: 'c' }
    await flushPromises()
    const preview = wrapper.get('[data-testid="child-drop-preview"]')
    expect(preview.attributes('aria-hidden')).toBe('true')
    expect(preview.text()).toContain('Sub-item')
    // “c” is at level 1: the future child is aligned with level 2 (40 + 2 × 20).
    expect(preview.attributes('style')).toContain('left: 80px')
    expect(preview.element.closest('li')?.getAttribute('data-dnd-id')).toBe('c')
    wrapper.unmount()
  })

  describe('hovering a folded parent while dragging', () => {
    afterEach(() => vi.useRealTimers())
    const folded = async (childrenMode: string) => {
      vi.useFakeTimers()
      const wrapper = mountRows({ childrenMode })
      await wrapper.get('button[aria-label^="Collapse the sub-items"]').trigger('click')
      expect(wrapper.find('[aria-label^="Title of Task c"]').exists()).toBe(false)
      return wrapper
    }

    it('unfolds it after 500 ms in tree mode', async () => {
      const wrapper = await folded('tree')
      grabbed.value = { target: 'p' }
      await flushPromises()
      vi.advanceTimersByTime(499)
      await flushPromises()
      expect(wrapper.find('[aria-label^="Title of Task c"]').exists()).toBe(false)
      vi.advanceTimersByTime(1)
      await flushPromises()
      expect(wrapper.find('[aria-label^="Title of Task c"]').exists()).toBe(true)
      wrapper.unmount()
    })

    it('does not unfold it when the pointer leaves before the delay', async () => {
      const wrapper = await folded('tree')
      grabbed.value = { target: 'p' }
      await flushPromises()
      vi.advanceTimersByTime(300)
      grabbed.value = { target: 'o' }
      await flushPromises()
      vi.advanceTimersByTime(1000)
      await flushPromises()
      expect(wrapper.find('[aria-label^="Title of Task c"]').exists()).toBe(false)
      wrapper.unmount()
    })
  })

  it('only shows the roots in “root only” mode', () => {
    const wrapper = mountRows({ childrenMode: 'roots' })
    expect(wrapper.find('[aria-label^="Title of Task c"]').exists()).toBe(false)
    expect(wrapper.find('[aria-label^="Title of Task p"]').exists()).toBe(true)
    expect(wrapper.get('[aria-label="1 sub-item"]')).toBeTruthy()
  })

  it('reports the multiple selection, with the Shift key for a range', async () => {
    const wrapper = mountRows({ selected: new Set(['o']) })
    const box = wrapper.get('input[aria-label="Select Task c"]')
    await box.trigger('click')
    await box.trigger('click', { shiftKey: true })
    expect(wrapper.emitted('select')).toEqual([
      ['c', false],
      ['c', true],
    ])
    expect(
      (wrapper.get('input[aria-label="Select Task o"]').element as HTMLInputElement).checked,
    ).toBe(true)
  })

  it('offers no selection for an item that cannot be edited', () => {
    const wrapper = mountRows({}, { editable: (entry) => entry.id !== 'o' })
    expect(wrapper.find('input[aria-label="Select Task o"]').exists()).toBe(false)
  })

  it('adds an item in a group, then cancels with Escape', async () => {
    const wrapper = mountRows()
    await wrapper.get('button[aria-label^="Add to "]').trigger('click')
    await flushPromises()
    const input = wrapper.get('input[data-add-input]')
    await input.setValue('  Paint  ')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('add')).toEqual([['To do', 'Paint']])
    await wrapper.get('input[data-add-input]').trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('input[data-add-input]').exists()).toBe(false)
  })

  it('hides the add button for a projection list', () => {
    expect(mountRows({ canAdd: false }).find('button[aria-label^="Add to "]').exists()).toBe(false)
  })

  describe('limited rendering', () => {
    const many = Array.from({ length: 130 }, (_, index) => item(`m${index}`, { order: index }))
    const rowsOf = (wrapper: ReturnType<typeof mountRows>) =>
      wrapper.findAll('li[data-dnd-id], li[class*="min-h-11"]')

    it('mounts only a window of rows and offers to show the rest', async () => {
      const wrapper = mountRows({ groups: groupItems(many, ''), all: many })

      expect(rowsOf(wrapper)).toHaveLength(100)
      const more = wrapper.get('button:not([aria-expanded])[class*="text-left"]')
      expect(more.text()).toContain('Show 30 more')
      expect(more.text()).toContain('30 remaining')

      await more.trigger('click')

      expect(rowsOf(wrapper)).toHaveLength(130)
      wrapper.unmount()
    })

    it('keeps the open item mounted even beyond the window', () => {
      const wrapper = mountRows(
        { groups: groupItems(many, ''), all: many },
        { selectedItemId: ref('m125') },
      )

      expect(rowsOf(wrapper)).toHaveLength(101)
      expect(wrapper.text()).toContain('Task m125')
      wrapper.unmount()
    })

    it('mounts no row of a folded group but keeps its counter', async () => {
      const wrapper = mountRows()
      expect(wrapper.text()).toContain('Task p')

      await wrapper.get('button[aria-expanded="true"]').trigger('click')
      await new Promise((resolve) => setTimeout(resolve, 300))

      expect(wrapper.text()).not.toContain('Task p')
      expect(wrapper.get('button[aria-expanded="false"]').text()).toContain('3')
      wrapper.unmount()
    })
  })
})
