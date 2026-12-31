import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import ActionMenu from './ActionMenu.vue'

const items = [
  { id: 'edit', label: 'Modifier' },
  { id: 'up', label: 'Monter', disabled: true },
  { id: 'archive', label: 'Archiver', danger: true },
]
let wrapper: ReturnType<typeof mount<typeof ActionMenu>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
// Menu reka-ui : ouverture au clic ou au clavier, contenu dans un portail du body.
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
  // le retour du focus au déclencheur suit la sortie du menu (Presence)
  await settle()
}

describe('ActionMenu', () => {
  it('s’ouvre au clic et annonce son état', async () => {
    mountMenu()
    expect(trigger().attributes('aria-expanded')).toBe('false')
    await open()
    expect(trigger().attributes('aria-expanded')).toBe('true')
    expect(trigger().attributes('aria-haspopup')).toBe('menu')
    expect(menu()?.getAttribute('aria-label')).toBe('Actions')
    expect(entries().map((entry) => entry.textContent?.trim())).toEqual([
      'Modifier',
      'Monter',
      'Archiver',
    ])
  })

  it('s’ouvre au clavier et focalise le premier choix actif', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    expect(menu()).not.toBeNull()
    expect(document.activeElement).toBe(entries()[0])
  })

  it('émet le choix et se ferme en rendant le focus au bouton', async () => {
    const component = mountMenu()
    await open()
    entries()[2]!.click()
    await settle()
    expect(component.emitted('select')).toEqual([['archive']])
    expect(menu()).toBeNull()
    expect(document.activeElement).toBe(trigger().element)
  })

  it('ne propose pas un choix désactivé', async () => {
    const component = mountMenu()
    await open()
    expect(entries()[1]!.getAttribute('data-disabled')).not.toBeNull()
    entries()[1]!.click()
    await flushPromises()
    expect(component.emitted('select')).toBeUndefined()
  })

  it('navigue aux flèches en sautant les choix désactivés, avec Début et Fin', async () => {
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

  it('se ferme avec Échap en rendant le focus au bouton', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    expect(menu()).not.toBeNull()
    await press('Escape')
    expect(menu()).toBeNull()
    expect(document.activeElement).toBe(trigger().element)
  })

  it('distingue visuellement un choix destructeur', async () => {
    mountMenu()
    await open()
    expect(entries()[2]!.getAttribute('data-variant')).toBe('destructive')
    expect(entries()[0]!.getAttribute('data-variant')).toBe('default')
  })
})
