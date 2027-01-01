import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import PortalVisitorsCard from './PortalVisitorsCard.vue'

const visitor = {
  id: 'v1',
  login: 'octocat',
  avatarUrl: 'https://avatars.githubusercontent.com/u/42?v=4',
  blocked: false,
  createdAt: '2027-01-01T10:00:00Z',
  lastSeenAt: '2027-01-02T10:00:00Z',
}

describe('PortalVisitorsCard', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('says when nobody signed in', async () => {
    vi.spyOn(api, 'portalVisitors').mockResolvedValue([])
    const wrapper = mount(PortalVisitorsCard)
    await flushPromises()
    expect(wrapper.text()).toContain('Nobody has signed in yet.')
  })

  it('blocks and unblocks a visitor', async () => {
    vi.spyOn(api, 'portalVisitors').mockResolvedValue([visitor])
    const block = vi
      .spyOn(api, 'blockPortalVisitor')
      .mockResolvedValueOnce({ ...visitor, blocked: true })
      .mockResolvedValueOnce(visitor)
    const wrapper = mount(PortalVisitorsCard)
    await flushPromises()
    expect(wrapper.text()).toContain('octocat')
    expect(wrapper.text()).toContain('Last seen 2027-01-02')

    await wrapper.get('button[aria-label="Block octocat"]').trigger('click')
    await flushPromises()
    expect(block).toHaveBeenLastCalledWith('v1', true)
    expect(wrapper.text()).toContain('Blocked')

    await wrapper.get('button[aria-label="Unblock octocat"]').trigger('click')
    await flushPromises()
    expect(block).toHaveBeenLastCalledWith('v1', false)
    expect(wrapper.text()).not.toContain('· Blocked')
  })

  it('shows an error when the change fails', async () => {
    vi.spyOn(api, 'portalVisitors').mockResolvedValue([visitor])
    vi.spyOn(api, 'blockPortalVisitor').mockRejectedValue(new Error('no'))
    const wrapper = mount(PortalVisitorsCard)
    await flushPromises()
    await wrapper.get('button[aria-label="Block octocat"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('The visitor cannot be changed.')
  })
})
