import { mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useShortcuts, type ShortcutHandlers } from './useShortcuts'

afterEach(() => {
  document.body.innerHTML = ''
})

function setup(handlers: ShortcutHandlers, enabled = () => true) {
  const Harness = defineComponent({
    setup() {
      useShortcuts(() => handlers, enabled)
      return () => h('div')
    },
  })
  return mount(Harness, { attachTo: document.body })
}
const press = (init: KeyboardEventInit & { key: string }, target: EventTarget = window) => {
  const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init })
  target.dispatchEvent(event)
  return event
}

describe('useShortcuts', () => {
  it('triggers a plain key and prevents its default behaviour', () => {
    const onNew = vi.fn()
    const wrapper = setup({ 'new-item': onNew })
    expect(press({ key: 'n' }).defaultPrevented).toBe(true)
    expect(onNew).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('leaves typing alone: plain key ignored, ⌘K kept', () => {
    const onNew = vi.fn()
    const onPalette = vi.fn()
    const wrapper = setup({ 'new-item': onNew, palette: onPalette })
    const input = document.createElement('input')
    document.body.appendChild(input)
    press({ key: 'n' }, input)
    expect(onNew).not.toHaveBeenCalled()
    press({ key: 'k', ctrlKey: true }, input)
    expect(onPalette).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('ignores the plain keys under an open dialog, but not the ⌘ combinations', () => {
    const onNew = vi.fn()
    const onDuplicate = vi.fn()
    const wrapper = setup({ 'new-item': onNew, 'item.duplicate': onDuplicate })
    document.body.insertAdjacentHTML('beforeend', '<div role="dialog" data-state="open"></div>')
    press({ key: 'n' })
    press({ key: 'd', ctrlKey: true })
    expect(onNew).not.toHaveBeenCalled()
    expect(onDuplicate).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('does not take Enter from a button, but accepts it on the rest of the page', () => {
    const onOpen = vi.fn()
    const wrapper = setup({ 'item.open': onOpen })
    const button = document.createElement('button')
    document.body.appendChild(button)
    expect(press({ key: 'Enter' }, button).defaultPrevented).toBe(false)
    expect(onOpen).not.toHaveBeenCalled()
    press({ key: 'Enter' })
    expect(onOpen).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('follows the sequence G then I and only acts for the shortcuts provided', () => {
    const onInbox = vi.fn()
    const wrapper = setup({ 'go-inbox': onInbox })
    press({ key: 'g' })
    press({ key: 'h' })
    expect(onInbox).not.toHaveBeenCalled()
    press({ key: 'g' })
    press({ key: 'i' })
    expect(onInbox).toHaveBeenCalledOnce()
    press({ key: 'F2' })
    wrapper.unmount()
  })

  it('can be disabled and lets an event already handled go through', () => {
    const onNew = vi.fn()
    let enabled = false
    const wrapper = setup({ 'new-item': onNew }, () => enabled)
    press({ key: 'n' })
    expect(onNew).not.toHaveBeenCalled()
    enabled = true
    const handled = new KeyboardEvent('keydown', { key: 'n', bubbles: true, cancelable: true })
    handled.preventDefault()
    window.dispatchEvent(handled)
    expect(onNew).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('stops listening once the component is unmounted', () => {
    const onNew = vi.fn()
    setup({ 'new-item': onNew }).unmount()
    press({ key: 'n' })
    expect(onNew).not.toHaveBeenCalled()
  })
})
