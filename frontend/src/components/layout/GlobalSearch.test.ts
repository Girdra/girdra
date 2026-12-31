import { flushPromises, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { afterEach, describe, expect, it, vi } from 'vitest'
import GlobalSearch from './GlobalSearch.vue'
import { api } from '@/lib/api'

vi.mock('@/lib/api', () => ({
  api: { globalSearchItems: vi.fn() },
}))

describe('GlobalSearch', () => {
  afterEach(() => {
    vi.useRealTimers()
    vi.clearAllMocks()
  })

  it('uses server results and highlights a match without accents', async () => {
    vi.useFakeTimers()
    vi.mocked(api.globalSearchItems).mockResolvedValue([
      {
        item: {
          id: 'item-1',
          listId: 'list-1',
          type: 'task',
          title: 'Café à acheter',
          description: '',
          status: 'À faire',
          order: 0,
          version: 1,
        },
        excerpt: 'Préparer le café',
        highlight: 'café',
      },
    ])
    const wrapper = mount(GlobalSearch, {
      props: { items: [], lists: [], folders: [], spaces: [] },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    await wrapper.get('#global-search').setValue('cafe')
    await vi.advanceTimersByTimeAsync(180)
    await flushPromises()

    expect(api.globalSearchItems).toHaveBeenCalledWith({
      q: 'cafe',
      listId: undefined,
      type: undefined,
      status: undefined,
      includeArchived: false,
    })
    expect(wrapper.text()).toContain('Café à acheter')
    expect(wrapper.find('mark').text()).toBe('café')
  })

  it('sends the selected filters to the server', async () => {
    vi.useFakeTimers()
    vi.mocked(api.globalSearchItems).mockResolvedValue([])
    const wrapper = mount(GlobalSearch, {
      props: {
        items: [],
        folders: [],
        spaces: [],
        lists: [
          {
            id: 'list-1',
            name: 'Courses',
            statuses: [{ id: 'todo', name: 'À faire', group: 'active' }],
          },
        ],
      },
    })
    await wrapper.get('#global-search').setValue('pain')
    await chooseField(wrapper, 'Liste', 'list-1')
    await wrapper.get('[data-testid="global-search-type"]').setValue('task')
    await chooseField(wrapper, 'Statut', 'À faire')
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await vi.advanceTimersByTimeAsync(180)
    await flushPromises()

    expect(api.globalSearchItems).toHaveBeenLastCalledWith({
      q: 'pain',
      listId: 'list-1',
      type: 'task',
      status: 'À faire',
      includeArchived: true,
    })
  })

  it('conserve les résultats de navigation', async () => {
    vi.useFakeTimers()
    vi.mocked(api.globalSearchItems).mockResolvedValue([])
    const wrapper = mount(GlobalSearch, {
      props: {
        lists: [],
        folders: [],
        spaces: [],
        items: [{ label: 'Paramètres', description: 'Configuration', to: '/parametres' }],
      },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    await wrapper.get('#global-search').setValue('param')
    await vi.advanceTimersByTimeAsync(180)
    await flushPromises()

    expect(wrapper.text()).toContain('Paramètres')
    expect(wrapper.text()).toContain('Navigation')
  })

  it('retrouve un dossier archivé et ouvre une liste active même si son espace est archivé', async () => {
    vi.useFakeTimers()
    vi.mocked(api.globalSearchItems).mockResolvedValue([])
    const wrapper = mount(GlobalSearch, {
      props: {
        items: [],
        lists: [{ id: 'list-1', name: 'Courses', folderId: 'folder-1', statuses: [] }],
        folders: [
          {
            id: 'folder-1',
            spaceId: 'space-1',
            name: 'Archives cuisine',
            icon: '',
            color: '',
            order: 1,
            version: 2,
            archivedAt: '2026-01-01T00:00:00Z',
          },
        ],
        spaces: [
          {
            id: 'space-1',
            ownerId: 'owner',
            name: 'Maison',
            description: '',
            icon: '',
            color: '',
            order: 1,
            version: 2,
            archivedAt: '2026-01-01T00:00:00Z',
          },
        ],
      },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    await wrapper.get('#global-search').setValue('archives cuisine')
    await vi.advanceTimersByTimeAsync(180)
    await flushPromises()

    expect(wrapper.text()).toContain('Archives cuisine')
    expect(wrapper.text()).toContain('Maison · Dossier')
    expect(wrapper.find('a').attributes('to')).toBe('/listes?listId=list-1')
  })
})
