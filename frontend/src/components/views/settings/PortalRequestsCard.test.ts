import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import PortalRequestsCard from './PortalRequestsCard.vue'

const request = {
  id: 'r1',
  itemId: 'i1',
  listName: 'Roadmap',
  title: 'Dark mode',
  description: 'Please add one',
  visitorLogin: 'octocat',
  contact: 'me@example.org',
  createdAt: '2027-01-01T00:00:00Z',
}

async function mountCard(queue = [request]) {
  vi.spyOn(api, 'portalRequestQueue').mockResolvedValue(queue)
  const wrapper = mount(PortalRequestsCard)
  await flushPromises()
  return wrapper
}

describe('PortalRequestsCard', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('says when nothing waits', async () => {
    const wrapper = await mountCard([])
    expect(wrapper.text()).toContain('No request waits for moderation')
  })

  it('shows the request with its author and contact, to the owner only', async () => {
    const wrapper = await mountCard()
    expect(wrapper.text()).toContain('Dark mode')
    expect(wrapper.text()).toContain('octocat on Roadmap')
    expect(wrapper.text()).toContain('me@example.org')
  })

  it('accepts a request and removes it from the queue', async () => {
    const accept = vi
      .spyOn(api, 'acceptPortalRequest')
      .mockResolvedValue({ id: 'r1', state: 'accepted' })
    const wrapper = await mountCard()
    await wrapper.get('[aria-label="Accept — Dark mode"]').trigger('click')
    await flushPromises()
    expect(accept).toHaveBeenCalledWith('r1')
    expect(wrapper.text()).toContain('No request waits for moderation')
  })

  it('rejects only with a reason', async () => {
    const reject = vi
      .spyOn(api, 'rejectPortalRequest')
      .mockResolvedValue({ id: 'r1', state: 'rejected' })
    const wrapper = await mountCard()
    await wrapper.get('[aria-label="Reject — Dark mode"]').trigger('click')
    expect(wrapper.get('[data-testid="moderation-confirm"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="moderation-text"]').setValue('Out of scope')
    await wrapper.get('[data-testid="moderation-confirm"]').trigger('click')
    await flushPromises()
    expect(reject).toHaveBeenCalledWith('r1', 'Out of scope')
    expect(wrapper.text()).toContain('No request waits for moderation')
  })

  it('merges into an existing item, and keeps the request when it fails', async () => {
    const merge = vi.spyOn(api, 'mergePortalRequest').mockRejectedValue(new Error('invalid'))
    const wrapper = await mountCard()
    await wrapper.get('[aria-label="Merge — Dark mode"]').trigger('click')
    await wrapper.get('[data-testid="moderation-text"]').setValue('GIR-12')
    await wrapper.get('[data-testid="moderation-confirm"]').trigger('click')
    await flushPromises()
    expect(merge).toHaveBeenCalledWith('r1', 'GIR-12')
    expect(wrapper.text()).toContain('The decision could not be saved')
    expect(wrapper.text()).toContain('Dark mode')
  })
})
