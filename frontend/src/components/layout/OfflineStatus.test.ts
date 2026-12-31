import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  sync: vi.fn(),
  discard: vi.fn(),
  recover: vi.fn(),
  summary: vi.fn(),
  LockedError: class extends Error {},
  KeyUnavailableError: class extends Error {},
}))

vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {},
  syncOfflineOperations: mocks.sync,
}))
vi.mock('@/pwa/offlineStore', () => ({
  OfflineVaultLockedError: mocks.LockedError,
  OfflineVaultKeyUnavailableError: mocks.KeyUnavailableError,
  discardConflict: mocks.discard,
  offlineQueueSummary: mocks.summary,
  recoverLockedOfflineVault: mocks.recover,
}))

import OfflineStatus from './OfflineStatus.vue'

describe('state of the offline synchronization', () => {
  beforeEach(() => {
    mocks.sync.mockReset().mockResolvedValue(undefined)
    mocks.discard.mockReset().mockResolvedValue(undefined)
    mocks.recover.mockReset().mockResolvedValue(undefined)
    mocks.summary.mockReset().mockResolvedValue({
      pending: 0,
      conflicts: 1,
      conflictIds: ['conflict-1'],
    })
  })

  it('reports the conflict and offers an explicit resolution', async () => {
    const wrapper = mount(OfflineStatus)
    await flushPromises()

    expect(wrapper.text()).toContain('1 conflict to resolve')
    expect(wrapper.text()).toContain('kept')
    await wrapper.get('button').trigger('click')
    expect(mocks.discard).toHaveBeenCalledWith('conflict-1')
  })

  it('announces a vault that belongs to another account or to an old key', async () => {
    mocks.summary.mockRejectedValue(new mocks.LockedError('other-key'))

    const wrapper = mount(OfflineStatus)
    await flushPromises()

    expect(wrapper.text()).toContain('offline cache is locked')
    expect(wrapper.text()).not.toContain('owner tab')
  })

  it('waits for the reconnection without offering to delete the vault when the key is missing', async () => {
    mocks.summary.mockRejectedValue(new mocks.KeyUnavailableError())

    const wrapper = mount(OfflineStatus)
    await flushPromises()

    expect(wrapper.text()).toContain('offline cache is unavailable until you reconnect')
    expect(wrapper.text()).not.toContain('offline cache is locked')
    expect(wrapper.findAll('button')).toHaveLength(0)
  })

  it('deletes the locked queue only after an explicit confirmation', async () => {
    mocks.summary.mockRejectedValue(new mocks.LockedError('tab-key'))
    mocks.recover.mockImplementation(async () => {
      mocks.summary.mockResolvedValue({
        pending: 0,
        conflicts: 0,
        conflictIds: [],
      })
    })
    const wrapper = mount(OfflineStatus)
    await flushPromises()

    await wrapper.get('button').trigger('click')
    expect(mocks.recover).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('The encrypted offline changes cannot be recovered')

    const confirm = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Discard the changes'))
    expect(confirm).toBeDefined()
    await confirm!.trigger('click')
    await flushPromises()

    expect(mocks.recover).toHaveBeenCalledOnce()
    expect(wrapper.text()).not.toContain('offline cache is locked')
  })
})
