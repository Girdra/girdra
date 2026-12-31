import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  route: { path: '/listes', query: {} as Record<string, string> },
  listOrganizationSpaces: vi.fn(),
  listOrganizationFolders: vi.fn(),
  listOrganizationLists: vi.fn(),
  createOrganizationSpace: vi.fn(),
  createOrganizationFolder: vi.fn(),
  createOrganizationList: vi.fn(),
  saveOrganizationSpace: vi.fn(),
  saveOrganizationFolder: vi.fn(),
  saveOrganizationList: vi.fn(),
  moveOrganizationList: vi.fn(),
  reorderOrganizationHierarchy: vi.fn(),
  archiveOrganizationSpace: vi.fn(),
  archiveOrganizationFolder: vi.fn(),
  archiveOrganizationList: vi.fn(),
}))
vi.mock('vue-router', () => ({
  useRoute: () => mocks.route,
  useRouter: () => ({ push: mocks.push }),
}))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  },
  listSavedViews: vi.fn().mockResolvedValue([]),
  createSavedView: vi.fn(),
  archiveSavedView: vi.fn(),
  api: mocks,
}))
const { default: WorkspaceTree } = await import('./WorkspaceTree.vue')
const { useWorkspace } = await import('@/composables/useWorkspace')

const space = (id: string, name: string, order = 0, extra = {}): OrganizationSpace => ({
  id,
  ownerId: 'o',
  name,
  description: 'desc',
  icon: '',
  color: '',
  order,
  version: 1,
  ...extra,
})
const folder = (id: string, spaceId: string, name: string, order = 0): OrganizationFolder => ({
  id,
  ownerId: 'o',
  spaceId,
  name,
  icon: '',
  color: '',
  order,
  version: 1,
})
const list = (
  id: string,
  name: string,
  extra: Partial<OrganizationList> = {},
): OrganizationList => ({
  id,
  ownerId: 'o',
  name,
  description: '',
  domain: 'follow_up_list',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  version: 1,
  ...extra,
})

let wrapper: ReturnType<typeof mount<typeof WorkspaceTree>> | undefined
const $ = <T extends Element>(selector: string) => document.body.querySelector<T>(selector)!
const items = () => wrapper!.findAll('[role="treeitem"]')
const names = () => items().map((item) => item.text())
const byName = (name: string) => items().find((item) => item.text() === name)!
const labelled = (label: string) => wrapper!.get(`button[aria-label="${label}"]`)
// Les menus reka-ui se rendent dans un portail du body, après un cycle de rendu.
const openMenu = async (label: string) => {
  await labelled(label).trigger('click')
  await flushPromises()
}
const menuItem = (label: string) =>
  new DOMWrapper(
    [...document.body.querySelectorAll('[role="menuitem"]')].find((entry) =>
      entry.textContent?.includes(label),
    )!,
  )
// Les choix qui ouvrent une saisie ou une fenêtre sont émis une fois le menu refermé.
const choose = async (label: string) => {
  await menuItem(label).trigger('click')
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
  await flushPromises()
}
const fill = async (selector: string, value: string) => {
  const input = $<HTMLInputElement>(selector)
  input.value = value
  input.dispatchEvent(new Event('input'))
  await wrapper!.vm.$nextTick()
}
const submitDialog = async () => {
  $('form').dispatchEvent(new Event('submit', { cancelable: true }))
  await flushPromises()
}

async function mountTree(query: Record<string, string> = {}) {
  mocks.route.query = query
  // AppShell owns the loading; the tree only renders the shared workspace state.
  await useWorkspace().load()
  wrapper = mount(WorkspaceTree, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } },
  })
  await flushPromises()
  return wrapper
}

describe('WorkspaceTree', () => {
  beforeEach(async () => {
    localStorage.clear()
    for (const key of Object.keys(mocks) as Array<keyof typeof mocks>) {
      const value = mocks[key]
      if (typeof value === 'function' && 'mockReset' in value) value.mockReset()
    }
    mocks.listOrganizationSpaces.mockResolvedValue([
      space('home', 'Maison', 1),
      space('dev', 'Dev Hello asso', 2),
    ])
    mocks.listOrganizationFolders.mockResolvedValue([
      folder('achats', 'home', 'Achats et devis', 1),
      folder('finances', 'home', 'Finances', 2),
    ])
    mocks.listOrganizationLists.mockResolvedValue([
      list('a', 'Achats', { spaceId: 'home', folderId: 'achats', order: 1 }),
      list('d', 'Devis', { spaceId: 'home', folderId: 'achats', order: 2 }),
      list('c', 'Courses', { spaceId: 'home', order: 1 }),
    ])
    mocks.reorderOrganizationHierarchy.mockImplementation(
      (_kind: string, targets: Array<{ id: string; version: number; order: number }>) =>
        Promise.resolve(targets.map((target) => ({ ...target, version: target.version + 1 }))),
    )
    const workspace = useWorkspace()
    workspace.spaces.value = []
    workspace.folders.value = []
    workspace.lists.value = []
    workspace.notice.value = ''
    workspace.loaded.value = false
  })
  afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
    document.body.innerHTML = ''
  })

  it('affiche espaces ouverts et dossiers fermés avec les niveaux ARIA', async () => {
    await mountTree()
    expect(names()).toEqual(['Maison', 'Achats et devis', 'Finances', 'Courses', 'Dev Hello asso'])
    expect(items().map((item) => item.attributes('aria-level'))).toEqual(['1', '2', '2', '2', '1'])
    expect(byName('Maison').attributes('aria-expanded')).toBe('true')
    expect(byName('Achats et devis').attributes('aria-expanded')).toBe('false')
    expect(wrapper!.get('[role="tree"]').attributes('aria-label')).toBe(
      'Espaces, dossiers et listes',
    )
  })

  it('compte les listes de chaque espace et dossier', async () => {
    await mountTree()
    expect(wrapper!.get('[aria-label="3 liste(s)"]').text()).toBe('3')
    expect(wrapper!.findAll('[aria-label="2 liste(s)"]')).toHaveLength(1)
    // un dossier sans liste n'affiche pas de compteur ; le texte complet reste en infobulle
    expect(wrapper!.find('[aria-label="0 liste(s)"]').exists()).toBe(false)
  })

  it('ouvre et ferme un dossier, et mémorise l’état', async () => {
    await mountTree()
    await byName('Achats et devis').trigger('click')
    expect(names()).toContain('Devis')
    expect(JSON.parse(localStorage.getItem('girdra-navigation-tree')!)).toContain('achats')
    await byName('Achats et devis').trigger('click')
    expect(names()).not.toContain('Devis')
  })

  it('déplie les ancêtres de la liste ouverte et la signale comme page courante', async () => {
    await mountTree({ listId: 'd' })
    expect(byName('Devis').attributes('aria-current')).toBe('page')
    expect(byName('Achats et devis').attributes('aria-expanded')).toBe('true')
    expect(
      items()
        .find((item) => item.text() === 'Devis')!
        .attributes('aria-level'),
    ).toBe('3')
  })

  it('ouvre une liste au clic', async () => {
    await mountTree()
    await byName('Courses').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({
      name: 'liste',
      params: { segments: ['home', 'c'] },
      query: {},
    })
  })

  it('ouvre les menus des espaces, dossiers et listes au clic droit', async () => {
    await mountTree()
    const targets: Array<[string, string]> = [
      ['Maison', 'Renommer l’espace'],
      ['Achats et devis', 'Renommer le dossier'],
      ['Courses', 'Renommer la liste'],
    ]
    for (const [name, entry] of targets) {
      const treeItem = byName(name)
      treeItem.element.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 20,
          clientY: 20,
        }),
      )
      await flushPromises()
      expect(menuItem(entry).exists()).toBe(true)
      await new DOMWrapper(document.body.querySelector('[role="menu"]')!).trigger('keydown', {
        key: 'Escape',
      })
      await flushPromises()
    }
  })

  it('prévient seulement quand on navigue, pour ne pas refermer le tiroir mobile à chaque clic', async () => {
    await mountTree()
    await byName('Achats et devis').trigger('click')
    await openMenu('Actions de la liste Courses')
    await menuItem('Monter').trigger('click')
    expect(wrapper!.emitted('navigate')).toBeUndefined()
    await byName('Courses').trigger('click')
    expect(wrapper!.emitted('navigate')).toHaveLength(1)
    expect(wrapper!.find('a[href="/listes?listId=achats"]').exists()).toBe(false)
  })

  it('crée un espace depuis « Nouvel espace » avec nom, icône et couleur', async () => {
    mocks.createOrganizationSpace.mockResolvedValue(space('hello', 'Hello asso', 3))
    await mountTree()
    await openMenu('Nouvel espace')
    expect($('[role="dialog"]').getAttribute('aria-label')).toBe('Nouvel espace')
    expect(document.activeElement).toBe($('input[maxlength="80"]'))
    await fill('input[maxlength="80"]', '  Hello asso ')
    $<HTMLInputElement>('input[name="hierarchy-icon"][value="code"]').click()
    $<HTMLInputElement>('input[name="hierarchy-color"][value="blue"]').click()
    await wrapper!.vm.$nextTick()
    await submitDialog()
    expect(mocks.createOrganizationSpace).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'Hello asso', icon: 'code', color: 'blue', order: 3 }),
    )
    expect(names()).toContain('Hello asso')
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
  })

  it('ne valide pas un nom vide', async () => {
    await mountTree()
    await openMenu('Nouvel espace')
    await fill('input[maxlength="80"]', '   ')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    await submitDialog()
    expect(mocks.createOrganizationSpace).not.toHaveBeenCalled()
  })

  it('crée un dossier dans un espace via le menu « + »', async () => {
    mocks.createOrganizationFolder.mockResolvedValue(folder('hello', 'dev', 'Sprints', 1))
    await mountTree()
    await openMenu('Ajouter dans Dev Hello asso')
    await menuItem('Nouveau dossier').trigger('click')
    expect(document.body.textContent).toContain('Dans Dev Hello asso')
    await fill('input[maxlength="80"]', 'Sprints')
    await submitDialog()
    expect(mocks.createOrganizationFolder).toHaveBeenCalledWith(
      expect.objectContaining({ spaceId: 'dev', name: 'Sprints', order: 1 }),
    )
    expect(names()).toContain('Sprints')
  })

  it('crée une liste dans un dossier puis l’ouvre', async () => {
    mocks.createOrganizationList.mockResolvedValue(
      list('n', 'Backlog', { spaceId: 'home', folderId: 'finances', order: 1 }),
    )
    await mountTree()
    await openMenu('Nouvelle liste dans Finances')
    expect(document.body.textContent).toContain('Dans Maison / Finances')
    await fill('input[maxlength="80"]', 'Backlog')
    await submitDialog()
    expect(mocks.createOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ spaceId: 'home', folderId: 'finances', name: 'Backlog' }),
    )
    expect(mocks.push).toHaveBeenCalledWith({
      name: 'liste',
      params: { segments: ['home', 'finances', 'n'] },
      query: {},
    })
    expect(byName('Finances').attributes('aria-expanded')).toBe('true')
  })

  it('crée une liste à la racine d’un espace depuis le menu « + »', async () => {
    mocks.createOrganizationList.mockResolvedValue(list('r', 'Libre', { spaceId: 'dev', order: 1 }))
    await mountTree()
    await openMenu('Ajouter dans Dev Hello asso')
    await menuItem('Nouvelle liste').trigger('click')
    await fill('input[maxlength="80"]', 'Libre')
    await submitDialog()
    const body = mocks.createOrganizationList.mock.calls[0]![0]
    expect(body).toMatchObject({ spaceId: 'dev', name: 'Libre' })
    expect('folderId' in body).toBe(false)
  })

  it('modifie un espace avec ses valeurs actuelles préremplies', async () => {
    mocks.saveOrganizationSpace.mockResolvedValue(space('home', 'Ma maison', 1, { version: 2 }))
    await mountTree()
    await openMenu('Actions de l’espace Maison')
    await choose('Renommer l’espace')
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Maison')
    expect($<HTMLTextAreaElement>('textarea').value).toBe('desc')
    await fill('input[maxlength="80"]', 'Ma maison')
    await submitDialog()
    expect(mocks.saveOrganizationSpace).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'home' }),
      expect.objectContaining({ name: 'Ma maison', description: 'desc' }),
    )
    expect(names()).toContain('Ma maison')
  })

  it('modifie un dossier et une liste', async () => {
    mocks.saveOrganizationFolder.mockResolvedValue(folder('finances', 'home', 'Argent', 2))
    mocks.saveOrganizationList.mockResolvedValue(
      list('c', 'Courses du mois', { spaceId: 'home', version: 2 }),
    )
    await mountTree()
    await openMenu('Actions du dossier Finances')
    await choose('Renommer le dossier')
    expect(document.body.querySelector('textarea')).toBeNull()
    await fill('input[maxlength="80"]', 'Argent')
    await submitDialog()
    expect(mocks.saveOrganizationFolder).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'finances' }),
      expect.objectContaining({ name: 'Argent' }),
    )

    await openMenu('Actions de la liste Courses')
    await choose('Renommer la liste')
    await fill('input[maxlength="80"]', 'Courses du mois')
    await submitDialog()
    expect(mocks.saveOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'c' }),
      expect.objectContaining({ name: 'Courses du mois' }),
    )
  })

  it('désactive « Monter » en tête et « Descendre » en queue', async () => {
    await mountTree()
    await openMenu('Actions de l’espace Maison')
    expect(menuItem('Monter').attributes('data-disabled')).toBeDefined()
    expect(menuItem('Descendre').attributes('data-disabled')).toBeUndefined()
  })

  it('monte un espace', async () => {
    await mountTree()
    await openMenu('Actions de l’espace Dev Hello asso')
    await menuItem('Monter').trigger('click')
    await flushPromises()
    expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('space', [
      { id: 'dev', version: 1, order: 1 },
      { id: 'home', version: 1, order: 2 },
    ])
    expect(names().indexOf('Dev Hello asso')).toBeLessThan(names().indexOf('Maison'))
  })

  it('déplace une liste vers un autre espace', async () => {
    mocks.moveOrganizationList.mockImplementation(
      (entity: OrganizationList, place: { spaceId: string; order: number }) =>
        Promise.resolve({
          ...entity,
          spaceId: place.spaceId,
          folderId: undefined,
          order: place.order,
          version: 2,
        }),
    )
    await mountTree()
    await openMenu('Actions de la liste Courses')
    await menuItem('Déplacer vers').trigger('click')
    expect(document.body.textContent).toContain('Maison / Finances')
    expect(document.body.textContent).toContain('Actuel')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    $<HTMLInputElement>('input[name="move-destination"][value="dev"]').click()
    await wrapper!.vm.$nextTick()
    await submitDialog()
    expect(mocks.moveOrganizationList).toHaveBeenCalledWith(expect.objectContaining({ id: 'c' }), {
      spaceId: 'dev',
      order: 1,
    })
    expect(byName('Dev Hello asso').attributes('aria-expanded')).toBe('true')
    expect(names()).toContain('Courses')
  })

  it('déplace une liste par glisser-déposer vers un dossier', async () => {
    mocks.moveOrganizationList.mockImplementation(
      (entity: OrganizationList, place: { spaceId: string; folderId?: string; order: number }) =>
        Promise.resolve({ ...entity, ...place, version: entity.version + 1 }),
    )
    await mountTree()
    await byName('Achats et devis').trigger('click')
    await byName('Achats').trigger('dragstart')
    await byName('Finances').trigger('drop')
    await flushPromises()
    expect(mocks.moveOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a', version: 1 }),
      { spaceId: 'home', folderId: 'finances', order: 1 },
    )
  })

  describe('glisser-déposer : zones avant / après / dedans', () => {
    // jsdom n'a pas de mise en page : chaque ligne mesure 28 px de haut.
    const measured = (name: string) => {
      const row = byName(name)
      row.element.getBoundingClientRect = () => ({ top: 0, height: 28 }) as DOMRect
      return row
    }
    const over = async (name: string, y: number) => {
      const row = measured(name)
      const event = new Event('dragover', { bubbles: true, cancelable: true })
      Object.defineProperty(event, 'clientY', { value: y })
      row.element.dispatchEvent(event)
      await wrapper!.vm.$nextTick()
      return { row, accepted: event.defaultPrevented }
    }
    const dropOn = async (name: string, y: number) => {
      const row = measured(name)
      const event = new Event('drop', { bubbles: true, cancelable: true })
      Object.defineProperty(event, 'clientY', { value: y })
      row.element.dispatchEvent(event)
      await flushPromises()
    }
    const announcement = () => wrapper!.get('[data-testid="tree-drop-announcement"]').text()

    it('place un espace avant ou après un autre selon la moitié visée, avec un trait de 2 px', async () => {
      await mountTree()
      await byName('Dev Hello asso').trigger('dragstart')
      expect((await over('Maison', 3)).row.attributes('data-drop-over')).toBe('before')
      expect((await over('Maison', 24)).row.attributes('data-drop-over')).toBe('after')
      await over('Maison', 3)
      await dropOn('Maison', 3)
      expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('space', [
        { id: 'dev', version: 1, order: 1 },
        { id: 'home', version: 1, order: 2 },
      ])
      expect(announcement()).toBe('Espace « Dev Hello asso » placé avant « Maison ».')
      expect(wrapper!.find('[data-drop-over]').exists()).toBe(false)
    })

    it('ne bouge rien quand l’espace est déjà à la place visée', async () => {
      await mountTree()
      await byName('Dev Hello asso').trigger('dragstart')
      await dropOn('Maison', 24) // après Maison : c'est déjà le cas
      expect(mocks.reorderOrganizationHierarchy).not.toHaveBeenCalled()
    })

    it('place « après » : Maison passe après Dev Hello asso', async () => {
      await mountTree()
      await byName('Maison').trigger('dragstart')
      await dropOn('Dev Hello asso', 24)
      expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('space', [
        { id: 'dev', version: 1, order: 1 },
        { id: 'home', version: 1, order: 2 },
      ])
    })

    it('range une liste dans un dossier sur toute la hauteur de la ligne et l’annonce', async () => {
      mocks.moveOrganizationList.mockImplementation(
        (entity: OrganizationList, place: { spaceId: string; folderId?: string; order: number }) =>
          Promise.resolve({ ...entity, ...place, version: entity.version + 1 }),
      )
      await mountTree()
      await byName('Courses').trigger('dragstart')
      for (const y of [1, 14, 27]) {
        const { row, accepted } = await over('Finances', y)
        expect(accepted).toBe(true)
        expect(row.attributes('data-drop-over')).toBe('inside')
      }
      await dropOn('Finances', 1)
      expect(mocks.moveOrganizationList).toHaveBeenCalledWith(
        expect.objectContaining({ id: 'c' }),
        { spaceId: 'home', folderId: 'finances', order: 1 },
      )
      expect(announcement()).toBe('Liste « Courses » déplacée dans le dossier « Finances ».')
    })

    it('refuse un dépôt hors hiérarchie : pas de surbrillance ni de dépôt possible', async () => {
      await mountTree()
      await byName('Finances').trigger('dragstart')
      const refused = await over('Courses', 10)
      expect(refused.accepted).toBe(false)
      expect(refused.row.attributes('data-drop-over')).toBeUndefined()
      await dropOn('Courses', 10)
      expect(mocks.reorderOrganizationHierarchy).not.toHaveBeenCalled()
      expect(mocks.moveOrganizationList).not.toHaveBeenCalled()
    })

    it('place une liste avant ou après sa voisine du dossier', async () => {
      await mountTree()
      await byName('Achats et devis').trigger('click')
      await byName('Achats').trigger('dragstart')
      await dropOn('Devis', 3) // avant Devis : Achats y est déjà
      expect(mocks.reorderOrganizationHierarchy).not.toHaveBeenCalled()
      await byName('Achats').trigger('dragstart')
      await dropOn('Devis', 24)
      expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('list', [
        { id: 'd', version: 1, order: 1 },
        { id: 'a', version: 1, order: 2 },
      ])
      expect(announcement()).toBe('Liste « Achats » placée après « Devis ».')
    })
  })

  it('archive un espace non vide sans archiver ses descendants', async () => {
    mocks.archiveOrganizationSpace.mockResolvedValue({
      id: 'home',
      name: 'Maison',
      archivedAt: '2026-01-01T00:00:00Z',
      version: 2,
    })
    await mountTree()
    await openMenu('Actions de l’espace Maison')
    await menuItem('Archiver l’espace').trigger('click')
    const text = document.body.textContent ?? ''
    expect(text).toContain('Les éléments descendants restent actifs')
    await [...document.body.querySelectorAll('button')]
      .find((button) => button.textContent === 'Archiver')!
      .click()
    await flushPromises()
    expect(mocks.archiveOrganizationSpace).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'home' }),
    )
    expect(names()).not.toContain('Maison')
    expect(names()).not.toContain('Achats et devis')
    expect(names()).not.toContain('Courses')
  })

  it('archive un espace vide après confirmation', async () => {
    mocks.archiveOrganizationSpace.mockResolvedValue({
      id: 'dev',
      name: 'Dev Hello asso',
      archivedAt: '2026-01-01T00:00:00Z',
      version: 2,
    })
    await mountTree()
    await openMenu('Actions de l’espace Dev Hello asso')
    await menuItem('Archiver l’espace').trigger('click')
    expect(document.body.textContent).toContain('Les éléments descendants restent actifs')
    const confirm = [...document.body.querySelectorAll('button')].find(
      (button) => button.textContent === 'Archiver',
    )!
    confirm.click()
    await flushPromises()
    expect(mocks.archiveOrganizationSpace).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'dev' }),
    )
    expect(names()).not.toContain('Dev Hello asso')
  })

  it('archiver la liste ouverte ramène à la page des listes', async () => {
    mocks.archiveOrganizationList.mockResolvedValue({})
    await mountTree({ listId: 'c' })
    await openMenu('Actions de la liste Courses')
    await menuItem('Archiver la liste').trigger('click')
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent === 'Archiver')!
      .click()
    await flushPromises()
    expect(mocks.push).toHaveBeenCalledWith({ path: '/listes' })
  })

  it('recharge l’arbre quand une écriture entre en conflit de version', async () => {
    const { ApiError } = await import('@/lib/api')
    mocks.saveOrganizationSpace.mockRejectedValue(new ApiError('conflit', 409))
    await mountTree()
    mocks.listOrganizationSpaces.mockResolvedValue([
      space('home', 'Renommée ailleurs', 1, { version: 4 }),
    ])
    await openMenu('Actions de l’espace Maison')
    await choose('Renommer l’espace')
    await fill('input[maxlength="80"]', 'Local')
    await submitDialog()
    expect(wrapper!.text()).toContain('modifiés ailleurs')
    expect(names()).toContain('Renommée ailleurs')
    expect($('[role="dialog"]')).not.toBeNull()
  })

  it('navigue au clavier : flèches, Début, Fin, droite et gauche', async () => {
    await mountTree()
    const press = async (key: string, target = document.activeElement as HTMLElement) => {
      target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
      await wrapper!.vm.$nextTick()
    }
    ;(byName('Maison').element as HTMLElement).focus()
    await press('ArrowDown')
    expect(document.activeElement?.textContent).toContain('Achats et devis')
    await press('End')
    expect(document.activeElement?.textContent).toContain('Dev Hello asso')
    await press('Home')
    expect(document.activeElement?.textContent).toContain('Maison')
    await press('ArrowDown')
    await press('ArrowRight')
    expect(byName('Achats et devis').attributes('aria-expanded')).toBe('true')
    await press('ArrowRight')
    expect(document.activeElement?.textContent).toContain('Achats')
    await press('ArrowLeft')
    expect(document.activeElement?.textContent).toContain('Achats et devis')
    await press('ArrowLeft')
    expect(byName('Achats et devis').attributes('aria-expanded')).toBe('false')
    await press('ArrowLeft')
    expect(document.activeElement?.textContent).toContain('Maison')
  })

  it('gère les favoris d’une liste', async () => {
    await mountTree()
    await openMenu('Ajouter Courses aux favoris')
    expect(wrapper!.find('button[aria-label="Retirer Courses des favoris"]').exists()).toBe(true)
    expect(wrapper!.text()).toContain('Favoris')
  })

  it('range les listes sans espace dans « Autres listes » sans actions de gestion', async () => {
    mocks.listOrganizationLists.mockResolvedValue([list('x', 'Orpheline')])
    await mountTree()
    expect(names()).toContain('Autres listes')
    expect(wrapper!.find('button[aria-label="Actions de l’espace Autres listes"]').exists()).toBe(
      false,
    )
  })

  it('conserve les destinations dans l’arborescence sans répéter le bloc métier', async () => {
    await mountTree()
    expect(wrapper!.find('[data-node="achats"]').exists()).toBe(true)
    expect(wrapper!.text()).not.toContain('Écrans métier')
  })

  it('affiche un squelette annoncé tant que l’arborescence n’est pas chargée', async () => {
    mocks.route.query = {}
    const workspace = useWorkspace()
    workspace.loaded.value = false
    wrapper = mount(WorkspaceTree, {
      attachTo: document.body,
      global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } },
    })
    expect(wrapper.get('[role="status"]').attributes('aria-label')).toBe(
      'Chargement de l’arborescence',
    )
    expect(wrapper.find('[role="tree"]').exists()).toBe(false)
    await workspace.load()
    await flushPromises()
    expect(wrapper.find('[role="status"][aria-label]').exists()).toBe(false)
    expect(wrapper.find('[role="tree"]').exists()).toBe(true)
  })
})
