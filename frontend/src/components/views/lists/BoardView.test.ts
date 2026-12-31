import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { ListStatus, OrganizationItem } from '@/lib/api'
import { boardColumns } from '@/lib/board'
import { itemMenu } from '@/lib/itemMenu'
import BoardView from './BoardView.vue'

const statuses: ListStatus[] = [
  { id: '1', name: 'À faire', color: 'gray', group: 'active' },
  { id: '2', name: 'En cours', color: 'blue', group: 'active' },
  { id: '3', name: 'Terminé', color: 'green', group: 'done' },
]
const item = (id: string, status: string, extra: Partial<OrganizationItem> = {}) =>
  ({
    id,
    listId: 'l1',
    type: 'task',
    title: `Tâche ${id}`,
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
          lists: [{ id: 'l1', name: 'Maison' }],
          openMode: 'panel',
          types: [{ id: 'task', name: 'Tâche' }],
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
  it('indique les pièces jointes sur les cartes du board', () => {
    const wrapper = mountBoard([item('a', 'À faire')], { attachmentCounts: { a: 2 } })
    expect(wrapper.find('[aria-label="2 pièces jointes"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('affiche l’identifiant copiable avant le titre de la carte', () => {
    const wrapper = mountBoard([item('a', 'À faire', { publicId: 'HS-394' })])
    const id = wrapper.get('button[aria-label="Copier l’identifiant HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Tâche a') ?? 0,
    )
    wrapper.unmount()
  })

  it('affiche une colonne par statut avec le nombre de cartes', () => {
    const wrapper = mountBoard([
      item('a', 'À faire'),
      item('b', 'À faire'),
      item('c', 'En cours'),
      item('d', 'Terminé'),
    ])
    expect(
      wrapper.findAll('section[aria-label^="Colonne"]').map((s) => s.attributes('aria-label')),
    ).toEqual(['Colonne À faire', 'Colonne En cours', 'Colonne Terminé'])
    expect(wrapper.get('[aria-label="Colonne À faire"]').text()).toContain('2')
    expect(wrapper.get('[aria-label="Colonne En cours"]').text()).toContain('1')
    wrapper.unmount()
  })

  it('déplace une carte vers une autre colonne au clavier', async () => {
    const wrapper = mountBoard([item('a', 'À faire')])
    const card = wrapper.get('[data-dnd-id="a"]')
    await card.trigger('keydown', { key: ' ' })
    await card.trigger('keydown', { key: 'ArrowRight' })
    await card.trigger('keydown', { key: ' ' })
    await Promise.resolve()
    const [moved] = wrapper.emitted('move')!
    expect(moved![0]).toMatchObject({ id: 'a' })
    expect(moved!.slice(1, 3)).toEqual(['En cours', 0])
    wrapper.unmount()
  })

  it('ne change que le statut quand un tri est actif', async () => {
    const wrapper = mountBoard(
      [item('a', 'À faire'), item('b', 'En cours'), item('c', 'En cours')],
      {
        manualOrder: false,
      },
    )
    const card = wrapper.get('[data-dnd-id="a"]')
    await card.trigger('keydown', { key: ' ' })
    await card.trigger('keydown', { key: 'ArrowRight' })
    await card.trigger('keydown', { key: ' ' })
    await Promise.resolve()
    expect(wrapper.emitted('move')![0]!.slice(1, 3)).toEqual(['En cours', 2])
    wrapper.unmount()
  })

  it('ouvre un vrai menu d’actions sur la carte, pas seulement les colonnes', async () => {
    const wrapper = mountBoard([item('a', 'À faire')])
    await wrapper.get('button[aria-label="Actions de Tâche a"]').trigger('click')
    await settle()
    expect(menuEntry('rename')).not.toBeNull()
    expect(menuEntry('duplicate')).not.toBeNull()
    expect(menuEntry('archive')).not.toBeNull()
    expect(menuEntry('move-column')).not.toBeNull()
    wrapper.unmount()
  })

  it('signale le clic sur une carte pour ouvrir la tâche dans le mode de la liste', async () => {
    const wrapper = mountBoard([item('a', 'À faire')])
    await wrapper.get('[data-dnd-id="a"]').trigger('click')
    expect(wrapper.emitted('select')).toEqual([['a']])
    wrapper.unmount()
  })

  it('déplace une carte vers une colonne depuis le menu, sans glisser', async () => {
    const wrapper = mountBoard([item('a', 'À faire')])
    await wrapper.get('button[aria-label="Actions de Tâche a"]').trigger('click')
    await settle()
    const column = menuEntry('move-column')!
    column.focus()
    column.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
    await settle()
    expect(menuEntry('move-column:À faire')!.getAttribute('aria-checked')).toBe('true')
    menuEntry('move-column:Terminé')!.click()
    await settle()
    expect(wrapper.emitted('action')![0]).toEqual([
      expect.objectContaining({ id: 'a' }),
      'move-column:Terminé',
    ])
    wrapper.unmount()
  })

  it('ouvre le même menu au clic droit sur la carte', async () => {
    const wrapper = mountBoard([item('a', 'À faire')])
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

  it('masque les colonnes vides par défaut, sans masquer celle où l’on dépose', async () => {
    const wrapper = mountBoard([item('a', 'À faire')])
    const sections = () =>
      wrapper.findAll('section[aria-label^="Colonne"]').map((s) => s.attributes('aria-label'))
    expect(sections()).toEqual(['Colonne À faire'])
    expect(wrapper.get('button[aria-pressed="true"]').text()).toContain(
      'Afficher les colonnes vides',
    )
    await wrapper.get('button[aria-pressed="true"]').trigger('click')
    // Le choix remonte à la vue, qui le renvoie : il est enregistré avec elle.
    expect(wrapper.emitted('showEmpty')).toEqual([[true]])
    expect(sections()).toEqual(['Colonne À faire'])
    await wrapper.setProps({ showEmpty: true })
    expect(sections()).toEqual(['Colonne À faire', 'Colonne En cours', 'Colonne Terminé'])
    // Une colonne vide reste affichée tant qu'on y ajoute une carte après avoir
    // réactivé l'affichage des colonnes vides.
    await wrapper.get('button[aria-label="Ajouter en haut dans En cours"]').trigger('click')
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    expect(wrapper.emitted('showEmpty')!.at(-1)).toEqual([false])
    await wrapper.setProps({ showEmpty: false })
    expect(sections()).toEqual(['Colonne À faire', 'Colonne En cours'])
    wrapper.unmount()
  })

  it('rouvre avec toutes les colonnes quand la vue enregistrée les affiche', () => {
    const wrapper = mountBoard([item('a', 'À faire')], { showEmpty: true })
    expect(
      wrapper.findAll('section[aria-label^="Colonne"]').map((s) => s.attributes('aria-label')),
    ).toEqual(['Colonne À faire', 'Colonne En cours', 'Colonne Terminé'])
    expect(wrapper.get('button[aria-pressed="false"]').text()).toContain(
      'Masquer les colonnes vides',
    )
    wrapper.unmount()
  })

  it('limite les colonnes à celles choisies dans la vue', () => {
    const wrapper = mountBoard([item('a', 'À faire'), item('b', 'En cours')], {
      visibleStatuses: ['En cours'],
    })
    expect(
      wrapper.findAll('section[aria-label^="Colonne"]').map((s) => s.attributes('aria-label')),
    ).toEqual(['Colonne En cours'])
    wrapper.unmount()
  })

  it('n’affiche sur les cartes que les champs configurés dans la vue', () => {
    const fields = new Map([
      ['tags', { id: 'tags', listId: 'l1', name: 'Étiquettes', type: 'tags', version: 1 }],
      ['priority', { id: 'priority', listId: 'l1', name: 'Priorité', type: 'text', version: 1 }],
    ])
    const entry = item('a', 'À faire', {
      title: 'Carte',
      type: 'Type spécial',
      dueAt: '2026-12-01T00:00:00Z',
      fields: {
        tags: { type: 'tags', options: ['urgent'] },
        priority: { type: 'text', text: 'Haute' },
      },
    })
    const wrapper = mountBoard([entry], {
      columnIds: ['title', 'field:priority'],
      fieldById: fields,
    })

    expect(wrapper.text()).toContain('Priorité')
    expect(wrapper.text()).toContain('Haute')
    expect(wrapper.text()).not.toContain('urgent')
    expect(wrapper.text()).not.toContain('Type spécial')
    expect(wrapper.find('input[aria-label="Échéance de Carte"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('affiche les propriétés standard et les tags lorsqu’ils sont configurés', () => {
    const fields = new Map([
      ['tags', { id: 'tags', listId: 'l1', name: 'Étiquettes', type: 'tags', version: 1 }],
    ])
    const wrapper = mountBoard(
      [
        item('a', 'À faire', {
          title: 'Carte',
          type: 'Type spécial',
          dueAt: '2026-12-01T00:00:00Z',
          fields: { tags: { type: 'tags', options: ['urgent'] } },
        }),
      ],
      {
        columnIds: ['title', 'type', 'dueAt', 'field:tags'],
        fieldById: fields,
      },
    )

    expect(wrapper.text()).toContain('Type spécial')
    expect(wrapper.text()).toContain('urgent')
    expect(wrapper.find('input[aria-label="Échéance de Carte"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('garde les colonnes vides visibles et leurs cibles accessibles au clavier', async () => {
    const wrapper = mountBoard([item('a', 'À faire')], {
      readonly: true,
      showEmpty: true,
      movable: () => true,
    })
    const sections = () =>
      wrapper.findAll('section[aria-label^="Colonne"]').map((s) => s.attributes('aria-label'))
    expect(sections()).toEqual(['Colonne À faire', 'Colonne En cours', 'Colonne Terminé'])
    const card = wrapper.get('[data-dnd-id="a"]')
    await card.trigger('keydown', { key: ' ' })
    await card.trigger('keydown', { key: 'ArrowRight' })
    await card.trigger('keydown', { key: ' ' })
    await Promise.resolve()
    expect(wrapper.emitted('move')![0]!.slice(1, 3)).toEqual(['En cours', 0])
    expect(wrapper.get('button[aria-pressed]').attributes('aria-pressed')).toBe('false')
    wrapper.unmount()
  })

  it('n’offre pas de masquage quand aucune colonne n’est vide', () => {
    const wrapper = mountBoard([item('a', 'À faire'), item('b', 'En cours'), item('c', 'Terminé')])
    expect(wrapper.find('button[aria-pressed]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('montre le statut de chaque colonne par une icône et son compteur', () => {
    const wrapper = mountBoard([item('a', 'Terminé')])
    const done = wrapper.get('section[aria-label="Colonne Terminé"]')
    expect(done.find('svg[data-kind="done"]').exists()).toBe(true)
    expect(done.get('[aria-label="1 éléments"]').text()).toBe('1')
    wrapper.unmount()
  })

  it('ajoute une carte depuis le bouton du statut', async () => {
    const wrapper = mountBoard([])
    await wrapper
      .findAll('button')
      .find((button) => button.attributes('aria-label') === 'Ajouter en haut dans En cours')!
      .trigger('click')
    const input = wrapper.get('input[aria-label="Titre du nouvel élément dans En cours"]')
    await input.setValue('  Peindre  ')
    await wrapper.get('form[aria-label="Ajouter dans En cours"]').trigger('submit')
    expect(wrapper.emitted('add')![0]).toEqual(['En cours', 'Peindre'])
    wrapper.unmount()
  })

  it('propose le bouton d’ajout à côté du statut et place le formulaire au début de la colonne', async () => {
    const wrapper = mountBoard([item('a', 'À faire')])
    const header = wrapper.get('[aria-label="Colonne À faire"] header')
    const addButton = header.get('button[aria-label="Ajouter en haut dans À faire"]')
    const statusHeading = header.get('h3')
    expect(
      statusHeading.element.compareDocumentPosition(addButton.element) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()

    await addButton.trigger('click')
    const column = wrapper.get('[aria-label="Colonne À faire"] ul')
    expect(column.find('form[aria-label="Ajouter dans À faire"]').exists()).toBe(true)
    expect(column.element.firstElementChild?.querySelector('form')).not.toBeNull()
    wrapper.unmount()
  })

  it('renomme une carte en place et annule avec Échap', async () => {
    const wrapper = mountBoard([item('a', 'À faire')])
    const open = () => wrapper.get('[aria-label="Titre de Tâche a : Tâche a. Modifier"]')
    await open().trigger('click')
    let input = wrapper.get('input[aria-label="Titre de Tâche a"]')
    await input.setValue('Autre titre')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('rename')![0]).toEqual([
      expect.objectContaining({ id: 'a' }),
      'Autre titre',
    ])
    await open().trigger('click')
    input = wrapper.get('input[aria-label="Titre de Tâche a"]')
    await input.setValue('Ignoré')
    await input.trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('rename')).toHaveLength(1)
    wrapper.unmount()
  })

  it('verrouille les cartes liées à une autre tâche et les listes en lecture seule', () => {
    const linked = item('l', 'À faire', { sourceRef: { domain: 'item', id: 'p' } })
    const wrapper = mountBoard([linked, item('a', 'À faire')])
    expect(wrapper.get('[data-dnd-id="l"]').attributes('tabindex')).toBeUndefined()
    expect(wrapper.get('[data-dnd-id="a"]').attributes('tabindex')).toBe('0')
    wrapper.unmount()

    const projection = mountBoard([item('a', 'À faire')], { readonly: true })
    expect(projection.find('select').exists()).toBe(false)
    expect(projection.text()).not.toContain('Ajouter')
    projection.unmount()
  })

  it('ne monte qu’une fenêtre de cartes par colonne, la carte ouverte restant montée', async () => {
    const items = Array.from({ length: 260 }, (_, index) =>
      item(`b${index}`, 'À faire', { order: index }),
    )
    const wrapper = mountBoard(items, { selectedId: 'b250' })
    await settle()
    const column = () => wrapper.get('[aria-label="Colonne À faire"]')

    expect(column().findAll('[data-dnd-id]')).toHaveLength(101)
    expect(column().find('[data-dnd-id="b250"]').exists()).toBe(true)
    expect(column().text()).toContain('Afficher 159 de plus')

    await column().get('button[class*="text-left"]').trigger('click')

    expect(column().findAll('[data-dnd-id]')).toHaveLength(260)
    wrapper.unmount()
  })
})
