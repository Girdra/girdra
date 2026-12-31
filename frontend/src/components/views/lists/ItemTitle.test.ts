import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ItemTitle from './ItemTitle.vue'

const mountTitle = (props: Record<string, unknown> = {}) =>
  mount(ItemTitle, { props: { title: 'Paint', href: '/lists?item=HOM-1', ...props } })

describe('ItemTitle', () => {
  it('opens in place on a click, without following the link', async () => {
    const wrapper = mountTitle()
    const link = wrapper.get('a')
    expect(link.attributes('href')).toBe('/lists?item=HOM-1')
    const event = new MouseEvent('click', { bubbles: true, cancelable: true })
    link.element.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(wrapper.emitted('open')).toHaveLength(1)
  })

  it('leaves a click with a modifier key to the browser', () => {
    const wrapper = mountTitle()
    for (const key of ['ctrlKey', 'metaKey', 'shiftKey']) {
      const event = new MouseEvent('click', { bubbles: true, cancelable: true, [key]: true })
      wrapper.get('a').element.dispatchEvent(event)
      expect(event.defaultPrevented).toBe(false)
    }
    expect(wrapper.emitted('open')).toBeUndefined()
  })

  it('renames with F2 or at the request of the menu, never when read only', async () => {
    const wrapper = mountTitle()
    await wrapper.get('a').trigger('keydown', { key: 'F2' })
    const input = wrapper.get('input[aria-label="Title of Paint"]')
    await input.setValue('Paint twice')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('save')).toEqual([['Paint twice']])
    expect(wrapper.find('a').exists()).toBe(true)

    expect(mountTitle({ start: true }).find('a').exists()).toBe(false)
    const locked = mountTitle({ start: true, readonly: true })
    await locked.get('a').trigger('keydown', { key: 'F2' })
    expect(locked.find('input').exists()).toBe(false)
  })
})
