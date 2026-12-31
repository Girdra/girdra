import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { itemMenu, type MenuEntry } from '@/lib/itemMenu'
import ItemActionsMenu from './ItemActionsMenu.vue'
import ItemContextMenu from './ItemContextMenu.vue'

const LONG = 'Prepare the grant application for the energy renovation of the roof'
const entries: MenuEntry[] = itemMenu({
  item: {
    id: 'i1',
    listId: 'l1',
    type: 'task',
    title: LONG,
    description: '',
    status: 'To do',
    order: 1,
    version: 1,
  },
  readonlyList: false,
  statuses: [
    { id: 's1', name: 'To do', group: 'active' },
    { id: 's2', name: 'Done', group: 'done' },
  ],
  lists: [
    { id: 'l1', name: 'Home' },
    { id: 'l2', name: LONG },
  ],
  openMode: 'panel',
  types: [{ id: 'task', name: 'Task' }],
  favorite: false,
})

let wrapper: ReturnType<typeof mount> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})

const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const press = async (key: string, target: Element = document.activeElement ?? document.body) => {
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  await settle()
}
const menuEntry = (id: string) => document.body.querySelector<HTMLElement>(`[data-entry="${id}"]`)
const items = () =>
  [...document.body.querySelectorAll<HTMLElement>('[role="menu"] > [role^="menuitem"]')].map(
    (el) => el.dataset.entry,
  )

describe('ItemActionsMenu (“⋯”)', () => {
  const mountMenu = () => {
    wrapper = mount(ItemActionsMenu, {
      props: { label: 'Actions for the task', entries },
      attachTo: document.body,
    })
    return wrapper
  }
  const trigger = () => wrapper!.get('button[aria-label="Actions for the task"]')

  it('opens a real actions menu, not only a list of destinations', async () => {
    mountMenu()
    await trigger().trigger('click')
    await settle()
    expect(items()).toEqual(
      expect.arrayContaining(['open', 'rename', 'duplicate', 'copy-link', 'archive']),
    )
    expect(items()).toContain('move-list')
    expect(items()).toContain('move-column')
    expect(items().length).toBeGreaterThan(10)
  })

  it('emits the chosen action', async () => {
    mountMenu()
    await trigger().trigger('click')
    await settle()
    menuEntry('rename')!.click()
    await settle()
    expect(wrapper!.emitted('select')).toEqual([['rename']])
    expect(document.body.querySelector('[role="menu"]')).toBeNull()
  })

  it('opens the choice of the assignee even on a list whose old visibility field is private', async () => {
    mountMenu()
    await trigger().trigger('click')
    await settle()
    const assign = menuEntry('assign')!
    expect(assign.getAttribute('data-disabled')).toBeNull()
    assign.click()
    await settle()
    expect(wrapper!.emitted('select')).toEqual([['assign']])
  })

  it('opens a submenu with the keyboard and checks the current value', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    const column = menuEntry('move-column')!
    column.focus()
    await press('ArrowRight', column)
    expect(menuEntry('move-column:To do')?.getAttribute('aria-checked')).toBe('true')
    expect(menuEntry('move-column:Done')?.getAttribute('aria-checked')).toBe('false')
    menuEntry('move-column:Done')!.click()
    await settle()
    expect(wrapper!.emitted('select')).toEqual([['move-column:Done']])
  })

  it('closes with Escape and gives the focus back to the trigger', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    expect(document.body.querySelector('[role="menu"]')).not.toBeNull()
    await press('Escape')
    expect(document.body.querySelector('[role="menu"]')).toBeNull()
    expect(document.activeElement).toBe(trigger().element)
  })

  it('cuts off the long labels of the submenu and keeps the full text in a tooltip', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    const list = menuEntry('move-list')!
    list.focus()
    await press('ArrowRight', list)
    const option = menuEntry('move-list:l2')!
    const label = option.querySelector('span[title]')!
    expect(label.className).toContain('truncate')
    expect(label.getAttribute('title')).toBe(LONG)
  })

  it('gives the menu a danger look for the archiving', async () => {
    mountMenu()
    await trigger().trigger('click')
    await settle()
    expect(menuEntry('archive')!.getAttribute('data-variant')).toBe('destructive')
  })
})

describe('ItemContextMenu (right click)', () => {
  it('opens the same menu on a right click', async () => {
    wrapper = mount(ItemContextMenu, {
      props: { label: 'Actions for the row', entries },
      slots: { default: '<div data-testid="row">Row</div>' },
      attachTo: document.body,
    })
    const row = wrapper.get('[data-testid="row"]').element
    row.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }),
    )
    await settle()
    expect(items()).toContain('rename')
    menuEntry('duplicate')!.click()
    await settle()
    expect(wrapper.emitted('select')).toEqual([['duplicate']])
  })
})
