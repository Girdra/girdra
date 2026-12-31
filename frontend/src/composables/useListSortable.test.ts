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
  title: `Tâche ${id}`,
  description: '',
  status: 'À faire',
  order: 1,
  version: 1,
  ...extra,
})
// a ─ b ─ c (petit-enfant) ; d racine ; e importé d'une source externe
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
  it('permet de glisser en lignes séparées et en racine seule (positions et liens)', () => {
    for (const children of ['separate', 'roots'] as const) {
      const { sortable, wrapper } = setup({ children })
      expect(sortable.itemProps('d', 'z')['aria-roledescription']).toBe('élément déplaçable')
      wrapper.unmount()
    }
  })

  it('permet de glisser en arbre et en lignes groupées, pour le lien parent/enfant seulement', () => {
    for (const children of ['tree', 'grouped'] as const) {
      const { sortable, wrapper } = setup({ children })
      expect(sortable.itemProps('d', 'z')['aria-roledescription']).toBe('élément déplaçable')
      expect(sortable.itemProps('e', 'z')['aria-roledescription']).toBeUndefined()
      wrapper.unmount()
    }
  })

  it('ne rend rien déplaçable en arbre sans action « parent » (lecture seule)', () => {
    const { sortable, wrapper } = setup({ children: 'tree' }, false)
    expect(sortable.itemProps('d', 'z')['aria-roledescription']).toBeUndefined()
    wrapper.unmount()
  })

  it('en arbre, Maj+→ rattache à la ligne précédente et Maj+← remonte au grand-parent', async () => {
    const { sortable, setParent, wrapper } = setup({ children: 'tree' })
    const host = mount(
      defineComponent({
        render: () =>
          h(
            'div',
            { ...sortable.zoneProps('status:À faire') },
            ['a', 'b', 'c', 'd'].map((id) =>
              h('div', { key: id, ...sortable.itemProps(id, 'status:À faire') }),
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
    // « c » est le petit-enfant de « b », lui-même enfant de « a » : il remonte sous « a ».
    await press('c', 'ArrowLeft')
    expect(setParent).toHaveBeenLastCalledWith([expect.objectContaining({ id: 'c' })], 'a')
    // « b » remonte au premier niveau.
    await press('b', 'ArrowLeft')
    expect(setParent).toHaveBeenLastCalledWith([expect.objectContaining({ id: 'b' })], '')
    host.unmount()
    wrapper.unmount()
  })
})
