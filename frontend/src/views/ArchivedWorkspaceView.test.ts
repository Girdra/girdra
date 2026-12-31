import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ArchivedWorkspaceView from './ArchivedWorkspaceView.vue'

const mocks = vi.hoisted(() => ({
  listOrganizationLists: vi.fn(),
  listArchivedOrganizationLists: vi.fn(),
  listOrganizationItems: vi.fn(),
  listOrganizationFolders: vi.fn(),
  listOrganizationSpaces: vi.fn(),
  restoreOrganizationItem: vi.fn(),
  restoreOrganizationList: vi.fn(),
  restoreOrganizationFolder: vi.fn(),
  restoreOrganizationSpace: vi.fn(),
  success: vi.fn(),
  error: vi.fn(),
}))

vi.mock('@/lib/api', () => ({ api: mocks }))
vi.mock('@/composables/useToast', () => ({ useToast: () => mocks }))

describe('ArchivedWorkspaceView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.listOrganizationLists.mockResolvedValue([{ id: 'l', name: 'Maison', version: 1 }])
    mocks.listArchivedOrganizationLists.mockResolvedValue([])
    mocks.listOrganizationItems.mockResolvedValue([{ id: 'i', title: 'Tâche', version: 4 }])
    mocks.restoreOrganizationItem.mockResolvedValue({})
  })

  it('ne rend pas de second repère main dans celui de la coque', () => {
    expect(mount(ArchivedWorkspaceView).find('main').exists()).toBe(false)
  })

  it('charge les éléments archivés et restaure avec leur version observée', async () => {
    const wrapper = mount(ArchivedWorkspaceView)
    await flushPromises()
    expect(mocks.listOrganizationItems).toHaveBeenCalledWith('l', true)
    expect(wrapper.text()).toContain('Tâche')
    await wrapper.get('button[aria-label="Restaurer Tâche"]').trigger('click')
    await flushPromises()
    expect(mocks.restoreOrganizationItem).toHaveBeenCalledWith({
      id: 'i',
      title: 'Tâche',
      version: 4,
    })
    expect(mocks.success).toHaveBeenCalledWith('Élément restauré.')
  })

  it('affiche un message explicite en cas de conflit à la restauration', async () => {
    mocks.restoreOrganizationItem.mockRejectedValueOnce(new Error('Version obsolète'))
    const wrapper = mount(ArchivedWorkspaceView)
    await flushPromises()
    await wrapper.get('button[aria-label="Restaurer Tâche"]').trigger('click')
    await flushPromises()
    expect(mocks.error).toHaveBeenCalledWith('Version obsolète')
  })
})
