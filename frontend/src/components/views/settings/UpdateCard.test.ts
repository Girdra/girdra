import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import type { UpdateStatus } from '@/types/api'
import UpdateCard from './UpdateCard.vue'

const base: UpdateStatus = {
  enabled: true,
  current: '0.5.0+abc123',
  latest: 'v0.6.0',
  releaseUrl: 'https://example.test/release',
  updateAvailable: true,
  checkFailed: false,
  agentConfigured: true,
}

async function mountCard(status: UpdateStatus) {
  vi.spyOn(api, 'updateStatus').mockResolvedValue(status)
  const wrapper = mount(UpdateCard)
  await flushPromises()
  return wrapper
}

describe('UpdateCard', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('stays hidden while the feature is off', async () => {
    const wrapper = await mountCard({ ...base, enabled: false })
    expect(wrapper.find('[data-testid="update-card"]').exists()).toBe(false)
  })

  it('shows the running and the expected version', async () => {
    const wrapper = await mountCard(base)
    expect(wrapper.get('[data-testid="update-current"]').text()).toBe('0.5.0+abc123')
    expect(wrapper.get('[data-testid="update-expected"]').text()).toBe('v0.6.0')
    expect(wrapper.get('button').text()).toBe('Deploy v0.6.0')
  })

  it('requests the deployment after a confirmation', async () => {
    const request = vi.spyOn(api, 'requestUpdate').mockResolvedValue({
      ...base,
      request: {
        version: 'v0.6.0',
        status: 'requested',
        message: '',
        requestedBy: 'owner@example.test',
        requestedAt: '2027-01-01T10:00:00Z',
        updatedAt: '2027-01-01T10:00:00Z',
      },
    })
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true)
    const wrapper = await mountCard(base)

    await wrapper.get('button').trigger('click')
    expect(request).not.toHaveBeenCalled()

    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(confirm).toHaveBeenCalledTimes(2)
    expect(request).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="update-request"]').text()).toContain(
      'Deployment of v0.6.0 requested',
    )
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('explains that an agent is missing and blocks the button', async () => {
    const wrapper = await mountCard({ ...base, agentConfigured: false })
    expect(wrapper.text()).toContain('UPDATES_AGENT_TOKEN')
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()
  })

  it('says when the server is up to date', async () => {
    const wrapper = await mountCard({
      ...base,
      current: '0.6.0+abc',
      updateAvailable: false,
    })
    expect(wrapper.text()).toContain('latest release')
    expect(wrapper.find('button').exists()).toBe(false)
  })
})
