import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { ViewTab } from '@/lib/listViews'
import ViewsBar from './ViewsBar.vue'

const tab = (id: string, extra: Partial<ViewTab> = {}): ViewTab => ({
  id,
  name: id,
  kind: 'table',
  icon: '',
  pinned: false,
  protected: false,
  isDefault: false,
  builtin: false,
  ...extra,
})
const tabs = [
  tab('builtin:list:l', { name: 'List', kind: 'list', builtin: true, pinned: true }),
  tab('builtin:table:l', { name: 'Table', builtin: true, pinned: true }),
  tab('a', { name: 'Follow-up', pinned: true, isDefault: true }),
  tab('b', { name: 'Archive' }),
  tab('c', { name: 'Kept', protected: true }),
]

let wrapper: ReturnType<typeof mount<typeof ViewsBar>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
const mountBar = (activeId = 'a') => {
  wrapper = mount(ViewsBar, { props: { tabs, activeId }, attachTo: document.body })
  return wrapper
}
// reka-ui menus: content in a portal of the body, after one render cycle.
const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const openMenu = async (name: string) => {
  // the actions menu is that of the active view: activate it first
  await wrapper!.setProps({ activeId: tabs.find((entry) => entry.name === name)!.id })
  await wrapper!.get(`button[aria-label="Actions for the view ${name}"]`).trigger('click')
  await settle()
}
const menuEntry = (label: string) =>
  [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((item) =>
    item.textContent?.includes(label),
  )!
const choose = async (label: string) => {
  menuEntry(label).click()
  await settle()
}
const isDisabled = (label: string) => menuEntry(label).getAttribute('data-disabled') !== null

describe('ViewsBar', () => {
  it('exposes the views as accessible tabs with the active one selected', () => {
    const bar = mountBar()
    expect(bar.get('[role="tablist"]').attributes('aria-label')).toBe('List views')
    const entries = bar.findAll('[role="tab"]')
    expect(entries.map((entry) => entry.text())).toEqual([
      'List',
      'Table',
      'Follow-up',
      'Archive',
      'Kept',
    ])
    expect(entries.map((entry) => entry.attributes('aria-selected'))).toEqual([
      'false',
      'false',
      'true',
      'false',
      'false',
    ])
    expect(entries.map((entry) => entry.attributes('tabindex'))).toEqual([
      '-1',
      '-1',
      '0',
      '-1',
      '-1',
    ])
    expect(bar.find('[aria-label="Default view"]').exists()).toBe(true)
    expect(bar.find('[aria-label="Protected view"]').exists()).toBe(true)
  })

  it('selects a view on click', async () => {
    const bar = mountBar()
    await bar.findAll('[role="tab"]')[3]!.trigger('click')
    expect(bar.emitted('select')).toEqual([['b']])
  })

  it('reorders the custom views by drag and drop, without moving the built-in ones', async () => {
    const bar = mountBar()
    const entries = bar.findAll('[role="tab"]')
    await entries[3]!.trigger('dragstart')
    await entries[4]!.trigger('drop')
    expect(bar.emitted('move')).toEqual([['b', 1]])
    await entries[0]!.trigger('dragstart')
    await entries[3]!.trigger('drop')
    expect(bar.emitted('move')).toHaveLength(1)
  })

  describe('drag and drop: left half = before, right half = after', () => {
    const many = [
      tab('builtin:list:l', { name: 'List', kind: 'list', builtin: true, pinned: true }),
      tab('b'),
      tab('c'),
      tab('d'),
      tab('e'),
    ]
    const drag = async (from: string, to: string, x: number) => {
      wrapper = mount(ViewsBar, { props: { tabs: many, activeId: 'b' }, attachTo: document.body })
      const entries = wrapper.findAll('[role="tab"]')
      const target = entries[many.findIndex((entry) => entry.id === to)]!
      target.element.getBoundingClientRect = () => ({ left: 0, width: 100 }) as DOMRect
      await entries[many.findIndex((entry) => entry.id === from)]!.trigger('dragstart')
      const over = new Event('dragover', { bubbles: true, cancelable: true })
      Object.defineProperty(over, 'clientX', { value: x })
      target.element.dispatchEvent(over)
      await wrapper.vm.$nextTick()
      const hint = target.classes().join(' ')
      await target.trigger('drop', { clientX: x })
      return { hint, accepted: over.defaultPrevented }
    }

    it('places the view before the view aimed at on its left half, with a 2 px line', async () => {
      const { hint, accepted } = await drag('b', 'd', 20)
      expect(accepted).toBe(true)
      expect(hint).toContain('shadow-[inset_2px_0_0_var(--color-border-brand)]')
      expect(wrapper!.emitted('move')).toEqual([['b', 1]])
    })

    it('places the view after the view aimed at on its right half', async () => {
      const { hint } = await drag('b', 'd', 80)
      expect(hint).toContain('shadow-[inset_-2px_0_0_var(--color-border-brand)]')
      expect(wrapper!.emitted('move')).toEqual([['b', 2]])
    })

    it('moves to the start by several places at once', async () => {
      await drag('e', 'b', 20)
      expect(wrapper!.emitted('move')).toEqual([['e', -3]])
    })

    it('refuses a drop that changes nothing', async () => {
      const { accepted } = await drag('b', 'c', 20) // before c: already right before it
      expect(accepted).toBe(false)
      expect(wrapper!.emitted('move')).toBeUndefined()
    })

    it('fades the grabbed tab to 0.4 opacity', async () => {
      wrapper = mount(ViewsBar, { props: { tabs: many, activeId: 'b' }, attachTo: document.body })
      const entries = wrapper.findAll('[role="tab"]')
      await entries[2]!.trigger('dragstart')
      expect(entries[2]!.classes()).toContain('opacity-40')
      await entries[2]!.trigger('dragend')
      expect(entries[2]!.classes()).not.toContain('opacity-40')
    })
  })

  it('moves a custom view to the first position when it is dropped on a built-in view', async () => {
    const bar = mountBar()
    const entries = bar.findAll('[role="tab"]')
    await entries[4]!.trigger('dragstart')
    await entries[0]!.trigger('drop')
    expect(bar.emitted('move-to-start')).toEqual([['c']])
  })

  it('moves with the arrows, goes back to the start and jumps to the end', async () => {
    const bar = mountBar()
    const entries = () => bar.findAll('[role="tab"]')
    await entries()[2]!.trigger('keydown', { key: 'ArrowRight' })
    await entries()[4]!.trigger('keydown', { key: 'ArrowRight' })
    await entries()[0]!.trigger('keydown', { key: 'ArrowLeft' })
    await entries()[2]!.trigger('keydown', { key: 'Home' })
    await entries()[2]!.trigger('keydown', { key: 'End' })
    expect(bar.emitted('select')).toEqual([
      ['b'],
      ['builtin:list:l'],
      ['c'],
      ['builtin:list:l'],
      ['c'],
    ])
  })

  it('adds a view from the “View” button', async () => {
    const bar = mountBar()
    await bar
      .findAll('button')
      .find((button) => button.text() === 'View')!
      .trigger('click')
    expect(bar.emitted('add')).toHaveLength(1)
  })

  it('only offers the CSV export in the menu of the active built-in view', async () => {
    const bar = mountBar('builtin:list:l')
    const menu = bar.find('button[aria-label="Actions for the view List"]')
    expect(menu.exists()).toBe(true)
    await menu.trigger('click')
    await settle()
    expect(document.body.textContent).toContain('Export the view as CSV')
    expect(document.body.textContent).not.toContain('Rename')
    expect(bar.find('[role="tablist"] button[aria-haspopup]').exists()).toBe(false)
    const custom = mountBar('a')
    expect(custom.find('button[aria-label="Actions for the view Follow-up"]').exists()).toBe(true)
    // a tab only contains its button: the menu is outside the tab list
    expect(custom.find('[role="tablist"] button[aria-haspopup]').exists()).toBe(false)
  })

  it('offers a menu to the persisted standard views', async () => {
    const standard = tab('house:install:l:list', {
      name: 'List',
      kind: 'list',
      pinned: true,
      standard: true,
    })
    wrapper = mount(ViewsBar, { props: { tabs: [standard], activeId: standard.id } })
    expect(wrapper.find('button[aria-label="Actions for the view List"]').exists()).toBe(true)
    await wrapper.get('button[aria-label="Actions for the view List"]').trigger('click')
    await settle()
    expect(isDisabled('Delete')).toBe(true)
  })

  it('emits each action of the menu of a view', async () => {
    const bar = mountBar()
    await openMenu('Archive')
    expect(document.body.querySelector('[role="menu"]')?.getAttribute('aria-label')).toBe(
      'Actions for the view Archive',
    )
    for (const label of [
      'Pin',
      'Open by default',
      'Duplicate',
      'Copy the link',
      'Protect the view',
      'Move right',
    ]) {
      await choose(label)
      await openMenu('Archive')
    }
    expect(bar.emitted('toggle-pin')).toEqual([['b']])
    expect(bar.emitted('toggle-default')).toEqual([['b']])
    expect(bar.emitted('duplicate')).toEqual([['b']])
    expect(bar.emitted('copy-link')).toEqual([['b']])
    expect(bar.emitted('toggle-protected')).toEqual([['b']])
    expect(bar.emitted('move')).toEqual([['b', 1]])
  })

  it('labels follow the state: pinned, default, protected', async () => {
    mountBar()
    await openMenu('Follow-up')
    expect(menuEntry('Unpin')).toBeTruthy()
    expect(menuEntry('Do not open by default')).toBeTruthy()
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await settle()
  })

  it('disables the changes of a protected view, with the reason', async () => {
    mountBar()
    await openMenu('Kept')
    expect(menuEntry('Remove the protection')).toBeTruthy()
    for (const label of ['Rename', 'Open by default', 'Change the icon', 'Delete', 'Move'])
      expect(isDisabled(label), label).toBe(true)
    expect(menuEntry('Rename').textContent).toContain('Protected view')
    expect(isDisabled('Duplicate')).toBe(false)
    expect(isDisabled('Remove the protection')).toBe(false)
  })

  it('disables the move at both ends of its group', async () => {
    mountBar()
    await openMenu('Follow-up')
    expect(isDisabled('Move left')).toBe(true)
    expect(isDisabled('Move right')).toBe(true)
    expect(menuEntry('Move left').textContent).toContain('first position')
  })

  it('opens the same menu on a right click on a tab', async () => {
    mountBar()
    wrapper!
      .findAll('[role="tab"]')[3]!
      .element.dispatchEvent(
        new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 4, clientY: 4 }),
      )
    await settle()
    expect(document.body.querySelector('[role="menu"]')).not.toBeNull()
    expect(menuEntry('Duplicate')).toBeTruthy()
  })

  it('marks the active view as edited', () => {
    wrapper = mount(ViewsBar, {
      props: { tabs, activeId: 'a', modified: true },
      attachTo: document.body,
    })
    const entries = wrapper.findAll('[role="tab"]')
    expect(entries[2]!.text()).toContain('(changed)')
    expect(entries[3]!.text()).not.toContain('(changed)')
  })

  it('also marks a view that is not open but keeps changes', () => {
    wrapper = mount(ViewsBar, {
      props: { tabs, activeId: 'a', modifiedIds: [tabs[3]!.id] },
      attachTo: document.body,
    })
    const entries = wrapper.findAll('[role="tab"]')
    expect(entries[2]!.text()).not.toContain('(changed)')
    expect(entries[3]!.text()).toContain('(changed)')
  })

  it('shows that a view is pinned without relying on the color alone', () => {
    const bar = mountBar()
    expect(bar.findAll('[aria-label="Pinned view"]')).toHaveLength(1)
  })

  it('renames after typing in the dialog', async () => {
    const bar = mountBar()
    await openMenu('Archive')
    await choose('Rename')
    const input = document.body.querySelector<HTMLInputElement>('input[maxlength="80"]')!
    expect(input.value).toBe('Archive')
    input.value = '  Old ones '
    input.dispatchEvent(new Event('input'))
    document.body.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await bar.vm.$nextTick()
    expect(bar.emitted('rename')).toEqual([['b', 'Old ones']])
  })

  it('asks for a confirmation before deleting', async () => {
    const bar = mountBar()
    await openMenu('Archive')
    await choose('Delete')
    expect(document.body.textContent).toContain('will be archived')
    expect(bar.emitted('remove')).toBeUndefined()
    const confirm = [...document.body.querySelectorAll('button')].find(
      (button) => button.textContent === 'Delete the view',
    )!
    confirm.click()
    await bar.vm.$nextTick()
    expect(bar.emitted('remove')).toEqual([['b']])
  })

  it('chooses an icon or goes back to the one of the type', async () => {
    const bar = mountBar()
    await openMenu('Archive')
    await choose('Change the icon')
    document.body.querySelector<HTMLElement>('button[aria-label="Star"]')!.click()
    await settle()
    await openMenu('Archive')
    await choose('Change the icon')
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('Icon of the type'))!
      .click()
    await bar.vm.$nextTick()
    expect(bar.emitted('icon')).toEqual([
      ['b', 'star'],
      ['b', ''],
    ])
  })
})
