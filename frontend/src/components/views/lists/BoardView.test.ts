import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { ListStatus, OrganizationItem } from '@/lib/api'
import { boardColumns } from '@/lib/board'
import { itemMenu } from '@/lib/itemMenu'
import BoardView from './BoardView.vue'

const statuses: ListStatus[] = [
  { id: '1', name: 'To do', color: 'gray', group: 'active' },
  { id: '2', name: 'In progress', color: 'blue', group: 'active' },
  { id: '3', name: 'Done', color: 'green', group: 'done' },
]
const item = (id: string, status: string, extra: Partial<OrganizationItem> = {}) =>
  ({
    id,
    listId: 'l1',
    type: 'task',
    title: `Task ${id}`,
    description: '',
    status,
    order: 1024,
    version: 1,
    ...extra,
  }) as OrganizationItem

function mountBoard(items: OrganizationItem[], props: Record<string, unknown> = {}) {
  return mount(BoardView, {
    attachTo: document.body,
    props: {
      columns: boardColumns(statuses, items),
      statuses,
      manualOrder: true,
      readonly: false,
      selectedId: '',
      linkFor: () => undefined,
      menuFor: (entry: OrganizationItem) =>
        itemMenu({
          item: entry,
          readonlyList: false,
          statuses,
          lists: [{ id: 'l1', name: 'Home' }],
          openMode: 'panel',
          types: [{ id: 'task', name: 'Task' }],
          favorite: false,
        }),
      ...props,
    },
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  })
}

afterEach(() => {
  document.body.innerHTML = ''
})
const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const menuEntry = (id: string) => document.body.querySelector<HTMLElement>(`[data-entry="${id}"]`)

describe('BoardView', () => {
  it('shows the attachments', () => {
    const wrapper = mountBoard([item('a', 'To do')], { attachmentCounts: { a: 2 } })
    expect(wrapper.find('[aria-label="2 attachments"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows the id to copy before the title of the card', () => {
    const wrapper = mountBoard([item('a', 'To do', { publicId: 'HS-394' })])
    const id = wrapper.get('button[aria-label="Copy the ID HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Task a') ?? 0,
    )
    wrapper.unmount()
  })

  it('colors the icon of a column with the color of its status', () => {
    const wrapper = mountBoard([])
    const icon = (name: string) => wrapper.get(`section[aria-label="Column ${name}"] svg`).classes()
    expect(icon('In progress')).toContain('text-tag-blue-fg')
    expect(icon('Done')).toContain('text-tag-green-fg')
    wrapper.unmount()
  })

  it('shows a column per status with the number of cards', () => {
    const wrapper = mountBoard([
      item('a', 'To do'),
      item('b', 'To do'),
      item('c', 'In progress'),
      item('d', 'Done'),
    ])
    expect(
      wrapper.findAll('section[aria-label^="Column"]').map((s) => s.attributes('aria-label')),
    ).toEqual(['Column To do', 'Column In progress', 'Column Done'])
    expect(wrapper.get('[aria-label="Column To do"]').text()).toContain('2')
    expect(wrapper.get('[aria-label="Column In progress"]').text()).toContain('1')
    wrapper.unmount()
  })

  it('moves a card to another column with the keyboard', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    const card = wrapper.get('[data-dnd-id="a"]')
    await card.trigger('keydown', { key: ' ' })
    await card.trigger('keydown', { key: 'ArrowRight' })
    await card.trigger('keydown', { key: ' ' })
    await Promise.resolve()
    const [moved] = wrapper.emitted('move')!
    expect(moved![0]).toMatchObject({ id: 'a' })
    expect(moved!.slice(1, 3)).toEqual(['In progress', 0])
    wrapper.unmount()
  })

  it('only changes the status when a sort is active', async () => {
    const wrapper = mountBoard(
      [item('a', 'To do'), item('b', 'In progress'), item('c', 'In progress')],
      {
        manualOrder: false,
      },
    )
    const card = wrapper.get('[data-dnd-id="a"]')
    await card.trigger('keydown', { key: ' ' })
    await card.trigger('keydown', { key: 'ArrowRight' })
    await card.trigger('keydown', { key: ' ' })
    await Promise.resolve()
    expect(wrapper.emitted('move')![0]!.slice(1, 3)).toEqual(['In progress', 2])
    wrapper.unmount()
  })

  it('opens a real actions menu on the card, not only the columns', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    await wrapper.get('button[aria-label="Actions for Task a"]').trigger('click')
    await settle()
    expect(menuEntry('rename')).not.toBeNull()
    expect(menuEntry('duplicate')).not.toBeNull()
    expect(menuEntry('archive')).not.toBeNull()
    expect(menuEntry('move-column')).not.toBeNull()
    wrapper.unmount()
  })

  it('reports a click on a card to open the task in the mode of the list', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    await wrapper.get('[data-dnd-id="a"]').trigger('click')
    expect(wrapper.emitted('select')).toEqual([['a']])
    wrapper.unmount()
  })

  it('moves a card to a column from the menu, without dragging', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    await wrapper.get('button[aria-label="Actions for Task a"]').trigger('click')
    await settle()
    const column = menuEntry('move-column')!
    column.focus()
    column.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
    await settle()
    expect(menuEntry('move-column:To do')!.getAttribute('aria-checked')).toBe('true')
    menuEntry('move-column:Done')!.click()
    await settle()
    expect(wrapper.emitted('action')![0]).toEqual([
      expect.objectContaining({ id: 'a' }),
      'move-column:Done',
    ])
    wrapper.unmount()
  })

  it('opens the same menu on a right click on the card', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    wrapper
      .get('[data-dnd-id="a"]')
      .element.dispatchEvent(
        new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 5, clientY: 5 }),
      )
    await settle()
    expect(menuEntry('duplicate')).not.toBeNull()
    menuEntry('duplicate')!.click()
    await settle()
    expect(wrapper.emitted('action')![0]).toEqual([
      expect.objectContaining({ id: 'a' }),
      'duplicate',
    ])
    wrapper.unmount()
  })

  it('hides the empty columns by default, but not the one a card is dropped on', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    const sections = () =>
      wrapper.findAll('section[aria-label^="Column"]').map((s) => s.attributes('aria-label'))
    expect(sections()).toEqual(['Column To do'])
    expect(wrapper.get('button[aria-pressed="true"]').text()).toContain('Show empty columns')
    await wrapper.get('button[aria-pressed="true"]').trigger('click')
    // The choice goes up to the view, which sends it back: it is saved with the view.
    expect(wrapper.emitted('showEmpty')).toEqual([[true]])
    expect(sections()).toEqual(['Column To do'])
    await wrapper.setProps({ showEmpty: true })
    expect(sections()).toEqual(['Column To do', 'Column In progress', 'Column Done'])
    // An empty column stays visible while a card is being added to it after empty columns were
    // shown again.
    await wrapper.get('button[aria-label="Add at the top of In progress"]').trigger('click')
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    expect(wrapper.emitted('showEmpty')!.at(-1)).toEqual([false])
    await wrapper.setProps({ showEmpty: false })
    expect(sections()).toEqual(['Column To do', 'Column In progress'])
    wrapper.unmount()
  })

  it('opens again with all the columns when the saved view shows them', () => {
    const wrapper = mountBoard([item('a', 'To do')], { showEmpty: true })
    expect(
      wrapper.findAll('section[aria-label^="Column"]').map((s) => s.attributes('aria-label')),
    ).toEqual(['Column To do', 'Column In progress', 'Column Done'])
    expect(wrapper.get('button[aria-pressed="false"]').text()).toContain('Hide empty columns')
    wrapper.unmount()
  })

  it('limits the columns to the ones chosen in the view', () => {
    const wrapper = mountBoard([item('a', 'To do'), item('b', 'In progress')], {
      visibleStatuses: ['In progress'],
    })
    expect(
      wrapper.findAll('section[aria-label^="Column"]').map((s) => s.attributes('aria-label')),
    ).toEqual(['Column In progress'])
    wrapper.unmount()
  })

  it('only shows the fields configured in the view on the cards', () => {
    const fields = new Map([
      ['tags', { id: 'tags', listId: 'l1', name: 'Labels', type: 'tags', version: 1 }],
      ['priority', { id: 'priority', listId: 'l1', name: 'Priority', type: 'text', version: 1 }],
    ])
    const entry = item('a', 'To do', {
      title: 'Card',
      type: 'Special type',
      dueAt: '2026-12-01T00:00:00Z',
      fields: {
        tags: { type: 'tags', options: ['urgent'] },
        priority: { type: 'text', text: 'High' },
      },
    })
    const wrapper = mountBoard([entry], {
      columnIds: ['title', 'field:priority'],
      fieldById: fields,
    })

    expect(wrapper.text()).toContain('Priority')
    expect(wrapper.text()).toContain('High')
    expect(wrapper.text()).not.toContain('urgent')
    expect(wrapper.text()).not.toContain('Special type')
    expect(wrapper.find('input[aria-label="Due date of Card"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows the standard properties and the tags when they are configured', () => {
    const fields = new Map([
      ['tags', { id: 'tags', listId: 'l1', name: 'Labels', type: 'tags', version: 1 }],
    ])
    const wrapper = mountBoard(
      [
        item('a', 'To do', {
          title: 'Card',
          type: 'Special type',
          dueAt: '2026-12-01T00:00:00Z',
          fields: { tags: { type: 'tags', options: ['urgent'] } },
        }),
      ],
      {
        columnIds: ['title', 'type', 'dueAt', 'field:tags'],
        fieldById: fields,
      },
    )

    expect(wrapper.text()).toContain('Special type')
    expect(wrapper.text()).toContain('urgent')
    expect(wrapper.find('input[aria-label="Due date of Card"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('keeps the empty columns visible and their targets reachable with the keyboard', async () => {
    const wrapper = mountBoard([item('a', 'To do')], {
      readonly: true,
      showEmpty: true,
      movable: () => true,
    })
    const sections = () =>
      wrapper.findAll('section[aria-label^="Column"]').map((s) => s.attributes('aria-label'))
    expect(sections()).toEqual(['Column To do', 'Column In progress', 'Column Done'])
    const card = wrapper.get('[data-dnd-id="a"]')
    await card.trigger('keydown', { key: ' ' })
    await card.trigger('keydown', { key: 'ArrowRight' })
    await card.trigger('keydown', { key: ' ' })
    await Promise.resolve()
    expect(wrapper.emitted('move')![0]!.slice(1, 3)).toEqual(['In progress', 0])
    expect(wrapper.get('button[aria-pressed]').attributes('aria-pressed')).toBe('false')
    wrapper.unmount()
  })

  it('offers no hiding when no column is empty', () => {
    const wrapper = mountBoard([item('a', 'To do'), item('b', 'In progress'), item('c', 'Done')])
    expect(wrapper.find('button[aria-pressed]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows the status of each column with an icon and its counter', () => {
    const wrapper = mountBoard([item('a', 'Done')])
    const done = wrapper.get('section[aria-label="Column Done"]')
    expect(done.find('svg[data-kind="done"]').exists()).toBe(true)
    expect(done.get('[aria-label="1 item"]').text()).toBe('1')
    wrapper.unmount()
  })

  it('adds a card from the button of the status', async () => {
    const wrapper = mountBoard([])
    await wrapper
      .findAll('button')
      .find((button) => button.attributes('aria-label') === 'Add at the top of In progress')!
      .trigger('click')
    const input = wrapper.get('input[aria-label="Title of the new item in In progress"]')
    await input.setValue('  Paint  ')
    await wrapper.get('form[aria-label="Add to In progress"]').trigger('submit')
    expect(wrapper.emitted('add')![0]).toEqual(['In progress', 'Paint'])
    wrapper.unmount()
  })

  it('places the add button next to the status and the form at the start of the column', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    const header = wrapper.get('[aria-label="Column To do"] header')
    const addButton = header.get('button[aria-label="Add at the top of To do"]')
    const statusHeading = header.get('h3')
    expect(
      statusHeading.element.compareDocumentPosition(addButton.element) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()

    await addButton.trigger('click')
    const column = wrapper.get('[aria-label="Column To do"] ul')
    expect(column.find('form[aria-label="Add to To do"]').exists()).toBe(true)
    expect(column.element.firstElementChild?.querySelector('form')).not.toBeNull()
    wrapper.unmount()
  })

  it('opens the item from its title instead of renaming it', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    await wrapper.get('[data-dnd-id="a"] a').trigger('click')
    expect(wrapper.emitted('select')).toEqual([['a']])
    expect(wrapper.find('input').exists()).toBe(false)
    wrapper.unmount()
  })

  it('renames a card in place and cancels with Escape', async () => {
    const wrapper = mountBoard([item('a', 'To do')])
    const open = () => wrapper.get('[data-dnd-id="a"] a')
    await open().trigger('keydown', { key: 'F2' })
    let input = wrapper.get('input[aria-label="Title of Task a"]')
    await input.setValue('Other title')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('rename')![0]).toEqual([
      expect.objectContaining({ id: 'a' }),
      'Other title',
    ])
    await open().trigger('keydown', { key: 'F2' })
    input = wrapper.get('input[aria-label="Title of Task a"]')
    await input.setValue('Skipped')
    await input.trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('rename')).toHaveLength(1)
    wrapper.unmount()
  })

  it('locks the cards linked to another task and the read-only lists', () => {
    const linked = item('l', 'To do', { sourceRef: { domain: 'item', id: 'p' } })
    const wrapper = mountBoard([linked, item('a', 'To do')])
    expect(wrapper.get('[data-dnd-id="l"]').attributes('tabindex')).toBeUndefined()
    expect(wrapper.get('[data-dnd-id="a"]').attributes('tabindex')).toBe('0')
    wrapper.unmount()

    const projection = mountBoard([item('a', 'To do')], { readonly: true })
    expect(projection.find('select').exists()).toBe(false)
    expect(projection.text()).not.toContain('Add')
    projection.unmount()
  })

  it('mounts only a window of cards per column, and keeps the open card mounted', async () => {
    const items = Array.from({ length: 260 }, (_, index) =>
      item(`b${index}`, 'To do', { order: index }),
    )
    const wrapper = mountBoard(items, { selectedId: 'b250' })
    await settle()
    const column = () => wrapper.get('[aria-label="Column To do"]')

    expect(column().findAll('[data-dnd-id]')).toHaveLength(101)
    expect(column().find('[data-dnd-id="b250"]').exists()).toBe(true)
    expect(column().text()).toContain('Show 159 more')

    await column().get('button[class*="text-left"]').trigger('click')

    expect(column().findAll('[data-dnd-id]')).toHaveLength(260)
    wrapper.unmount()
  })
})
