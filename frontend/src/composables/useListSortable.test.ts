import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { computed, defineComponent, h, nextTick, ref } from 'vue'
import type { OrganizationItem } from '@/lib/api'
import { groupItems, type ViewState } from '@/lib/listViews'
import { useListSortable } from './useListSortable'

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
// a ─ b ─ c (grandchild); d root; e imported from an external source
const items = [
  item('a'),
  item('b', { parentId: 'a' }),
  item('c', { parentId: 'b' }),
  item('d'),
  item('e', { sourceRef: { domain: 'github', id: '1' } }),
]

function setup(state: Partial<ViewState> = {}, withParent = true) {
  const viewState = ref({ groupBy: 'status', children: 'separate', ...state } as ViewState)
  const setParent = vi.fn()
  const move = vi.fn()
  let sortable!: ReturnType<typeof useListSortable>
  const wrapper = mount(
    defineComponent({
      setup() {
        const listItems = computed(() => items)
        sortable = useListSortable({
          groups: computed(() => groupItems(items, 'status')),
          listItems,
          viewState,
          manualOrder: computed(() => true),
          editable: () => true,
          ...(withParent ? { setParent } : {}),
          move,
        })
        return () => h('div')
      },
    }),
  )
  return { sortable, viewState, setParent, move, wrapper }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('useListSortable', () => {
  it('lets rows be dragged as separate rows and as roots only (positions and links)', () => {
    for (const children of ['separate', 'roots'] as const) {
      const { sortable, wrapper } = setup({ children })
      expect(sortable.itemProps('d', 'z')['aria-roledescription']).toBe('draggable item')
      wrapper.unmount()
    }
  })

  it('lets rows be dragged as a tree and in groups, for the parent/child link only', () => {
    for (const children of ['tree', 'grouped'] as const) {
      const { sortable, wrapper } = setup({ children })
      expect(sortable.itemProps('d', 'z')['aria-roledescription']).toBe('draggable item')
      expect(sortable.itemProps('e', 'z')['aria-roledescription']).toBeUndefined()
      wrapper.unmount()
    }
  })

  it('lets nothing be dragged as a tree without the “parent” action (read-only)', () => {
    const { sortable, wrapper } = setup({ children: 'tree' }, false)
    expect(sortable.itemProps('d', 'z')['aria-roledescription']).toBeUndefined()
    wrapper.unmount()
  })

  it('as a tree, Shift+→ links to the previous row and Shift+← goes up to the grandparent', async () => {
    const { sortable, setParent, wrapper } = setup({ children: 'tree' })
    const host = mount(
      defineComponent({
        render: () =>
          h(
            'div',
            { ...sortable.zoneProps('status:To do') },
            ['a', 'b', 'c', 'd'].map((id) =>
              h('div', { key: id, ...sortable.itemProps(id, 'status:To do') }),
            ),
          ),
      }),
      { attachTo: document.body },
    )
    const press = async (id: string, key: string) => {
      document
        .querySelector(`[data-dnd-id="${id}"]`)!
        .dispatchEvent(new KeyboardEvent('keydown', { key, shiftKey: true, bubbles: true }))
      await nextTick()
    }
    await press('d', 'ArrowRight')
    expect(setParent).toHaveBeenLastCalledWith([expect.objectContaining({ id: 'd' })], 'c')
    // “c” is the grandchild: child of “b”, itself a child of “a”; it moves up below “a”.
    await press('c', 'ArrowLeft')
    expect(setParent).toHaveBeenLastCalledWith([expect.objectContaining({ id: 'c' })], 'a')
    // “b” moves up to the first level.
    await press('b', 'ArrowLeft')
    expect(setParent).toHaveBeenLastCalledWith([expect.objectContaining({ id: 'b' })], '')
    host.unmount()
    wrapper.unmount()
  })
})
