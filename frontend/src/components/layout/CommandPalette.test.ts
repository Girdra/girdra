import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { PaletteItem } from '@/lib/palette'
import CommandPalette from './CommandPalette.vue'

afterEach(() => {
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const input = () =>
  document.body.querySelector<HTMLInputElement>('input[aria-label="Search for an action"]')!
const options = () => [...document.body.querySelectorAll('[role="option"]')]
const labels = () => options().map((option) => option.querySelector('.truncate')?.textContent)
const groupNames = () =>
  [...document.body.querySelectorAll('.ds-overline')].map((label) => label.textContent?.trim())
const type = async (value: string) => {
  const field = input()
  field.value = value
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await settle()
}
const press = async (key: string, init: KeyboardEventInit = {}) => {
  input().dispatchEvent(
    new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }),
  )
  await settle()
}

function mountPalette(extra: Record<string, unknown> = {}) {
  const action = vi.fn()
  const wrapper = mount(CommandPalette, {
    attachTo: document.body,
    props: {
      open: true,
      navigation: [
        {
          label: 'Purchases',
          description: 'Track the supplies',
          to: '/lists?listId=achats',
        },
      ],
      actions: [{ label: 'New purchase', description: 'Quick entry', action }],
      lists: [{ label: 'Groceries', description: 'Home', action: vi.fn() }],
      items: [
        { label: 'Call the plumber', description: 'Home', to: '/lists?listId=l1&item=i1' },
        { label: 'Paint the living room', description: 'Home', to: '/lists?listId=l1&item=i2' },
      ] satisfies PaletteItem[],
      ...extra,
    },
  })
  return { wrapper, action }
}

describe('CommandPalette', () => {
  it('is a named dialog, with a labelled field and keyboard help', async () => {
    const { wrapper } = mountPalette()
    await settle()
    const dialog = document.body.querySelector('[role="dialog"]')!
    expect(dialog.getAttribute('aria-labelledby')).toBeTruthy()
    expect(dialog.textContent).toContain('Search for an action')
    expect(document.activeElement).toBe(input())
    expect(dialog.querySelector('footer')?.textContent).toContain('open on the side')
    wrapper.unmount()
  })

  it('groups actions, lists and pages, without items until something is typed', async () => {
    const { wrapper } = mountPalette()
    await settle()
    expect(groupNames()).toEqual(['Actions', 'Lists', 'Pages'])
    expect(labels()).toEqual(['New purchase', 'Groceries', 'Purchases'])
    wrapper.unmount()
  })

  it('searches the items, whatever the accents and the case', async () => {
    const { wrapper } = mountPalette()
    await settle()
    await type('PLUMBER')
    expect(groupNames()).toEqual(['Items'])
    expect(labels()).toEqual(['Call the plumber'])
    await type('new')
    expect(labels()).toEqual(['New purchase'])
    wrapper.unmount()
  })

  it('announces that there is no result', async () => {
    const { wrapper } = mountPalette()
    await settle()
    await type('zzz')
    expect(document.body.textContent).toContain('No results for “zzz”.')
    wrapper.unmount()
  })

  it('runs the highlighted result with Enter then closes', async () => {
    const { wrapper, action } = mountPalette()
    await settle()
    await type('new')
    await press('Enter')
    expect(action).toHaveBeenCalledOnce()
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('opens with Enter an item loaded after typing', async () => {
    const { wrapper } = mountPalette({ items: [], loadingItems: true })
    const action = vi.fn()
    await settle()
    await type('paint')
    await wrapper.setProps({
      items: [{ label: 'Paint the living room', action }],
      loadingItems: false,
    })
    await settle()
    await press('Enter')
    expect(action).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('keeps the current choice when items arrive later', async () => {
    const { wrapper, action } = mountPalette({ items: [], loadingItems: true })
    const late = vi.fn()
    await settle()
    await type('new')
    await wrapper.setProps({ items: [{ label: 'New sink', action: late }] })
    await settle()
    await press('Enter')
    expect(action).toHaveBeenCalledOnce()
    expect(late).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('moves with the arrows', async () => {
    const { wrapper } = mountPalette()
    await settle()
    const highlighted = () =>
      document.body.querySelector('[role="option"][data-highlighted]')?.querySelector('.truncate')
        ?.textContent
    expect(highlighted()).toBe('New purchase')
    await press('ArrowDown')
    expect(highlighted()).toBe('Groceries')
    await press('ArrowUp')
    expect(highlighted()).toBe('New purchase')
    wrapper.unmount()
  })

  it('opens the result to the side with ⌘↵ when it has an address', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const { wrapper } = mountPalette()
    await settle()
    await type('living')
    await press('Enter', { metaKey: true })
    expect(open).toHaveBeenCalledWith('/lists?listId=l1&item=i2', '_blank', 'noopener')
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('opens nothing to the side for an action without an address', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const { wrapper, action } = mountPalette()
    await settle()
    await press('Enter', { ctrlKey: true })
    expect(open).not.toHaveBeenCalled()
    expect(action).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('cuts off long labels and keeps the full text in a tooltip', async () => {
    const long = 'Prepare the grant application file '.repeat(8).trim()
    const { wrapper } = mountPalette({
      items: [{ label: long, description: long, to: '/lists?listId=l1&item=x' }],
    })
    await settle()
    await type('grant')
    const title = document.body.querySelector('[role="option"] .truncate')!
    expect(title.getAttribute('title')).toBe(long)
    wrapper.unmount()
  })

  it('closes with Escape', async () => {
    const { wrapper } = mountPalette()
    await settle()
    document.body
      .querySelector('[role="dialog"]')!
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await settle()
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })
})
