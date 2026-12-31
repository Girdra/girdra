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
    mocks.listOrganizationLists.mockResolvedValue([{ id: 'l', name: 'Home', version: 1 }])
    mocks.listArchivedOrganizationLists.mockResolvedValue([])
    mocks.listOrganizationItems.mockResolvedValue([{ id: 'i', title: 'Task', version: 4 }])
    mocks.restoreOrganizationItem.mockResolvedValue({})
  })

  it('renders no second main landmark inside the one of the shell', () => {
    expect(mount(ArchivedWorkspaceView).find('main').exists()).toBe(false)
  })

  it('loads the archived items and restores with the version it saw', async () => {
    const wrapper = mount(ArchivedWorkspaceView)
    await flushPromises()
    expect(mocks.listOrganizationItems).toHaveBeenCalledWith('l', true)
    expect(wrapper.text()).toContain('Task')
    expect(wrapper.text()).not.toContain('Version')
    await wrapper.get('button[aria-label="Restore Task"]').trigger('click')
    await flushPromises()
    expect(mocks.restoreOrganizationItem).toHaveBeenCalledWith({
      id: 'i',
      title: 'Task',
      version: 4,
    })
    expect(mocks.success).toHaveBeenCalledWith('Item restored.')
  })

  it('shows an explicit message for a conflict during the restoration', async () => {
    mocks.restoreOrganizationItem.mockRejectedValueOnce(new Error('Outdated version'))
    const wrapper = mount(ArchivedWorkspaceView)
    await flushPromises()
    await wrapper.get('button[aria-label="Restore Task"]').trigger('click')
    await flushPromises()
    expect(mocks.error).toHaveBeenCalledWith('Outdated version')
  })
})
