import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  route: { path: '/lists', query: {} as Record<string, string> },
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
// reka-ui menus render in a portal of the body, after one render cycle.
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
// Choices that open an input or a dialog are emitted once the menu is closed.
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
      space('home', 'Home', 1),
      space('dev', 'Dev Hello asso', 2),
    ])
    mocks.listOrganizationFolders.mockResolvedValue([
      folder('purchases', 'home', 'Purchases and quotes', 1),
      folder('finances', 'home', 'Finances', 2),
    ])
    mocks.listOrganizationLists.mockResolvedValue([
      list('a', 'Purchases', { spaceId: 'home', folderId: 'purchases', order: 1 }),
      list('d', 'Quotes', { spaceId: 'home', folderId: 'purchases', order: 2 }),
      list('c', 'Groceries', { spaceId: 'home', order: 1 }),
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

  it('shows open spaces and closed folders with the ARIA levels', async () => {
    await mountTree()
    expect(names()).toEqual([
      'Home',
      'Purchases and quotes',
      'Finances',
      'Groceries',
      'Dev Hello asso',
    ])
    expect(items().map((item) => item.attributes('aria-level'))).toEqual(['1', '2', '2', '2', '1'])
    expect(byName('Home').attributes('aria-expanded')).toBe('true')
    expect(byName('Purchases and quotes').attributes('aria-expanded')).toBe('false')
    expect(wrapper!.get('[role="tree"]').attributes('aria-label')).toBe('Spaces, folders and lists')
  })

  it('counts the lists of each space and folder', async () => {
    await mountTree()
    expect(wrapper!.get('[aria-label="3 lists"]').text()).toBe('3')
    expect(wrapper!.findAll('[aria-label="2 lists"]')).toHaveLength(1)
    // a folder without a list shows no counter; the full text stays in a tooltip
    expect(wrapper!.find('[aria-label="0 lists"]').exists()).toBe(false)
  })

  it('opens and closes a folder, and remembers the state', async () => {
    await mountTree()
    await byName('Purchases and quotes').trigger('click')
    expect(names()).toContain('Quotes')
    expect(JSON.parse(localStorage.getItem('girdra-navigation-tree')!)).toContain('purchases')
    await byName('Purchases and quotes').trigger('click')
    expect(names()).not.toContain('Quotes')
  })

  it('unfolds the ancestors of the open list and marks it as the current page', async () => {
    await mountTree({ listId: 'd' })
    expect(byName('Quotes').attributes('aria-current')).toBe('page')
    expect(byName('Purchases and quotes').attributes('aria-expanded')).toBe('true')
    expect(
      items()
        .find((item) => item.text() === 'Quotes')!
        .attributes('aria-level'),
    ).toBe('3')
  })

  it('opens a list on click', async () => {
    await mountTree()
    await byName('Groceries').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({
      name: 'list',
      params: { segments: ['home', 'c'] },
      query: {},
    })
  })

  it('opens the menus of spaces, folders and lists on a right click', async () => {
    await mountTree()
    const targets: Array<[string, string]> = [
      ['Home', 'Rename this space'],
      ['Purchases and quotes', 'Rename this folder'],
      ['Groceries', 'Rename this list'],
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

  it('notifies only when navigating, so that the mobile drawer does not close on each click', async () => {
    await mountTree()
    await byName('Purchases and quotes').trigger('click')
    await openMenu('Actions for the list Groceries')
    await menuItem('Move up').trigger('click')
    expect(wrapper!.emitted('navigate')).toBeUndefined()
    await byName('Groceries').trigger('click')
    expect(wrapper!.emitted('navigate')).toHaveLength(1)
    expect(wrapper!.find('a[href="/lists?listId=purchases"]').exists()).toBe(false)
  })

  it('creates a space from “New space” with a name, an icon and a color', async () => {
    mocks.createOrganizationSpace.mockResolvedValue(space('hello', 'Hello asso', 3))
    await mountTree()
    await openMenu('New space')
    expect($('[role="dialog"]').getAttribute('aria-label')).toBe('New space')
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

  it('does not submit an empty name', async () => {
    await mountTree()
    await openMenu('New space')
    await fill('input[maxlength="80"]', '   ')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    await submitDialog()
    expect(mocks.createOrganizationSpace).not.toHaveBeenCalled()
  })

  it('creates a folder in a space from the “+” menu', async () => {
    mocks.createOrganizationFolder.mockResolvedValue(folder('hello', 'dev', 'Sprints', 1))
    await mountTree()
    await openMenu('Add to Dev Hello asso')
    await menuItem('New folder').trigger('click')
    expect(document.body.textContent).toContain('In Dev Hello asso')
    await fill('input[maxlength="80"]', 'Sprints')
    await submitDialog()
    expect(mocks.createOrganizationFolder).toHaveBeenCalledWith(
      expect.objectContaining({ spaceId: 'dev', name: 'Sprints', order: 1 }),
    )
    expect(names()).toContain('Sprints')
  })

  it('creates a list in a folder then opens it', async () => {
    mocks.createOrganizationList.mockResolvedValue(
      list('n', 'Backlog', { spaceId: 'home', folderId: 'finances', order: 1 }),
    )
    await mountTree()
    await openMenu('New list in Finances')
    expect(document.body.textContent).toContain('In Home / Finances')
    await fill('input[maxlength="80"]', 'Backlog')
    await submitDialog()
    expect(mocks.createOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ spaceId: 'home', folderId: 'finances', name: 'Backlog' }),
    )
    expect(mocks.push).toHaveBeenCalledWith({
      name: 'list',
      params: { segments: ['home', 'finances', 'n'] },
      query: {},
    })
    expect(byName('Finances').attributes('aria-expanded')).toBe('true')
  })

  it('creates a list at the root of a space from the “+” menu', async () => {
    mocks.createOrganizationList.mockResolvedValue(list('r', 'Free', { spaceId: 'dev', order: 1 }))
    await mountTree()
    await openMenu('Add to Dev Hello asso')
    await menuItem('New list').trigger('click')
    await fill('input[maxlength="80"]', 'Free')
    await submitDialog()
    const body = mocks.createOrganizationList.mock.calls[0]![0]
    expect(body).toMatchObject({ spaceId: 'dev', name: 'Free' })
    expect('folderId' in body).toBe(false)
  })

  it('edits a space with its current values filled in', async () => {
    mocks.saveOrganizationSpace.mockResolvedValue(space('home', 'My home', 1, { version: 2 }))
    await mountTree()
    await openMenu('Actions for the space Home')
    await choose('Rename this space')
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Home')
    expect($<HTMLTextAreaElement>('textarea').value).toBe('desc')
    await fill('input[maxlength="80"]', 'My home')
    await submitDialog()
    expect(mocks.saveOrganizationSpace).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'home' }),
      expect.objectContaining({ name: 'My home', description: 'desc' }),
    )
    expect(names()).toContain('My home')
  })

  it('edits a folder and a list', async () => {
    mocks.saveOrganizationFolder.mockResolvedValue(folder('finances', 'home', 'Argent', 2))
    mocks.saveOrganizationList.mockResolvedValue(
      list('c', 'Groceries of the month', { spaceId: 'home', version: 2 }),
    )
    await mountTree()
    await openMenu('Actions for the folder Finances')
    await choose('Rename this folder')
    expect(document.body.querySelector('textarea')).toBeNull()
    await fill('input[maxlength="80"]', 'Argent')
    await submitDialog()
    expect(mocks.saveOrganizationFolder).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'finances' }),
      expect.objectContaining({ name: 'Argent' }),
    )

    await openMenu('Actions for the list Groceries')
    await choose('Rename this list')
    await fill('input[maxlength="80"]', 'Groceries of the month')
    await submitDialog()
    expect(mocks.saveOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'c' }),
      expect.objectContaining({ name: 'Groceries of the month' }),
    )
  })

  it('disables “Move up” at the top and “Move down” at the bottom', async () => {
    await mountTree()
    await openMenu('Actions for the space Home')
    expect(menuItem('Move up').attributes('data-disabled')).toBeDefined()
    expect(menuItem('Move down').attributes('data-disabled')).toBeUndefined()
  })

  it('moves a space up', async () => {
    await mountTree()
    await openMenu('Actions for the space Dev Hello asso')
    await menuItem('Move up').trigger('click')
    await flushPromises()
    expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('space', [
      { id: 'dev', version: 1, order: 1 },
      { id: 'home', version: 1, order: 2 },
    ])
    expect(names().indexOf('Dev Hello asso')).toBeLessThan(names().indexOf('Home'))
  })

  it('moves a list to another space', async () => {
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
    await openMenu('Actions for the list Groceries')
    await menuItem('Move to').trigger('click')
    expect(document.body.textContent).toContain('Home / Finances')
    expect(document.body.textContent).toContain('Current')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    $<HTMLInputElement>('input[name="move-destination"][value="dev"]').click()
    await wrapper!.vm.$nextTick()
    await submitDialog()
    expect(mocks.moveOrganizationList).toHaveBeenCalledWith(expect.objectContaining({ id: 'c' }), {
      spaceId: 'dev',
      order: 1,
    })
    expect(byName('Dev Hello asso').attributes('aria-expanded')).toBe('true')
    expect(names()).toContain('Groceries')
  })

  it('moves a list to a folder by drag and drop', async () => {
    mocks.moveOrganizationList.mockImplementation(
      (entity: OrganizationList, place: { spaceId: string; folderId?: string; order: number }) =>
        Promise.resolve({ ...entity, ...place, version: entity.version + 1 }),
    )
    await mountTree()
    await byName('Purchases and quotes').trigger('click')
    await byName('Purchases').trigger('dragstart')
    await byName('Finances').trigger('drop')
    await flushPromises()
    expect(mocks.moveOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a', version: 1 }),
      { spaceId: 'home', folderId: 'finances', order: 1 },
    )
  })

  describe('drag and drop: zones before / after / inside', () => {
    // jsdom has no layout: each row is 28 px high.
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

    it('places a space before or after another one depending on the half aimed at, with a 2 px line', async () => {
      await mountTree()
      await byName('Dev Hello asso').trigger('dragstart')
      expect((await over('Home', 3)).row.attributes('data-drop-over')).toBe('before')
      expect((await over('Home', 24)).row.attributes('data-drop-over')).toBe('after')
      await over('Home', 3)
      await dropOn('Home', 3)
      expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('space', [
        { id: 'dev', version: 1, order: 1 },
        { id: 'home', version: 1, order: 2 },
      ])
      expect(announcement()).toBe('“Dev Hello asso” placed before “Home”.')
      expect(wrapper!.find('[data-drop-over]').exists()).toBe(false)
    })

    it('moves nothing when the space is already at the place aimed at', async () => {
      await mountTree()
      await byName('Dev Hello asso').trigger('dragstart')
      await dropOn('Home', 24) // after Home: it is already there
      expect(mocks.reorderOrganizationHierarchy).not.toHaveBeenCalled()
    })

    it('places “after”: Home goes after Dev Hello asso', async () => {
      await mountTree()
      await byName('Home').trigger('dragstart')
      await dropOn('Dev Hello asso', 24)
      expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('space', [
        { id: 'dev', version: 1, order: 1 },
        { id: 'home', version: 1, order: 2 },
      ])
    })

    it('puts a list in a folder on the whole height of the row and announces it', async () => {
      mocks.moveOrganizationList.mockImplementation(
        (entity: OrganizationList, place: { spaceId: string; folderId?: string; order: number }) =>
          Promise.resolve({ ...entity, ...place, version: entity.version + 1 }),
      )
      await mountTree()
      await byName('Groceries').trigger('dragstart')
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
      expect(announcement()).toBe('List “Groceries” moved to the folder “Finances”.')
    })

    it('refuses a drop outside the hierarchy: no highlight and no possible drop', async () => {
      await mountTree()
      await byName('Finances').trigger('dragstart')
      const refused = await over('Groceries', 10)
      expect(refused.accepted).toBe(false)
      expect(refused.row.attributes('data-drop-over')).toBeUndefined()
      await dropOn('Groceries', 10)
      expect(mocks.reorderOrganizationHierarchy).not.toHaveBeenCalled()
      expect(mocks.moveOrganizationList).not.toHaveBeenCalled()
    })

    it('places a list before or after its neighbour in the folder', async () => {
      await mountTree()
      await byName('Purchases and quotes').trigger('click')
      await byName('Purchases').trigger('dragstart')
      await dropOn('Quotes', 3) // before Quotes: Purchases is already there
      expect(mocks.reorderOrganizationHierarchy).not.toHaveBeenCalled()
      await byName('Purchases').trigger('dragstart')
      await dropOn('Quotes', 24)
      expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('list', [
        { id: 'd', version: 1, order: 1 },
        { id: 'a', version: 1, order: 2 },
      ])
      expect(announcement()).toBe('“Purchases” placed after “Quotes”.')
    })
  })

  it('archives a space that is not empty without archiving its descendants', async () => {
    mocks.archiveOrganizationSpace.mockResolvedValue({
      id: 'home',
      name: 'Home',
      archivedAt: '2026-01-01T00:00:00Z',
      version: 2,
    })
    await mountTree()
    await openMenu('Actions for the space Home')
    await menuItem('Archive this space').trigger('click')
    const text = document.body.textContent ?? ''
    expect(text).toContain('The items inside stay active')
    await [...document.body.querySelectorAll('button')]
      .find((button) => button.textContent === 'Archive')!
      .click()
    await flushPromises()
    expect(mocks.archiveOrganizationSpace).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'home' }),
    )
    expect(names()).not.toContain('Home')
    expect(names()).not.toContain('Purchases and quotes')
    expect(names()).not.toContain('Groceries')
  })

  it('archives an empty space after a confirmation', async () => {
    mocks.archiveOrganizationSpace.mockResolvedValue({
      id: 'dev',
      name: 'Dev Hello asso',
      archivedAt: '2026-01-01T00:00:00Z',
      version: 2,
    })
    await mountTree()
    await openMenu('Actions for the space Dev Hello asso')
    await menuItem('Archive this space').trigger('click')
    expect(document.body.textContent).toContain('The items inside stay active')
    const confirm = [...document.body.querySelectorAll('button')].find(
      (button) => button.textContent === 'Archive',
    )!
    confirm.click()
    await flushPromises()
    expect(mocks.archiveOrganizationSpace).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'dev' }),
    )
    expect(names()).not.toContain('Dev Hello asso')
  })

  it('archiving the open list goes back to the page of the lists', async () => {
    mocks.archiveOrganizationList.mockResolvedValue({})
    await mountTree({ listId: 'c' })
    await openMenu('Actions for the list Groceries')
    await menuItem('Archive this list').trigger('click')
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent === 'Archive')!
      .click()
    await flushPromises()
    expect(mocks.push).toHaveBeenCalledWith({ path: '/lists' })
  })

  it('reloads the tree when a write meets a version conflict', async () => {
    const { ApiError } = await import('@/lib/api')
    mocks.saveOrganizationSpace.mockRejectedValue(new ApiError('conflit', 409))
    await mountTree()
    mocks.listOrganizationSpaces.mockResolvedValue([
      space('home', 'Renamed elsewhere', 1, { version: 4 }),
    ])
    await openMenu('Actions for the space Home')
    await choose('Rename this space')
    await fill('input[maxlength="80"]', 'Local')
    await submitDialog()
    expect(wrapper!.text()).toContain('changed elsewhere')
    expect(names()).toContain('Renamed elsewhere')
    expect($('[role="dialog"]')).not.toBeNull()
  })

  it('moves with the keyboard: arrows, Home, End, right and left', async () => {
    await mountTree()
    const press = async (key: string, target = document.activeElement as HTMLElement) => {
      target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
      await wrapper!.vm.$nextTick()
    }
    ;(byName('Home').element as HTMLElement).focus()
    await press('ArrowDown')
    expect(document.activeElement?.textContent).toContain('Purchases and quotes')
    await press('End')
    expect(document.activeElement?.textContent).toContain('Dev Hello asso')
    await press('Home')
    expect(document.activeElement?.textContent).toContain('Home')
    await press('ArrowDown')
    await press('ArrowRight')
    expect(byName('Purchases and quotes').attributes('aria-expanded')).toBe('true')
    await press('ArrowRight')
    expect(document.activeElement?.textContent).toContain('Purchases')
    await press('ArrowLeft')
    expect(document.activeElement?.textContent).toContain('Purchases and quotes')
    await press('ArrowLeft')
    expect(byName('Purchases and quotes').attributes('aria-expanded')).toBe('false')
    await press('ArrowLeft')
    expect(document.activeElement?.textContent).toContain('Home')
  })

  it('handles the favorites of a list', async () => {
    await mountTree()
    await openMenu('Add Groceries to favorites')
    expect(wrapper!.find('button[aria-label="Remove Groceries from favorites"]').exists()).toBe(
      true,
    )
    expect(wrapper!.text()).toContain('Favorites')
  })

  it('puts the lists without a space in “Other lists” without management actions', async () => {
    mocks.listOrganizationLists.mockResolvedValue([list('x', 'Orphan')])
    await mountTree()
    expect(names()).toContain('Other lists')
    expect(wrapper!.find('button[aria-label="Actions for the space Other lists"]').exists()).toBe(
      false,
    )
  })

  it('keeps the destinations in the tree without repeating the business block', async () => {
    await mountTree()
    expect(wrapper!.find('[data-node="purchases"]').exists()).toBe(true)
    expect(wrapper!.text()).not.toContain('Business screens')
  })

  it('shows an announced skeleton until the tree is loaded', async () => {
    mocks.route.query = {}
    const workspace = useWorkspace()
    workspace.loaded.value = false
    wrapper = mount(WorkspaceTree, {
      attachTo: document.body,
      global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } },
    })
    expect(wrapper.get('[role="status"]').attributes('aria-label')).toBe('Loading the navigation')
    expect(wrapper.find('[role="tree"]').exists()).toBe(false)
    await workspace.load()
    await flushPromises()
    expect(wrapper.find('[role="status"][aria-label]').exists()).toBe(false)
    expect(wrapper.find('[role="tree"]').exists()).toBe(true)
  })
})
