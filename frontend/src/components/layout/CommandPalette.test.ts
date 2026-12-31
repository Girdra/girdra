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
  document.body.querySelector<HTMLInputElement>('input[aria-label="Rechercher une action"]')!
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
          label: 'Achats',
          description: 'Suivre les fournitures',
          to: '/listes?listId=achats',
        },
      ],
      actions: [{ label: 'Nouvel achat', description: 'Saisie express', action }],
      lists: [{ label: 'Courses', description: 'Maison', action: vi.fn() }],
      items: [
        { label: 'Appeler le plombier', description: 'Maison', to: '/listes?listId=l1&item=i1' },
        { label: 'Peindre le salon', description: 'Maison', to: '/listes?listId=l1&item=i2' },
      ] satisfies PaletteItem[],
      ...extra,
    },
  })
  return { wrapper, action }
}

describe('CommandPalette', () => {
  it('est une fenêtre nommée, avec un champ étiqueté et une aide au clavier', async () => {
    const { wrapper } = mountPalette()
    await settle()
    const dialog = document.body.querySelector('[role="dialog"]')!
    expect(dialog.getAttribute('aria-labelledby')).toBeTruthy()
    expect(dialog.textContent).toContain('Rechercher une action')
    expect(document.activeElement).toBe(input())
    expect(dialog.querySelector('footer')?.textContent).toContain('ouvrir à côté')
    wrapper.unmount()
  })

  it('groupe actions, listes et pages, sans éléments tant que rien n’est saisi', async () => {
    const { wrapper } = mountPalette()
    await settle()
    expect(groupNames()).toEqual(['Actions', 'Listes', 'Pages'])
    expect(labels()).toEqual(['Nouvel achat', 'Courses', 'Achats'])
    wrapper.unmount()
  })

  it('cherche dans les éléments, sans tenir compte des accents ni de la casse', async () => {
    const { wrapper } = mountPalette()
    await settle()
    await type('PLOMBIER')
    expect(groupNames()).toEqual(['Éléments'])
    expect(labels()).toEqual(['Appeler le plombier'])
    await type('nouvel')
    expect(labels()).toEqual(['Nouvel achat'])
    wrapper.unmount()
  })

  it('annonce l’absence de résultat', async () => {
    const { wrapper } = mountPalette()
    await settle()
    await type('zzz')
    expect(document.body.textContent).toContain('Aucun résultat pour « zzz ».')
    wrapper.unmount()
  })

  it('lance le résultat mis en évidence avec Entrée puis se ferme', async () => {
    const { wrapper, action } = mountPalette()
    await settle()
    await type('nouvel')
    await press('Enter')
    expect(action).toHaveBeenCalledOnce()
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('ouvre avec Entrée un élément chargé après la saisie', async () => {
    const { wrapper } = mountPalette({ items: [], loadingItems: true })
    const action = vi.fn()
    await settle()
    await type('peindre')
    await wrapper.setProps({ items: [{ label: 'Peindre le salon', action }], loadingItems: false })
    await settle()
    await press('Enter')
    expect(action).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('garde le choix en cours quand des éléments arrivent ensuite', async () => {
    const { wrapper, action } = mountPalette({ items: [], loadingItems: true })
    const late = vi.fn()
    await settle()
    await type('nouvel')
    await wrapper.setProps({ items: [{ label: 'Nouvel évier', action: late }] })
    await settle()
    await press('Enter')
    expect(action).toHaveBeenCalledOnce()
    expect(late).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('navigue aux flèches', async () => {
    const { wrapper } = mountPalette()
    await settle()
    const highlighted = () =>
      document.body.querySelector('[role="option"][data-highlighted]')?.querySelector('.truncate')
        ?.textContent
    expect(highlighted()).toBe('Nouvel achat')
    await press('ArrowDown')
    expect(highlighted()).toBe('Courses')
    await press('ArrowUp')
    expect(highlighted()).toBe('Nouvel achat')
    wrapper.unmount()
  })

  it('ouvre le résultat à côté avec ⌘↵ quand il a une adresse', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const { wrapper } = mountPalette()
    await settle()
    await type('salon')
    await press('Enter', { metaKey: true })
    expect(open).toHaveBeenCalledWith('/listes?listId=l1&item=i2', '_blank', 'noopener')
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('n’ouvre rien à côté pour une action sans adresse', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const { wrapper, action } = mountPalette()
    await settle()
    await press('Enter', { ctrlKey: true })
    expect(open).not.toHaveBeenCalled()
    expect(action).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('tronque les libellés longs et garde le texte complet en infobulle', async () => {
    const long = 'Préparer le dossier de subvention '.repeat(8).trim()
    const { wrapper } = mountPalette({
      items: [{ label: long, description: long, to: '/listes?listId=l1&item=x' }],
    })
    await settle()
    await type('dossier')
    const title = document.body.querySelector('[role="option"] .truncate')!
    expect(title.getAttribute('title')).toBe(long)
    wrapper.unmount()
  })

  it('ferme avec Échap', async () => {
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
