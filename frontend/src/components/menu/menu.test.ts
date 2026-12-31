import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { itemMenu, type MenuEntry } from '@/lib/itemMenu'
import ItemActionsMenu from './ItemActionsMenu.vue'
import ItemContextMenu from './ItemContextMenu.vue'

const LONG = 'Préparer le dossier de demande de subvention pour la rénovation énergétique du toit'
const entries: MenuEntry[] = itemMenu({
  item: {
    id: 'i1',
    listId: 'l1',
    type: 'task',
    title: LONG,
    description: '',
    status: 'À faire',
    order: 1,
    version: 1,
  },
  readonlyList: false,
  statuses: [
    { id: 's1', name: 'À faire', group: 'active' },
    { id: 's2', name: 'Terminé', group: 'done' },
  ],
  lists: [
    { id: 'l1', name: 'Maison' },
    { id: 'l2', name: LONG },
  ],
  openMode: 'panel',
  types: [{ id: 'task', name: 'Tâche' }],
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

describe('ItemActionsMenu (« ⋯ »)', () => {
  const mountMenu = () => {
    wrapper = mount(ItemActionsMenu, {
      props: { label: 'Actions de la tâche', entries },
      attachTo: document.body,
    })
    return wrapper
  }
  const trigger = () => wrapper!.get('button[aria-label="Actions de la tâche"]')

  it('ouvre un vrai menu d’actions, pas seulement une liste de destinations', async () => {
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

  it('émet l’action choisie', async () => {
    mountMenu()
    await trigger().trigger('click')
    await settle()
    menuEntry('rename')!.click()
    await settle()
    expect(wrapper!.emitted('select')).toEqual([['rename']])
    expect(document.body.querySelector('[role="menu"]')).toBeNull()
  })

  it('ouvre le choix de l’assigné même sur une liste dont l’ancien champ de visibilité est privé', async () => {
    mountMenu()
    await trigger().trigger('click')
    await settle()
    const assign = menuEntry('assign')!
    expect(assign.getAttribute('data-disabled')).toBeNull()
    assign.click()
    await settle()
    expect(wrapper!.emitted('select')).toEqual([['assign']])
  })

  it('ouvre un sous-menu au clavier et coche la valeur courante', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    const column = menuEntry('move-column')!
    column.focus()
    await press('ArrowRight', column)
    expect(menuEntry('move-column:À faire')?.getAttribute('aria-checked')).toBe('true')
    expect(menuEntry('move-column:Terminé')?.getAttribute('aria-checked')).toBe('false')
    menuEntry('move-column:Terminé')!.click()
    await settle()
    expect(wrapper!.emitted('select')).toEqual([['move-column:Terminé']])
  })

  it('se ferme avec Échap en rendant le focus au déclencheur', async () => {
    mountMenu()
    ;(trigger().element as HTMLElement).focus()
    await press('ArrowDown', trigger().element)
    expect(document.body.querySelector('[role="menu"]')).not.toBeNull()
    await press('Escape')
    expect(document.body.querySelector('[role="menu"]')).toBeNull()
    expect(document.activeElement).toBe(trigger().element)
  })

  it('tronque les libellés longs du sous-menu et garde le texte complet en infobulle', async () => {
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

  it('met le menu en danger visuellement pour l’archivage', async () => {
    mountMenu()
    await trigger().trigger('click')
    await settle()
    expect(menuEntry('archive')!.getAttribute('data-variant')).toBe('destructive')
  })
})

describe('ItemContextMenu (clic droit)', () => {
  it('ouvre le même menu au clic droit', async () => {
    wrapper = mount(ItemContextMenu, {
      props: { label: 'Actions de la ligne', entries },
      slots: { default: '<div data-testid="row">Ligne</div>' },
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
