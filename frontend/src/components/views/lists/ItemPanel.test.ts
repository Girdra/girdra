import { flushPromises, mount } from '@vue/test-utils'
import { chooseField, fieldBy, fieldOptions } from '@/test/selectField'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { ItemCommentPage, OrganizationField, OrganizationItem } from '@/lib/api'
import { resetTaskTypesForTests, useTaskTypes } from '@/composables/useTaskTypes'
import type { TaskType } from '@/lib/api'
import { dueAtFromInputValue } from '@/lib/itemDueAt'
import ItemPanel from './ItemPanel.vue'

afterEach(() => {
  document.body.innerHTML = ''
  resetTaskTypesForTests()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const item = (extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id: 'a',
  publicId: 'HS-394',
  listId: 'l',
  type: 'task',
  title: 'Isoler les combles',
  description: 'Détails',
  status: 'À faire',
  order: 1,
  version: 3,
  ...extra,
})
const statuses = [
  { id: '1', name: 'À faire', group: 'active' as const },
  { id: '2', name: 'Terminé', group: 'done' as const },
]
const priority = {
  id: 'prio',
  listId: 'l',
  name: 'Priorité',
  type: 'select',
  provenance: 'standard:priority',
  options: ['Urgente', 'Haute', 'Normale', 'Basse'],
  version: 1,
} as OrganizationField

async function mountPanel(props: Record<string, unknown> = {}, draft: OrganizationItem = item()) {
  const wrapper = mount(ItemPanel, {
    attachTo: document.body,
    props: {
      open: true,
      mode: 'panel',
      statuses,
      fields: [priority],
      types: ['task', 'bug'],
      readonly: false,
      state: 'idle',
      dirty: false,
      error: '',
      crumbs: [{ label: 'Maison' }, { label: 'Chantiers', to: '/listes?listId=l' }],
      children: [],
      notifications: [],
      position: { index: 1, total: 3 },
      draft,
      ...props,
    },
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } },
  })
  await flushPromises()
  return wrapper
}
const body = () => document.body
const text = () => body().textContent ?? ''

describe('ItemPanel', () => {
  it('ferme le panneau latéral sur Échap même si le focus est ailleurs', async () => {
    const wrapper = await mountPanel()
    const outsideButton = document.createElement('button')
    document.body.append(outsideButton)
    outsideButton.focus()
    const event = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })

    outsideButton.dispatchEvent(event)

    expect(event.defaultPrevented).toBe(true)
    expect(wrapper.emitted('close')).toHaveLength(1)
    outsideButton.remove()
    wrapper.unmount()
  })

  it('ne fait rien avec Échap quand le panneau est fermé', async () => {
    const wrapper = await mountPanel({ open: false })
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toBeUndefined()
    wrapper.unmount()
  })

  it('laisse Échap fermer d’abord une autre fenêtre superposée', async () => {
    const wrapper = await mountPanel()
    const dialog = document.createElement('div')
    dialog.setAttribute('role', 'dialog')
    dialog.setAttribute('aria-modal', 'true')
    dialog.setAttribute('data-state', 'open')
    document.body.append(dialog)

    const firstEscape = new KeyboardEvent('keydown', {
      key: 'Escape',
      bubbles: true,
      cancelable: true,
    })
    window.dispatchEvent(firstEscape)
    expect(firstEscape.defaultPrevented).toBe(false)
    expect(wrapper.emitted('close')).toBeUndefined()

    dialog.remove()
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }),
    )
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('laisse Échap fermer une liste déroulante avant le panneau', async () => {
    const wrapper = await mountPanel()
    const listbox = document.createElement('div')
    listbox.setAttribute('role', 'listbox')
    listbox.setAttribute('data-state', 'open')
    document.body.append(listbox)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toBeUndefined()

    listbox.remove()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('partage et conserve le choix d’affichage de l’activité entre deux panneaux', async () => {
    const firstPanel = await mountPanel()
    const firstToggle = body().querySelector<HTMLButtonElement>(
      '[aria-label="Afficher ou masquer l’activité"]',
    )!
    const initialVisibility = firstToggle.getAttribute('aria-expanded') === 'true'

    firstToggle.click()
    await flushPromises()

    expect(body().querySelector('.item-panel-activity') !== null).toBe(!initialVisibility)
    firstPanel.unmount()
    const secondPanel = await mountPanel()
    expect(body().querySelector('.item-panel-activity') !== null).toBe(!initialVisibility)
    body()
      .querySelector<HTMLButtonElement>('[aria-label="Afficher ou masquer l’activité"]')!
      .click()
    await flushPromises()
    expect(body().querySelector('.item-panel-activity') !== null).toBe(initialVisibility)
    secondPanel.unmount()
  })

  it('garde les propriétés en deux colonnes quand l’activité est masquée', async () => {
    const wrapper = await mountPanel()
    const properties = body().querySelector<HTMLElement>('[aria-label="Propriétés"]')!
    const toggle = body().querySelector<HTMLButtonElement>(
      '[aria-label="Afficher ou masquer l’activité"]',
    )!
    const initiallyVisible = toggle.getAttribute('aria-expanded') === 'true'
    if (!initiallyVisible) {
      toggle.click()
      await flushPromises()
    }

    expect(properties.classList.contains('is-split')).toBe(true)
    toggle.click()
    await flushPromises()
    expect(properties.classList.contains('is-split')).toBe(true)

    if (initiallyVisible) {
      toggle.click()
      await flushPromises()
    }
    wrapper.unmount()
  })

  it('invalide le curseur précédent pendant le chargement d’une nouvelle recherche', async () => {
    let resolveNewSearch!: (page: ItemCommentPage) => void
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = new URL(String(input), 'https://girdra.test')
      if (url.pathname.endsWith('/comments')) {
        if (url.searchParams.get('q') === 'nouvelle recherche') {
          return new Promise<Response>((resolve) => {
            resolveNewSearch = (page) =>
              resolve(new Response(JSON.stringify(page), { status: 200 }))
          })
        }
        return new Response(JSON.stringify({ items: [], nextCursor: 'ancien-curseur' }), {
          status: 200,
        })
      }
      return new Response('[]', { status: 200 })
    })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountPanel()

    expect(text()).toContain('Charger plus')
    const search = body().querySelector<HTMLInputElement>('input[type="search"]')
    if (!search) throw new Error('champ de recherche absent')
    search.value = 'nouvelle recherche'
    search.dispatchEvent(new Event('input', { bubbles: true }))
    await vi.waitFor(() => expect(resolveNewSearch).toBeDefined())

    const commentRequests = fetchMock.mock.calls
      .map(([input]) => new URL(String(input), 'https://girdra.test'))
      .filter((url) => url.pathname.endsWith('/comments'))
    expect(commentRequests).toHaveLength(2)
    expect(commentRequests[1]?.searchParams.get('q')).toBe('nouvelle recherche')
    expect(commentRequests[1]?.searchParams.has('cursor')).toBe(false)
    expect(text()).not.toContain('Charger plus')

    resolveNewSearch({ items: [], nextCursor: 'nouveau-curseur' })
    await flushPromises()

    expect(text()).toContain('Charger plus')
    wrapper.unmount()
  })

  it('sépare le filtre d’activité des commentaires et de l’historique', async () => {
    const wrapper = await mountPanel()
    expect(text()).toContain('Commentaires')
    expect(text()).toContain('Historique')
    expect(text()).toContain('Tout')
    expect(body().querySelector('form.grid')).not.toBeNull()

    const history = [...body().querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Historique'),
    )
    history?.click()
    await flushPromises()
    expect(body().querySelector('form.grid')).toBeNull()
    expect(text()).toContain('Version')
    wrapper.unmount()
  })

  it('conserve l’heure de l’échéance dans un instant UTC', async () => {
    const wrapper = await mountPanel({}, item({ dueAt: '2027-01-02T00:00:00Z' }))
    const input = body().querySelector<HTMLInputElement>('#item-due-time')
    expect(input?.type).toBe('time')
    if (!input) throw new Error('champ d’échéance absent')
    input.value = '09:30'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    input.dispatchEvent(new Event('blur'))
    await flushPromises()
    const expected = dueAtFromInputValue('2027-01-02T09:30')
    if (expected === null || expected === undefined) throw new Error('conversion UTC absente')
    expect(wrapper.emitted('update:draft')?.at(-1)?.[0]).toMatchObject({
      dueAt: expected,
    })
    wrapper.unmount()
  })

  it('ne sauvegarde pas les états intermédiaires et refuse une heure DST au commit', async () => {
    vi.stubEnv('TZ', 'Europe/Paris')
    expect(Intl.DateTimeFormat().resolvedOptions().timeZone).toBe('Europe/Paris')
    const savedDueAt = '2027-03-28T01:30:00Z'
    const wrapper = await mountPanel({}, item({ dueAt: savedDueAt }))
    const input = body().querySelector<HTMLInputElement>('#item-due-time')
    if (!input) throw new Error('champ d’heure absent')

    input.value = '02:00'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    expect(wrapper.emitted('update:draft')).toBeUndefined()

    input.dispatchEvent(new Event('change', { bubbles: true }))
    await flushPromises()
    expect(wrapper.emitted('update:draft')).toBeUndefined()

    input.dispatchEvent(new Event('blur'))
    await flushPromises()
    expect(wrapper.emitted('update:draft')).toBeUndefined()
    expect(input.value).toBe('03:30')
    expect(text()).toContain('Cette heure locale est absente ou répétée')
    wrapper.unmount()
  })

  it('préserve les anciennes échéances sans heure et permet de les effacer', async () => {
    const wrapper = await mountPanel({}, item({ dueAt: '2027-01-02T00:00:00Z' }))
    const date = body().querySelector<HTMLInputElement>('input[aria-label="Échéance"]')
    const time = body().querySelector<HTMLInputElement>('#item-due-time')
    expect(date?.value).toBe('02/01/2027')
    expect(time?.value).toBe('00:00')
    if (!date) throw new Error('champ de date absent')
    body()
      .querySelector<HTMLButtonElement>('button[aria-label="Ouvrir le calendrier : Échéance"]')
      ?.click()
    await flushPromises()
    const clear = [...body().querySelectorAll<HTMLButtonElement>('button')].find(
      (button) => button.textContent?.trim() === 'Effacer',
    )
    expect(clear).toBeDefined()
    clear?.click()
    await flushPromises()
    const updated = wrapper.emitted('update:draft')?.at(-1)?.[0] as OrganizationItem | undefined
    expect(updated).toBeDefined()
    expect(updated).not.toHaveProperty('dueAt')
    wrapper.unmount()
  })

  it('affiche et copie la référence Girdra avec un retour accessible', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const wrapper = await mountPanel()
    const button = body().querySelector<HTMLButtonElement>(
      'button[aria-label="Copier l’identifiant HS-394"]',
    )
    expect(text()).toContain('HS-394')
    expect(button).not.toBeNull()
    button?.click()
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith('HS-394')
    expect(
      [...body().querySelectorAll('[role="status"]')].some((status) =>
        status.textContent?.includes('copiée'),
      ),
    ).toBe(true)
    wrapper.unmount()
  })

  it('garde l’indicateur d’enregistrement compact et accessible', async () => {
    const wrapper = await mountPanel({ dirty: true })
    expect(text()).toContain('Enregistrement en cours')
    expect(body().querySelector('svg.animate-spin')).not.toBeNull()
    expect(
      [...body().querySelectorAll('button')].some((b) => b.textContent === 'Enregistrer'),
    ).toBe(false)
    await wrapper.setProps({ state: 'saved', dirty: false })
    expect(text()).toContain('Enregistré')
    expect(body().querySelector('svg.animate-spin')).toBeNull()
    wrapper.unmount()
  })

  it('montre l’emplacement, les propriétés et les champs de la liste', async () => {
    const wrapper = await mountPanel()
    expect(
      body().querySelector('nav[aria-label="Emplacement de l’élément"]')?.textContent,
    ).toContain('Chantiers')
    expect((body().querySelector('#item-title') as HTMLInputElement).value).toBe(
      'Isoler les combles',
    )
    expect(fieldBy(wrapper, 'item-status').props('modelValue')).toBe('À faire')
    expect(body().querySelector('#field-prio')).not.toBeNull()
    expect(body().querySelector('section[aria-label="Pièces jointes"]')).not.toBeNull()
    const properties = body().querySelector('[aria-label="Propriétés"]')
    expect(properties?.className).toContain('item-panel-properties')
    expect(properties?.className).not.toContain('sm:grid-cols-')
    expect(body().querySelector('label[for="field-prio"]')?.textContent).toContain('Priorité')
    expect(body().querySelector('.item-panel-container')).not.toBeNull()
    wrapper.unmount()
  })

  it('conserve les champs personnalisés dans chaque mode d’ouverture', async () => {
    for (const mode of ['panel', 'modal', 'fullscreen'] as const) {
      const wrapper = await mountPanel({ mode })
      expect(body().querySelector('#field-prio')).not.toBeNull()
      expect(body().querySelector('label[for="field-prio"]')?.textContent).toContain('Priorité')
      wrapper.unmount()
    }
  })

  it('affiche et modifie les montants en euros dans la fiche', async () => {
    const amount = { ...priority, id: 'budget', name: 'Budget', type: 'amount' }
    const wrapper = await mountPanel(
      { fields: [amount] },
      item({ fields: { budget: { type: 'amount', amount: 125050 } } }),
    )
    const trigger = body().querySelector<HTMLElement>('#field-budget')
    expect(trigger?.textContent).toContain('1')
    trigger?.click()
    await flushPromises()
    const input = body().querySelector<HTMLInputElement>('#field-budget')
    if (!input) throw new Error('Champ absent')
    expect(input.value).toBe('1250.50')
    input.value = '12,50'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    await flushPromises()
    expect(wrapper.emitted('field')?.at(-1)).toEqual([amount, '12.50'])
    wrapper.unmount()
  })

  it('verrouille aussi les champs d’une liste projetée', async () => {
    const wrapper = await mountPanel({ readonly: true })
    expect((body().querySelector('#field-prio') as HTMLSelectElement).disabled).toBe(true)
    wrapper.unmount()
  })

  it('montre la couleur de priorité et émet la nouvelle valeur sélectionnée', async () => {
    const wrapper = await mountPanel(
      {},
      item({ fields: { prio: { type: 'select', option: 'Urgente' } } }),
    )
    expect(text()).toContain('Urgente')
    expect(body().querySelector('#field-prio')?.parentElement?.querySelector('svg')).not.toBeNull()
    await chooseField(wrapper, 'field-prio', 'Haute')
    await flushPromises()
    expect(wrapper.emitted('field')?.at(-1)).toEqual([priority, 'Haute'])
    wrapper.unmount()
  })

  it('désactive la navigation aux extrémités de la liste', async () => {
    const first = await mountPanel({ position: { index: 0, total: 3 } })
    expect(
      (body().querySelector('button[aria-label="Élément précédent"]') as HTMLButtonElement)
        .disabled,
    ).toBe(true)
    expect(
      (body().querySelector('button[aria-label="Élément suivant"]') as HTMLButtonElement).disabled,
    ).toBe(false)
    first.unmount()
    const last = await mountPanel({ position: { index: 2, total: 3 } })
    expect(
      (body().querySelector('button[aria-label="Élément suivant"]') as HTMLButtonElement).disabled,
    ).toBe(true)
    last.unmount()
  })

  it('n’affiche pas de bandeau générique pour une modification distante gérée', async () => {
    const wrapper = await mountPanel()
    expect(text()).not.toContain('Modification distante')
    expect(text()).not.toContain('le contrôle de version décidera')
    wrapper.unmount()
  })

  it('propose de réessayer après une erreur', async () => {
    const wrapper = await mountPanel({
      state: 'error',
      error: 'Impossible d’enregistrer cet élément.',
    })
    ;[...body().querySelectorAll('[role="alert"] button')]
      .find((b) => b.textContent === 'Réessayer')!
      .dispatchEvent(new MouseEvent('click', { bubbles: true }))
    expect(wrapper.emitted('retry')).toHaveLength(1)
    wrapper.unmount()
  })

  it('verrouille un élément lié à une source et explique pourquoi', async () => {
    const wrapper = await mountPanel(
      {},
      item({ sourceRef: { domain: 'item', id: 'p' }, source: { available: false } }),
    )
    expect(text()).toContain('Source indisponible')
    expect((body().querySelector('#item-title') as HTMLInputElement).readOnly).toBe(true)
    expect((body().querySelector('#item-status') as HTMLSelectElement).disabled).toBe(true)
    expect(body().querySelector('#item-child')).toBeNull()
    wrapper.unmount()
  })

  it('signale un élément archivé en consultation seule, avec sa restauration', async () => {
    const wrapper = await mountPanel(
      { archived: true },
      item({ archivedAt: '2026-10-01T00:00:00Z' }),
    )
    expect(text()).toContain('Élément archivé')
    ;[...body().querySelectorAll('button')].find((b) => b.textContent === 'Restaurer')!.click()
    expect(wrapper.emitted('restore')).toHaveLength(1)
    const description = body().querySelector('#item-description') as HTMLElement
    expect(description.getAttribute('contenteditable')).toBe('false')
    expect(description.getAttribute('aria-readonly')).toBe('true')
    wrapper.unmount()
  })

  it('prévient quand le parent n’est plus disponible', async () => {
    const wrapper = await mountPanel({}, item({ parentId: 'gone' }))
    expect(text()).toContain('Parent indisponible')
    wrapper.unmount()
  })

  it('liste les sous-éléments et en ajoute un', async () => {
    const child = item({ id: 'c', title: 'Poser le pare-vapeur', parentId: 'a', status: 'Terminé' })
    const wrapper = await mountPanel({ children: [child] })
    const region = body().querySelector('section[aria-label="Sous-éléments"]')!
    expect(region.textContent).toContain('Poser le pare-vapeur')
    ;(region.querySelector('li button') as HTMLButtonElement).click()
    expect(wrapper.emitted('openItem')).toEqual([[child]])
    const input = body().querySelector('#item-child') as HTMLInputElement
    input.value = '  Acheter la laine  '
    input.dispatchEvent(new Event('input', { bubbles: true }))
    ;(body().querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { cancelable: true }),
    )
    expect(wrapper.emitted('addChild')).toEqual([['Acheter la laine']])
    wrapper.unmount()
  })

  it('émet le choix du mode d’ouverture et l’ouverture du parent', async () => {
    const parent = item({ id: 'p', title: 'Rénover' })
    const wrapper = await mountPanel({ parent }, item({ parentId: 'p' }))
    ;(body().querySelector('button[aria-label="Plein écran"]') as HTMLButtonElement).click()
    expect(wrapper.emitted('mode')).toEqual([['fullscreen']])
    ;(body().querySelector('nav button') as HTMLButtonElement).click()
    expect(wrapper.emitted('openItem')).toEqual([[parent]])
    wrapper.unmount()
  })

  it('affiche les champs du type et de la liste dans les propriétés', async () => {
    const severity = {
      id: 'sev',
      listId: 'l',
      name: 'Sévérité',
      type: 'select',
      options: ['Haute'],
      version: 1,
    } as OrganizationField
    useTaskTypes().all.value = [
      {
        id: 't',
        name: 'bug',
        singularName: 'Bug',
        pluralName: 'Bugs',
        icon: 'bug',
        color: 'red',
        description: '',
        order: 1,
        statuses: [],
        fields: ['sévérité'],
        defaultForLists: false,
        active: true,
        version: 1,
      } satisfies TaskType,
    ]
    const wrapper = await mountPanel(
      { fields: [priority, severity], types: ['task', 'bug'] },
      item({ type: 'bug' }),
    )
    const properties = body().querySelector('[aria-label="Propriétés"]')!
    expect(properties.querySelectorAll('#field-sev')).toHaveLength(1)
    expect(properties.querySelectorAll('#field-prio')).toHaveLength(1)
    expect(
      properties.compareDocumentPosition(
        [...body().querySelectorAll('h3')].find(
          (heading) => heading.textContent === 'Description',
        )!,
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    // le nom configuré s'affiche au singulier, le type reste celui de l'élément
    expect(fieldBy(wrapper, 'item-type').props('modelValue')).toBe('bug')
    expect(body().querySelector('#item-type')!.textContent).toContain('Bug')
    wrapper.unmount()
  })

  it('garde un type libre qui n’est plus configuré dans le choix', async () => {
    const wrapper = await mountPanel({}, item({ type: 'achat' }))
    const options = fieldOptions(wrapper, 'item-type').map((option) => option.label)
    expect(options).toEqual(['task', 'bug', 'achat'])
    wrapper.unmount()
  })
})
