import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import PortalView from './PortalView.vue'

const list = {
  id: 'l1',
  name: 'Roadmap',
  statuses: [
    { id: 'todo', name: 'Planned' },
    { id: 'done', name: 'Shipped' },
  ],
  types: [],
  acceptsRequests: false,
}
const item = (id: string, title: string, status: string) => ({
  id,
  publicId: id,
  listId: 'l1',
  type: 'Feature',
  title,
  status: { id: status, name: status },
  fields: [],
  createdAt: '2027-01-01T00:00:00Z',
  updatedAt: '2027-01-01T00:00:00Z',
})

const page = (items: ReturnType<typeof item>[], total = items.length, nextCursor = '') => ({
  items,
  total,
  nextCursor,
})

describe('PortalView', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    localStorage.clear()
    window.history.replaceState(null, '', '/portal')
  })

  it('says when nothing is published', async () => {
    vi.spyOn(api, 'publicLists').mockResolvedValue([])
    const wrapper = mount(PortalView)
    await flushPromises()
    expect(wrapper.text()).toContain('Nothing is published yet.')
  })

  it('lists the published items, filters by status and opens one', async () => {
    vi.spyOn(api, 'publicLists').mockResolvedValue([list])
    const items = vi
      .spyOn(api, 'publicItems')
      .mockImplementation(async (_list, status = '') =>
        status === 'done'
          ? page([item('i2', 'Export', 'done')])
          : page([item('i1', 'Dark mode', 'todo')]),
      )
    const wrapper = mount(PortalView)
    await flushPromises()
    expect(wrapper.text()).toContain('Dark mode')

    const shipped = wrapper.findAll('button').find((button) => button.text() === 'Shipped')!
    await shipped.trigger('click')
    await flushPromises()
    expect(items).toHaveBeenLastCalledWith('l1', 'done')
    expect(wrapper.text()).toContain('Export')
    expect(wrapper.text()).not.toContain('Dark mode')

    await wrapper.findAll('li button')[0]!.trigger('click')
    expect(wrapper.get('[data-testid="portal-item"]').text()).toContain('Export')
  })

  it('remembers the status filter after a reload, in the address and in the browser', async () => {
    vi.spyOn(api, 'publicLists').mockResolvedValue([list])
    const items = vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
    const first = mount(PortalView)
    await flushPromises()
    await first
      .findAll('button')
      .find((button) => button.text() === 'Shipped')!
      .trigger('click')
    await flushPromises()
    expect(window.location.search).toBe('?list=l1&status=done')
    first.unmount()

    window.history.replaceState(null, '', '/portal')
    mount(PortalView)
    await flushPromises()
    expect(items).toHaveBeenLastCalledWith('l1', 'done')
  })

  it('ignores a remembered list that is no longer published', async () => {
    window.history.replaceState(null, '', '/portal?list=gone&status=done')
    vi.spyOn(api, 'publicLists').mockResolvedValue([list])
    const items = vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
    mount(PortalView)
    await flushPromises()
    expect(items).toHaveBeenLastCalledWith('l1', '')
  })

  it('loads the next page of a long list on demand', async () => {
    vi.spyOn(api, 'publicLists').mockResolvedValue([list])
    const items = vi
      .spyOn(api, 'publicItems')
      .mockImplementation(async (_list, _status = '', cursor = '') =>
        cursor
          ? page([item('i2', 'Export', 'todo')], 2)
          : page([item('i1', 'Dark mode', 'todo')], 2, '1'),
      )
    const wrapper = mount(PortalView)
    await flushPromises()
    expect(wrapper.get('[data-testid="portal-paging"]').text()).toContain('1 of 2 items')

    await wrapper.get('[data-testid="portal-paging"] button').trigger('click')
    await flushPromises()
    expect(items).toHaveBeenLastCalledWith('l1', '', '1')
    expect(wrapper.text()).toContain('Dark mode')
    expect(wrapper.text()).toContain('Export')
    expect(wrapper.find('[data-testid="portal-paging"]').exists()).toBe(false)
  })

  describe('requests', () => {
    const signedIn = {
      signInAvailable: true,
      visitor: {
        id: 'v1',
        login: 'octocat',
        avatarUrl: 'https://avatars.githubusercontent.com/u/42',
      },
    }
    const open = { ...list, acceptsRequests: true }

    it('offers nothing on a list that does not accept requests', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([list])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
      vi.spyOn(api, 'portalSession').mockResolvedValue(signedIn)
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.find('[data-testid="portal-requests"]').exists()).toBe(false)
    })

    it('asks an anonymous visitor to sign in', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([open])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
      vi.spyOn(api, 'portalSession').mockResolvedValue({ signInAvailable: true, visitor: null })
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.get('[data-testid="portal-requests"]').text()).toContain('Sign in with GitHub')
      expect(wrapper.find('[data-testid="portal-request-open"]').exists()).toBe(false)
    })

    it('sends a request, shows that it waits, and lists the requests of the visitor', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([open])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
      vi.spyOn(api, 'portalSession').mockResolvedValue(signedIn)
      const mine = vi.spyOn(api, 'myPortalRequests').mockResolvedValue([])
      const send = vi.spyOn(api, 'submitPortalRequest').mockResolvedValue({
        id: 'r1',
        title: 'Dark mode',
        state: 'pending',
        createdAt: '2027-01-01T00:00:00Z',
      })
      const wrapper = mount(PortalView)
      await flushPromises()

      await wrapper.get('[data-testid="portal-request-open"]').trigger('click')
      await wrapper.get('[data-testid="portal-request-title"]').setValue('Dark mode')
      mine.mockResolvedValue([
        { id: 'r1', title: 'Dark mode', state: 'pending', createdAt: '2027-01-01T00:00:00Z' },
      ])
      await wrapper.get('[data-testid="portal-request-form"]').trigger('submit')
      await flushPromises()

      expect(send).toHaveBeenCalledWith('l1', {
        title: 'Dark mode',
        description: '',
        contact: '',
        website: '',
      })
      expect(wrapper.text()).toContain('Your request waits for moderation')
      expect(wrapper.get('[data-testid="portal-my-requests"]').text()).toContain(
        'Waiting for moderation',
      )
      expect(wrapper.find('[data-testid="portal-request-form"]').exists()).toBe(false)
    })

    it('says when the request could not be sent', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([open])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
      vi.spyOn(api, 'portalSession').mockResolvedValue(signedIn)
      vi.spyOn(api, 'myPortalRequests').mockResolvedValue([])
      vi.spyOn(api, 'submitPortalRequest').mockRejectedValue(new Error('429'))
      const wrapper = mount(PortalView)
      await flushPromises()
      await wrapper.get('[data-testid="portal-request-open"]').trigger('click')
      await wrapper.get('[data-testid="portal-request-title"]').setValue('Idea')
      await wrapper.get('[data-testid="portal-request-form"]').trigger('submit')
      await flushPromises()
      expect(wrapper.text()).toContain('could not be sent')
    })
  })

  it('shows an error when the portal cannot be read', async () => {
    vi.spyOn(api, 'publicLists').mockRejectedValue(new Error('down'))
    const wrapper = mount(PortalView)
    await flushPromises()
    expect(wrapper.text()).toContain('The portal cannot be read')
  })
  describe('visitor identity', () => {
    const anonymous = { signInAvailable: true, visitor: null }
    const signedIn = {
      signInAvailable: true,
      visitor: {
        id: 'v1',
        login: 'octocat',
        avatarUrl: 'https://avatars.githubusercontent.com/u/42',
      },
    }

    it('offers the GitHub sign-in to an anonymous visitor, and only when it is available', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([])
      const session = vi.spyOn(api, 'portalSession').mockResolvedValue(anonymous)
      let wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.get('[data-testid="portal-sign-in"]').attributes('href')).toContain(
        '/api/public/v1/auth/github/login?returnTo=',
      )

      session.mockResolvedValue({ signInAvailable: false, visitor: null })
      wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.find('[data-testid="portal-sign-in"]').exists()).toBe(false)
    })

    it('shows who is signed in and signs out', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([])
      vi.spyOn(api, 'portalSession').mockResolvedValue(signedIn)
      const signOut = vi.spyOn(api, 'portalSignOut').mockResolvedValue(undefined)
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.get('[data-testid="portal-visitor"]').text()).toContain('Signed in as octocat')

      await wrapper.get('[data-testid="portal-visitor"] button').trigger('click')
      await flushPromises()
      expect(signOut).toHaveBeenCalled()
      expect(wrapper.find('[data-testid="portal-visitor"]').exists()).toBe(false)
    })

    it('reads without a session when the identity cannot be loaded', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([list])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([item('i1', 'Dark mode', 'todo')]))
      vi.spyOn(api, 'portalSession').mockRejectedValue(new Error('down'))
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.text()).toContain('Dark mode')
    })

    it('explains a refused sign-in and cleans the address', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([])
      vi.spyOn(api, 'portalSession').mockResolvedValue(anonymous)
      window.history.replaceState(null, '', '/portal?signin=blocked')
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.text()).toContain('This account cannot sign in to the portal.')
      expect(window.location.search).toBe('')
    })
  })
})
