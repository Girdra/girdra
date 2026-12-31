import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import ActionMenu from './ActionMenu.vue'

const items = [
  { id: 'edit', label: 'Edit' },
  { id: 'up', label: 'Move up', disabled: true },
  { id: 'archive', label: 'Archive', danger: true },
]
let wrapper: ReturnType<typeof mount<typeof ActionMenu>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
// reka-ui menu: opens with a click or the keyboard, its content is in a portal of the body.
const mountMenu = () => {
  wrapper = mount(ActionMenu, { props: { label: 'Actions', items }, attachTo: document.body })
  return wrapper
}
const trigger = () => wrapper!.get('button[aria-label="Actions"]')
const entries = () => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')]
const menu = () => document.body.querySelector('[role="menu"]')
const open = async () => {
  await trigger().trigger('click')
  await flushPromises()
}
const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const press = async (key: string, target: Element = document.activeElement ?? document.body) => {
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  // the focus comes back to the trigger after the menu exits (Presence)
  await settle()
}

describe('ActionMenu', () => {
  it('opens on click and announces its state', async () => {
    mountMenu()
    expect(trigger().attributes('aria-expanded')).toBe('false')
    await open()
    expect(trigger().attributes('aria-expanded')).toBe('true')
    expect(trigger().attributes('aria-haspopup')).toBe('menu')
    expect(menu()?.getAttribute('aria-label')).toBe('Actions')
    expect(entries().map((entry) => entry.textContent?.trim())).toEqual([
      'Edit',
      'Move up',
      'Archive',
    ])
  })

  it('opens with the keyboard and focuses the first enabled choice', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    expect(menu()).not.toBeNull()
    expect(document.activeElement).toBe(entries()[0])
  })

  it('emits the choice and closes, giving the focus back to the button', async () => {
    const component = mountMenu()
    await open()
    entries()[2]!.click()
    await settle()
    expect(component.emitted('select')).toEqual([['archive']])
    expect(menu()).toBeNull()
    expect(document.activeElement).toBe(trigger().element)
  })

  it('does not offer a disabled choice', async () => {
    const component = mountMenu()
    await open()
    expect(entries()[1]!.getAttribute('data-disabled')).not.toBeNull()
    entries()[1]!.click()
    await flushPromises()
    expect(component.emitted('select')).toBeUndefined()
  })

  it('moves with the arrows and skips the disabled choices, with Home and End', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    expect(document.activeElement).toBe(entries()[0])
    await press('ArrowDown')
    expect(document.activeElement).toBe(entries()[2])
    await press('ArrowDown')
    expect(document.activeElement).toBe(entries()[0])
    await press('ArrowUp')
    expect(document.activeElement).toBe(entries()[2])
    await press('Home')
    expect(document.activeElement).toBe(entries()[0])
    await press('End')
    expect(document.activeElement).toBe(entries()[2])
  })

  it('closes with Escape and gives the focus back to the button', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    expect(menu()).not.toBeNull()
    await press('Escape')
    expect(menu()).toBeNull()
    expect(document.activeElement).toBe(trigger().element)
  })

  it('makes a destructive choice look different', async () => {
    mountMenu()
    await open()
    expect(entries()[2]!.getAttribute('data-variant')).toBe('destructive')
    expect(entries()[0]!.getAttribute('data-variant')).toBe('default')
  })
})
