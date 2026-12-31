import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import SelectField from '@/components/ds/SelectField.vue'
import { defaultViewState, type ViewState } from '@/lib/listViews'
import ViewControlBar from './ViewControlBar.vue'

type Props = InstanceType<typeof ViewControlBar>['$props']
let wrapper: ReturnType<typeof mount<typeof ViewControlBar>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
// Les panneaux sont rendus dans un portail du body.
const body = () => new DOMWrapper(document.body)
const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}

const mountBar = (props: Partial<Props> = {}, slots: Record<string, string> = {}) => {
  wrapper = mount(ViewControlBar, {
    props: {
      state: defaultViewState('table'),
      search: '',
      statuses: ['à acheter', 'terminé'],
      types: ['task'],
      dirty: false,
      canSave: true,
      isProtected: false,
      autosave: false,
      ...props,
    },
    slots,
    attachTo: document.body,
  })
  return wrapper
}
const lastState = (bar: ReturnType<typeof mountBar>) =>
  bar.emitted<[ViewState]>('update:state')!.at(-1)![0]
/** Bouton d'un panneau : son nom visible commence par `label` (l'étiquette ne se double pas en aria-label). */
const triggerEl = (label: string) =>
  [...document.body.querySelectorAll('button')].find((button) =>
    button.textContent?.trim().startsWith(label),
  )
const open = async (_bar: ReturnType<typeof mountBar>, label: string) => {
  triggerEl(label)!.click()
  await settle()
}
/** Liste déroulante du design system, par son nom accessible (aucun `<select>` natif). */
const select = (bar: ReturnType<typeof mountBar>, label: string) =>
  bar.findAllComponents(SelectField).find((field) => field.props('ariaLabel') === label)!
const choose = async (bar: ReturnType<typeof mountBar>, label: string, value: string) => {
  select(bar, label).vm.$emit('update:modelValue', value)
  await settle()
}
const options = (bar: ReturnType<typeof mountBar>, label: string) =>
  select(bar, label).props('options') as Array<{ value: string; label: string }>
const optionValues = (bar: ReturnType<typeof mountBar>, label: string) =>
  options(bar, label).map((option) => option.value)
const optionLabels = (bar: ReturnType<typeof mountBar>, label: string) =>
  options(bar, label).map((option) => option.label)
/** Case à cocher du design system (`role="checkbox"`) dont l'étiquette contient `text`. */
const checkboxes = () => [...document.body.querySelectorAll<HTMLElement>('[role="checkbox"]')]
const checkbox = (text: string) =>
  checkboxes().find((box) => box.closest('label')?.textContent?.includes(text))!
const radio = (value: string) =>
  document.body.querySelector<HTMLElement>(`[role="radio"][value="${value}"]`)!
const click = async (element: HTMLElement) => {
  element.click()
  await settle()
}

describe('ViewControlBar', () => {
  it('expose les contrôles Grouper, Colonnes, Filtrer, Trier, Personnaliser et la recherche', () => {
    const bar = mountBar({ state: defaultViewState('list') })
    for (const label of ['Grouper', 'Colonnes', 'Filtrer', 'Trier', 'Personnaliser'])
      expect(triggerEl(label)).toBeTruthy()
    expect(bar.get('[role="toolbar"]').attributes('aria-label')).toBe('Contrôles de la vue')
    expect(body().find('input[placeholder="Rechercher"]').exists()).toBe(true)
  })

  it('place le panneau GitHub dans la barre des contrôles de la vue', () => {
    const bar = mountBar({}, { leading: '<span data-testid="github-workflows">Actions</span>' })
    expect(bar.get('[role="toolbar"]').find('[data-testid="github-workflows"]').exists()).toBe(true)
  })

  it('émet la recherche saisie', async () => {
    const bar = mountBar()
    await body().get('input[placeholder="Rechercher"]').setValue('canapé')
    expect(bar.emitted('update:search')).toEqual([['canapé']])
  })

  it('change le regroupement', async () => {
    const bar = mountBar({ state: defaultViewState('list') })
    await open(bar, 'Grouper')
    await click(radio('type'))
    expect(lastState(bar).groupBy).toBe('type')
    await click(radio('none'))
    expect(lastState(bar).groupBy).toBe('')
  })

  it('ne propose Grouper, la densité et les sous-éléments que dans la vue Liste', async () => {
    mountBar({ state: defaultViewState('board') })
    expect(triggerEl('Grouper')).toBeUndefined()
    await open(undefined as never, 'Personnaliser')
    expect(body().text()).not.toContain('Densité')
    expect(body().text()).not.toContain('Sous-éléments')
    expect(body().text()).toContain('Masquer les éléments terminés')
  })

  it('règle les colonnes de statut du Board, jamais toutes masquées', async () => {
    const bar = mountBar({
      state: defaultViewState('board'),
      listStatuses: ['À faire', 'En cours', 'Terminé'],
    })
    await open(bar, 'Personnaliser')
    await click(checkbox('Terminé'))
    expect(lastState(bar).visibleStatuses).toEqual(['À faire', 'En cours'])
    await bar.setProps({ state: { ...defaultViewState('board'), visibleStatuses: ['En cours'] } })
    expect(checkbox('En cours').getAttribute('data-disabled')).not.toBeNull()
    await click(checkbox('Afficher les colonnes vides'))
    expect(lastState(bar).showEmptyColumns).toBe(true)
  })

  it('retire et rajoute une colonne en gardant l’ordre, jamais la dernière', async () => {
    const bar = mountBar({
      state: { ...defaultViewState('table'), columns: ['title', 'status', 'dueAt'] },
    })
    await open(bar, 'Colonnes')
    expect(body().find('input[type="checkbox"]').exists()).toBe(false)
    await click(checkboxes()[1]!)
    expect(lastState(bar).columns).toEqual(['title', 'dueAt'])
    await bar.setProps({ state: { ...defaultViewState('table'), columns: ['title', 'dueAt'] } })
    await click(checkboxes()[3]!)
    expect(lastState(bar).columns).toEqual(['title', 'dueAt', 'type'])
    await bar.setProps({ state: { ...defaultViewState('table'), columns: ['title'] } })
    expect(checkboxes()[0]!.hasAttribute('disabled')).toBe(true)
  })

  it('ajoute puis configure un filtre de statut avec plusieurs valeurs', async () => {
    const bar = mountBar()
    await open(bar, 'Filtrer')
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Ajouter un filtre'))!
      .trigger('click')
    expect(lastState(bar).filters).toEqual([{ field: 'title', operator: 'contains', values: [''] }])
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        filters: [{ field: 'title', operator: 'contains', values: [''] }],
      },
    })
    expect(body().find('select').exists()).toBe(false)
    await choose(bar, 'Champ du filtre 1', 'status')
    expect(lastState(bar).filters).toEqual([{ field: 'status', operator: 'in', values: [] }])
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        filters: [{ field: 'status', operator: 'in', values: [] }],
      },
    })
    expect(checkboxes()).toHaveLength(2)
    await click(checkbox('terminé'))
    expect(lastState(bar).filters[0]!.values).toEqual(['terminé'])
  })

  it('propose des opérateurs de date et masque la valeur pour « est vide »', async () => {
    const filters = [{ field: 'dueAt', operator: 'before', values: ['2026-01-01'] }]
    const bar = mountBar({ state: { ...defaultViewState('table'), filters } })
    await open(bar, 'Filtrer')
    expect(body().find('input[placeholder="jj/mm/aaaa"]').exists()).toBe(true)
    expect(optionLabels(bar, 'Opérateur du filtre 1')).toEqual([
      'avant le',
      'le',
      'après le',
      'est vide',
      'est renseignée',
    ])
    // Passer de « avant le » à « après le » garde la date saisie.
    await choose(bar, 'Opérateur du filtre 1', 'after')
    expect(lastState(bar).filters).toEqual([
      { field: 'dueAt', operator: 'after', values: ['2026-01-01'] },
    ])
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        filters: [{ field: 'dueAt', operator: 'empty', values: [] }],
      },
    })
    expect(body().find('input[placeholder="jj/mm/aaaa"]').exists()).toBe(false)
  })

  it('combine plusieurs filtres par ET ou par OU, sans proposer la logique pour un filtre seul', async () => {
    const filters = [
      { field: 'status', operator: 'in', values: ['En cours'] },
      { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
    ]
    const bar = mountBar({
      state: { ...defaultViewState('table'), filters },
    })
    await open(bar, 'Filtrer')

    expect(optionLabels(bar, 'Combiner les filtres')).toEqual([
      'Toutes les conditions (ET)',
      'Au moins une condition (OU)',
    ])
    await choose(bar, 'Combiner les filtres', 'or')
    expect(lastState(bar).filterLogic).toBe('or')

    await bar.setProps({ state: { ...defaultViewState('table'), filters: [filters[0]!] } })
    expect(
      bar
        .findAllComponents(SelectField)
        .some((field) => field.props('ariaLabel') === 'Combiner les filtres'),
    ).toBe(false)
  })

  it('borne l’imbrication des groupes et garde les conditions éditables dans chaque parenthèse', async () => {
    const bar = mountBar()
    await open(bar, 'Filtrer')
    const addGroup = (container: DOMWrapper<Element>) =>
      container
        .findAll('button')
        .filter((button) => button.text().includes('Ajouter un groupe'))
        .at(-1)!

    await addGroup(body()).trigger('click')
    await settle()
    await bar.setProps({ state: lastState(bar) })
    const firstGroup = body().find('[aria-label="Groupe de conditions niveau 1"]')
    expect(firstGroup.exists()).toBe(true)
    await addGroup(firstGroup).trigger('click')
    await settle()
    await bar.setProps({ state: lastState(bar) })
    const secondGroup = body().find('[aria-label="Groupe de conditions niveau 2"]')
    await addGroup(secondGroup).trigger('click')
    await settle()
    await bar.setProps({ state: lastState(bar) })
    const thirdGroup = body().find('[aria-label="Groupe de conditions niveau 3"]')
    expect(thirdGroup.exists()).toBe(true)
    expect(addGroup(thirdGroup).attributes('disabled')).toBeDefined()

    const addCondition = thirdGroup
      .findAll('button')
      .find((button) => button.text().includes('Ajouter une condition'))!
    await addCondition.trigger('click')
    expect(lastState(bar).filterExpression.children).toHaveLength(1)
    expect(lastState(bar).filters).toEqual([{ field: 'title', operator: 'contains', values: [''] }])
  })

  it('propose des seuils relatifs pour la date d’achèvement avec une valeur entière en jours', async () => {
    const filters = [{ field: 'completedAt', operator: 'before', values: ['2026-01-01'] }]
    const bar = mountBar({ state: { ...defaultViewState('table'), filters } })
    await open(bar, 'Filtrer')
    expect(body().find('input[placeholder="jj/mm/aaaa"]').exists()).toBe(true)
    expect(optionLabels(bar, 'Opérateur du filtre 1')).toEqual([
      'avant le',
      'après le',
      'il y a plus de jours que',
      'il y a moins de jours que',
    ])
    await choose(bar, 'Opérateur du filtre 1', 'older-than-days')
    expect(lastState(bar).filters[0]!.values).toEqual([])
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        filters: [{ field: 'completedAt', operator: 'older-than-days', values: ['3'] }],
      },
    })
    const days = body().find('input[type="number"]')
    expect(days.attributes('min')).toBe('0')
    expect(days.attributes('max')).toBe('36500')
    expect(days.attributes('step')).toBe('1')
  })

  it('supprime un filtre, efface tout et plafonne à 8 filtres', async () => {
    const filters = Array.from({ length: 8 }, () => ({
      field: 'title',
      operator: 'contains',
      values: ['x'],
    }))
    const bar = mountBar({ state: { ...defaultViewState('table'), filters } })
    await open(bar, 'Filtrer')
    expect(
      body()
        .findAll('button')
        .find((button) => button.text().includes('Ajouter un filtre'))!
        .attributes('disabled'),
    ).toBeDefined()
    await body().get('button[aria-label="Supprimer le filtre 3"]').trigger('click')
    expect(lastState(bar).filters).toHaveLength(7)
    await body()
      .findAll('button')
      .find((button) => button.text() === 'Tout effacer')!
      .trigger('click')
    expect(lastState(bar).filters).toEqual([])
  })

  it('ajoute des tris distincts, plafonnés à 3', async () => {
    const bar = mountBar()
    await open(bar, 'Trier')
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Ajouter un tri'))!
      .trigger('click')
    // « Ordre » est le tri par défaut : le premier critère ajouté est un vrai champ.
    expect(lastState(bar).sorts).toEqual([{ field: 'title', direction: 'asc' }])
    const sorts = [
      { field: 'status', direction: 'asc' as const },
      { field: 'title', direction: 'asc' as const },
      { field: 'dueAt', direction: 'desc' as const },
    ]
    await bar.setProps({ state: { ...defaultViewState('table'), sorts } })
    expect(
      body()
        .findAll('button')
        .find((button) => button.text().includes('Ajouter un tri'))!
        .attributes('disabled'),
    ).toBeDefined()
    expect(optionValues(bar, 'Champ du tri 1')).toEqual(['status', 'type', 'publicId'])
    await choose(bar, 'Sens du tri 2', 'desc')
    expect(lastState(bar).sorts[1]).toEqual({ field: 'title', direction: 'desc' })
    // Changer le champ d'un critère garde sa ligne (et donc le focus clavier).
    const row = select(bar, 'Champ du tri 1').element
    await choose(bar, 'Champ du tri 1', 'type')
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        sorts: [{ ...sorts[0]!, field: 'type' }, ...sorts.slice(1)],
      },
    })
    expect(select(bar, 'Champ du tri 1').element).toBe(row)
    await body().get('button[aria-label="Supprimer le tri 1"]').trigger('click')
    expect(lastState(bar).sorts.map((sort) => sort.field)).toEqual(['title', 'dueAt'])
  })

  it('propose l’identifiant Girdra comme champ de tri', async () => {
    const bar = mountBar()
    await open(bar, 'Trier')
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Ajouter un tri'))!
      .trigger('click')
    await bar.setProps({ state: lastState(bar) })
    await choose(bar, 'Champ du tri 1', 'publicId')
    await bar.setProps({ state: lastState(bar) })
    await choose(bar, 'Sens du tri 1', 'desc')
    expect(lastState(bar).sorts).toEqual([{ field: 'publicId', direction: 'desc' }])
  })

  it('change la densité', async () => {
    const bar = mountBar({ state: defaultViewState('list') })
    await open(bar, 'Personnaliser')
    await click(radio('compact'))
    expect(lastState(bar).density).toBe('compact')
  })

  it('règle l’affichage des sous-éléments et masque les éléments fermés', async () => {
    const bar = mountBar({ state: defaultViewState('list') })
    await open(bar, 'Personnaliser')
    for (const mode of ['separate', 'grouped', 'tree', 'roots']) expect(radio(mode)).toBeTruthy()
    await click(radio('tree'))
    expect(lastState(bar).children).toBe('tree')
    await click(checkbox('Masquer'))
    expect(lastState(bar).hideClosed).toBe(true)
  })

  it('n’affiche « Vue modifiée » et « Enregistrer » que si la vue a changé', async () => {
    const bar = mountBar()
    expect(bar.text()).not.toContain('Vue modifiée')
    expect(triggerEl('Enregistrer')).toBeUndefined()
    // Les options restent accessibles, pour activer l'enregistrement automatique d'emblée.
    expect(triggerEl('Options')).toBeTruthy()
    await bar.setProps({ dirty: true })
    expect(bar.text()).toContain('Vue modifiée')
    await click(triggerEl('Enregistrer')!)
    expect(bar.emitted('save')).toHaveLength(1)
  })

  it('montre l’état de l’enregistrement automatique à la place du bouton', async () => {
    const bar = mountBar({ dirty: true, autosave: true, autosaveStatus: 'saving' })
    expect(bar.text()).toContain('Enregistrement…')
    expect(bar.text()).not.toContain('Vue modifiée')
    expect(triggerEl('Enregistrer')).toBeUndefined()
    await bar.setProps({ dirty: false, autosaveStatus: 'saved' })
    expect(bar.text()).toContain('Enregistrée')
    await bar.setProps({ dirty: true, autosaveStatus: 'error' })
    await click(triggerEl('Réessayer')!)
    expect(bar.emitted('save')).toHaveLength(1)
  })

  it('propose « Enregistrer comme nouvelle vue » quand la vue ne peut pas être enregistrée', async () => {
    const bar = mountBar({ dirty: true, canSave: false })
    expect(
      body()
        .findAll('button')
        .some((button) => button.text() === 'Enregistrer la vue'),
    ).toBe(false)
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Enregistrer comme nouvelle vue'))!
      .trigger('click')
    expect(bar.emitted('save-as-new')).toHaveLength(1)
  })

  it('explique la protection dans le menu d’options', async () => {
    const bar = mountBar({ dirty: true, canSave: false, isProtected: true })
    await open(bar, 'Options')
    expect(body().text()).toContain('retirez la protection')
    expect(body().text()).not.toContain('Enregistrement automatique')
  })

  it('active l’enregistrement automatique, annule les changements et enregistre comme nouvelle', async () => {
    const bar = mountBar({ dirty: true })
    await open(bar, 'Options')
    await click(document.body.querySelector<HTMLElement>('[role="switch"]')!)
    expect(bar.emitted('autosave')).toEqual([[true]])
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Annuler les changements'))!
      .trigger('click')
    expect(bar.emitted('revert')).toHaveLength(1)
    await open(bar, 'Options')
    const asNew = body()
      .findAll('button')
      .filter((button) => button.text() === 'Enregistrer comme nouvelle vue')
    await asNew.at(-1)!.trigger('click')
    expect(bar.emitted('save-as-new')).toHaveLength(1)
  })

  it('ferme une fenêtre avec Échap', async () => {
    const bar = mountBar({ state: defaultViewState('list') })
    await open(bar, 'Grouper')
    expect(body().find('[role="dialog"]').exists()).toBe(true)
    await body().get('[role="dialog"]').trigger('keydown', { key: 'Escape' })
    expect(body().find('[role="dialog"]').exists()).toBe(false)
  })

  describe('champs personnalisés, filtres et largeur étroite', () => {
    const priority = {
      id: 'prio',
      listId: 'l',
      name: 'Priorité',
      type: 'select',
      options: ['Haute', 'Basse'],
      version: 1,
    }

    it('filtre sur un champ personnalisé de la liste, par exemple une priorité', async () => {
      const bar = mountBar({ fields: [priority] })
      await open(bar, 'Filtrer')
      await body()
        .findAll('button')
        .find((button) => button.text().includes('Ajouter un filtre'))!
        .trigger('click')
      await bar.setProps({
        state: {
          ...defaultViewState('table'),
          filters: [{ field: 'title', operator: 'contains', values: [''] }],
        },
      })
      expect(optionLabels(bar, 'Champ du filtre 1')).toContain('Priorité')
      await choose(bar, 'Champ du filtre 1', 'field:prio')
      expect(lastState(bar).filters).toEqual([{ field: 'field:prio', operator: 'in', values: [] }])
      await bar.setProps({
        state: {
          ...defaultViewState('table'),
          filters: [{ field: 'field:prio', operator: 'in', values: [] }],
        },
      })
      expect(optionLabels(bar, 'Opérateur du filtre 1')).toEqual([
        'est parmi',
        'est vide',
        'est renseigné',
      ])
      expect(checkboxes()).toHaveLength(2)
      await click(checkbox('Haute'))
      expect(lastState(bar).filters[0]!.values).toEqual(['Haute'])
    })

    it('garde les filtres dans le menu sans afficher de puces sous la barre', () => {
      const filters = [
        { field: 'status', operator: 'in', values: ['à acheter'] },
        { field: 'field:prio', operator: 'in', values: ['Haute', 'Basse'] },
        { field: 'title', operator: 'contains', values: [''] },
      ]
      const bar = mountBar({ fields: [priority], state: { ...defaultViewState('table'), filters } })
      expect(bar.find('ul[aria-label="Filtres actifs"]').exists()).toBe(false)
      expect(triggerEl('Filtrer')!.textContent).toContain('2')
    })

    it('regroupe colonnes et densité dans « Plus » sur les écrans étroits', async () => {
      mountBar({ state: defaultViewState('list') })
      const more = triggerEl('Plus')!
      expect(more.classList).toContain('md:hidden')
      expect(triggerEl('Colonnes')!.classList).toContain('hidden')
      more.click()
      await settle()
      expect(body().text()).toContain('Colonnes visibles')
      expect(body().text()).toContain('Densité')
    })

    it('signale la vue modifiée sans dépendre de la couleur', () => {
      const bar = mountBar({ dirty: true })
      const status = bar.get('[role="status"]')
      expect(status.text()).toContain('Vue modifiée')
      expect(status.attributes('title')).toBe('Modifications non enregistrées')
    })
  })
})
