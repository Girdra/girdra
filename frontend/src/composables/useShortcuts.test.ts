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
  it('déclenche une touche simple et empêche son comportement par défaut', () => {
    const onNew = vi.fn()
    const wrapper = setup({ 'new-item': onNew })
    expect(press({ key: 'n' }).defaultPrevented).toBe(true)
    expect(onNew).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('laisse la saisie tranquille : touche simple ignorée, ⌘K gardé', () => {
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

  it('ignore les touches simples sous une fenêtre ouverte, pas les combinaisons ⌘', () => {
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

  it('ne détourne pas Entrée d’un bouton, mais l’accepte sur le reste de la page', () => {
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

  it('suit la séquence G puis I et n’agit que pour les raccourcis fournis', () => {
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

  it('se désactive à la demande et laisse passer un événement déjà traité', () => {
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

  it('cesse d’écouter une fois le composant démonté', () => {
    const onNew = vi.fn()
    setup({ 'new-item': onNew }).unmount()
    press({ key: 'n' })
    expect(onNew).not.toHaveBeenCalled()
  })
})
