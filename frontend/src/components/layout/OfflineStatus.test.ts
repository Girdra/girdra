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

describe('état de synchronisation hors ligne', () => {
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

  it('signale le conflit et propose une résolution explicite', async () => {
    const wrapper = mount(OfflineStatus)
    await flushPromises()

    expect(wrapper.text()).toContain('1 conflit à résoudre')
    expect(wrapper.text()).toContain('conservés')
    await wrapper.get('button').trigger('click')
    expect(mocks.discard).toHaveBeenCalledWith('conflict-1')
  })

  it('annonce un coffre appartenant à un autre compte ou à une ancienne clé', async () => {
    mocks.summary.mockRejectedValue(new mocks.LockedError('other-key'))

    const wrapper = mount(OfflineStatus)
    await flushPromises()

    expect(wrapper.text()).toContain('Cache hors ligne verrouillé')
    expect(wrapper.text()).not.toContain('onglet propriétaire')
  })

  it('attend la reconnexion sans proposer de supprimer le coffre quand la clé manque', async () => {
    mocks.summary.mockRejectedValue(new mocks.KeyUnavailableError())

    const wrapper = mount(OfflineStatus)
    await flushPromises()

    expect(wrapper.text()).toContain('Cache hors ligne indisponible jusqu’à la reconnexion')
    expect(wrapper.text()).not.toContain('Cache hors ligne verrouillé')
    expect(wrapper.findAll('button')).toHaveLength(0)
  })

  it('ne supprime la file verrouillée qu’après confirmation explicite', async () => {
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
    expect(wrapper.text()).toContain('Les opérations hors ligne chiffrées sont irrécupérables')

    const confirm = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Abandonner la file'))
    expect(confirm).toBeDefined()
    await confirm!.trigger('click')
    await flushPromises()

    expect(mocks.recover).toHaveBeenCalledOnce()
    expect(wrapper.text()).not.toContain('Cache hors ligne verrouillé')
  })
})
