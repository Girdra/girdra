import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import type { PortalSession, PublicView } from '@/types/api'
import PortalView from './PortalView.vue'

const turnstile = vi.hoisted(() => ({
  render: vi.fn(),
  reset: vi.fn(),
  remove: vi.fn(),
  load: vi.fn(),
}))
vi.mock('@/lib/turnstile', () => ({ loadTurnstile: turnstile.load }))

const list = {
  id: 'l1',
  name: 'Roadmap',
  statuses: [
    { id: 'todo', name: 'Planned' },
    { id: 'done', name: 'Shipped' },
  ],
  types: [],
  acceptsRequests: false,
  acceptsComments: false,
  views: [] as PublicView[],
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
  votes: 0,
  voted: false,
})

const page = (items: ReturnType<typeof item>[], total = items.length, nextCursor = '') => ({
  items,
  total,
  nextCursor,
})

describe('PortalView', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.spyOn(api, 'publicComments').mockResolvedValue([])
    vi.spyOn(api, 'portalReactions').mockResolvedValue({ allowed: ['👍', '🎉'], reactions: [] })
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

  it('opens on the active statuses of a list that also has finished ones', async () => {
    const grouped = {
      ...list,
      statuses: [
        { id: 'todo', name: 'Planned', group: 'active' },
        { id: 'done', name: 'Shipped', group: 'done' },
      ],
    }
    vi.spyOn(api, 'publicLists').mockResolvedValue([grouped])
    const items = vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
    const wrapper = mount(PortalView)
    await flushPromises()
    expect(items).toHaveBeenLastCalledWith('l1', '@active')
    expect(wrapper.get('[data-testid="portal-active"]').attributes('aria-pressed')).toBe('true')

    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'All')!
      .trigger('click')
    await flushPromises()
    expect(items).toHaveBeenLastCalledWith('l1', '')
    expect(window.location.search).toBe('?list=l1&status=all')
    wrapper.unmount()

    // An explicit « all » is remembered, not replaced by the default.
    window.history.replaceState(null, '', '/portal')
    mount(PortalView)
    await flushPromises()
    expect(items).toHaveBeenLastCalledWith('l1', '')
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

  describe('anti-spam challenge', () => {
    const challenged = {
      signInAvailable: true,
      visitor: { id: 'v1', login: 'octocat', avatarUrl: '' },
      turnstileSiteKey: 'site-key',
    }

    async function openForm(session: PortalSession) {
      vi.spyOn(api, 'publicLists').mockResolvedValue([{ ...list, acceptsRequests: true }])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
      vi.spyOn(api, 'portalSession').mockResolvedValue(session)
      vi.spyOn(api, 'myPortalRequests').mockResolvedValue([])
      const wrapper = mount(PortalView)
      await flushPromises()
      await wrapper.get('[data-testid="portal-request-open"]').trigger('click')
      await flushPromises()
      return wrapper
    }

    beforeEach(() => {
      turnstile.render.mockReset().mockReturnValue('widget-1')
      turnstile.reset.mockReset()
      turnstile.remove.mockReset()
      turnstile.load.mockReset().mockResolvedValue({
        render: turnstile.render,
        reset: turnstile.reset,
        remove: turnstile.remove,
      })
    })

    it('shows no challenge when the portal has no site key', async () => {
      const wrapper = await openForm({ signInAvailable: true, visitor: challenged.visitor })
      expect(wrapper.find('[data-testid="portal-request-challenge"]').exists()).toBe(false)
      expect(turnstile.load).not.toHaveBeenCalled()
    })

    it('waits for the answer of the challenge and sends it with the request', async () => {
      const send = vi.spyOn(api, 'submitPortalRequest').mockResolvedValue({
        id: 'r1',
        title: 'Dark mode',
        state: 'pending',
        createdAt: '2027-01-01T00:00:00Z',
      })
      const wrapper = await openForm(challenged)
      expect(turnstile.render).toHaveBeenCalledWith(
        expect.anything(),
        expect.objectContaining({ sitekey: 'site-key' }),
      )
      await wrapper.get('[data-testid="portal-request-title"]').setValue('Dark mode')
      expect(
        wrapper.get('[data-testid="portal-request-send"]').attributes('disabled'),
      ).toBeDefined()

      turnstile.render.mock.calls[0]![1].callback('solved-token')
      await flushPromises()
      expect(
        wrapper.get('[data-testid="portal-request-send"]').attributes('disabled'),
      ).toBeUndefined()
      await wrapper.get('[data-testid="portal-request-form"]').trigger('submit')
      await flushPromises()
      expect(send).toHaveBeenCalledWith(
        'l1',
        expect.objectContaining({ title: 'Dark mode', captchaToken: 'solved-token' }),
      )
    })

    it('asks for a new answer after a refused request, since an answer is used once', async () => {
      vi.spyOn(api, 'submitPortalRequest').mockRejectedValue(new Error('422'))
      const wrapper = await openForm(challenged)
      await wrapper.get('[data-testid="portal-request-title"]').setValue('Idea')
      turnstile.render.mock.calls[0]![1].callback('solved-token')
      await flushPromises()
      await wrapper.get('[data-testid="portal-request-form"]').trigger('submit')
      await flushPromises()
      expect(turnstile.reset).toHaveBeenCalledWith('widget-1')
      expect(
        wrapper.get('[data-testid="portal-request-send"]').attributes('disabled'),
      ).toBeDefined()
    })

    it('explains when the challenge cannot be shown', async () => {
      turnstile.load.mockRejectedValue(new Error('blocked'))
      const wrapper = await openForm(challenged)
      expect(wrapper.get('[data-testid="portal-request-challenge"]').text()).toContain(
        'could not be shown',
      )
    })
  })

  describe('discussion', () => {
    const signedIn = {
      signInAvailable: true,
      visitor: {
        id: 'v1',
        login: 'octocat',
        avatarUrl: 'https://avatars.githubusercontent.com/u/42',
      },
    }
    const comment = (id: string, body: string, extra = {}) => ({
      id,
      body,
      team: false,
      edited: false,
      login: 'someone',
      createdAt: '2027-01-01T00:00:00Z',
      ...extra,
    })

    async function openFirst(acceptsComments: boolean, session: PortalSession = signedIn) {
      vi.spyOn(api, 'publicLists').mockResolvedValue([{ ...list, acceptsComments }])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([item('i1', 'Dark mode', 'todo')]))
      vi.spyOn(api, 'portalSession').mockResolvedValue(session)
      vi.spyOn(api, 'myPortalRequests').mockResolvedValue([])
      const wrapper = mount(PortalView)
      await flushPromises()
      await wrapper.findAll('li button')[0]!.trigger('click')
      await flushPromises()
      return wrapper
    }

    it('reads the thread of an item, with the team marked and replies under their comment', async () => {
      vi.spyOn(api, 'publicComments').mockResolvedValue([
        comment('c1', 'Great idea'),
        comment('c2', 'We are on it', { team: true, login: undefined, parentId: 'c1' }),
      ])
      const wrapper = await openFirst(false)
      const thread = wrapper.get('[data-testid="portal-thread"]')
      expect(thread.text()).toContain('Great idea')
      expect(thread.text()).toContain('Team')
      expect(thread.text()).toContain('We are on it')
      expect(wrapper.find('[data-testid="portal-comment-form"]').exists()).toBe(false)
    })

    it('says when nobody wrote yet', async () => {
      const wrapper = await openFirst(true)
      expect(wrapper.get('[data-testid="portal-thread"]').text()).toContain('No comment yet.')
    })

    it('posts a comment and reads the thread again', async () => {
      const read = vi.spyOn(api, 'publicComments').mockResolvedValue([])
      const post = vi.spyOn(api, 'postPortalComment').mockResolvedValue(comment('c9', 'Me too'))
      const wrapper = await openFirst(true)
      read.mockResolvedValue([comment('c9', 'Me too', { login: 'octocat' })])
      await wrapper.get('[data-testid="portal-comment-body"]').setValue('Me too')
      await wrapper.get('[data-testid="portal-comment-form"]').trigger('submit')
      await flushPromises()
      expect(post).toHaveBeenCalledWith('i1', 'Me too', '')
      expect(wrapper.get('[data-testid="portal-thread"]').text()).toContain('Me too')
    })

    it('offers to change a recent comment of one’s own, and only that', async () => {
      const recent = new Date().toISOString()
      vi.spyOn(api, 'publicComments').mockResolvedValue([
        comment('c1', 'Mine', { login: 'octocat', createdAt: recent }),
        comment('c2', 'Old', { login: 'octocat', createdAt: '2020-01-01T00:00:00Z' }),
        comment('c3', 'Theirs', { login: 'someone', createdAt: recent }),
      ])
      const remove = vi.spyOn(api, 'deletePortalComment').mockResolvedValue(undefined)
      const wrapper = await openFirst(true)
      expect(wrapper.findAll('[data-testid="portal-comment-delete"]')).toHaveLength(1)
      await wrapper.get('[data-testid="portal-comment-delete"]').trigger('click')
      expect(remove).toHaveBeenCalledWith('i1', 'c1')
    })

    it('asks an anonymous visitor to sign in to join', async () => {
      const wrapper = await openFirst(true, { signInAvailable: true, visitor: null })
      expect(wrapper.get('[data-testid="portal-thread"]').text()).toContain('Sign in with GitHub')
    })
  })

  describe('votes and reactions', () => {
    const signedIn = {
      signInAvailable: true,
      visitor: { id: 'v1', login: 'octocat', avatarUrl: '' },
    }

    async function open(session: PortalSession) {
      vi.spyOn(api, 'publicLists').mockResolvedValue([
        { ...list, acceptsRequests: true, acceptsComments: true },
      ])
      const items = vi
        .spyOn(api, 'publicItems')
        .mockResolvedValue(page([{ ...item('i1', 'Dark mode', 'todo'), votes: 3 }]))
      vi.spyOn(api, 'portalSession').mockResolvedValue(session)
      vi.spyOn(api, 'myPortalRequests').mockResolvedValue([])
      const wrapper = mount(PortalView)
      await flushPromises()
      return { wrapper, items }
    }

    it('shows the computed count in the list and sorts by votes on request', async () => {
      const { wrapper, items } = await open(signedIn)
      expect(wrapper.get('[data-testid="portal-votes-i1"]').text()).toBe('3 votes')
      await wrapper.findAll('[data-testid="portal-sort"] button')[1]!.trigger('click')
      await flushPromises()
      expect(items).toHaveBeenLastCalledWith('l1', '', '', 'votes')
    })

    it('votes from the opened item and shows the new count', async () => {
      const vote = vi.spyOn(api, 'votePortalItem').mockResolvedValue({ votes: 4, voted: true })
      const { wrapper } = await open(signedIn)
      await wrapper.findAll('li button')[0]!.trigger('click')
      await flushPromises()
      await wrapper.get('[data-testid="portal-vote"]').trigger('click')
      await flushPromises()
      expect(vote).toHaveBeenCalledWith('i1', true)
      expect(wrapper.get('[data-testid="portal-engagement"]').text()).toContain('4 votes')
      expect(wrapper.get('[data-testid="portal-vote"]').attributes('aria-pressed')).toBe('true')
    })

    it('offers the sign-in to an anonymous visitor and disables the reactions', async () => {
      const { wrapper } = await open({ signInAvailable: true, visitor: null })
      await wrapper.findAll('li button')[0]!.trigger('click')
      await flushPromises()
      const engagement = wrapper.get('[data-testid="portal-engagement"]')
      expect(engagement.find('[data-testid="portal-vote"]').exists()).toBe(false)
      expect(engagement.text()).toContain('Sign in with GitHub to vote')
      expect(engagement.get('button').attributes('disabled')).toBeDefined()
    })

    it('reacts with an emoji of the fixed set', async () => {
      const react = vi.spyOn(api, 'reactOnPortal').mockResolvedValue({
        allowed: ['👍', '🎉'],
        reactions: [{ targetId: 'i1', emoji: '🎉', count: 1, mine: true }],
      })
      const { wrapper } = await open(signedIn)
      await wrapper.findAll('li button')[0]!.trigger('click')
      await flushPromises()
      await wrapper.findAll('[data-testid="portal-reactions-item"] button')[1]!.trigger('click')
      await flushPromises()
      expect(react).toHaveBeenCalledWith('i1', 'i1', '🎉', true)
      expect(wrapper.get('[data-testid="portal-reactions-item"]').text()).toContain('🎉 1')
    })
  })

  describe('rules', () => {
    it('links the code of conduct when the list has a plain https address', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([
        { ...list, rulesUrl: 'https://example.org/conduct' },
      ])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
      vi.spyOn(api, 'portalSession').mockResolvedValue({ signInAvailable: false, visitor: null })
      const wrapper = mount(PortalView)
      await flushPromises()
      const link = wrapper.get('[data-testid="portal-rules"] a')
      expect(link.attributes('href')).toBe('https://example.org/conduct')
      expect(link.attributes('rel')).toContain('noopener')
    })

    it('never links another scheme', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([{ ...list, rulesUrl: 'javascript:alert(1)' }])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
      vi.spyOn(api, 'portalSession').mockResolvedValue({ signInAvailable: false, visitor: null })
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.find('[data-testid="portal-rules"]').exists()).toBe(false)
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

  describe('shared views', () => {
    const board: PublicView = {
      id: 'v1',
      name: 'Roadmap board',
      kind: 'board',
      showEmptyColumns: true,
      columns: [],
    }
    const table: PublicView = {
      id: 'v2',
      name: 'Table',
      kind: 'table',
      showEmptyColumns: false,
      columns: [{ field: 'title' }, { field: 'status' }],
    }

    it('offers the shared views as tabs and asks the server for the chosen one', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([{ ...list, views: [board, table] }])
      const items = vi
        .spyOn(api, 'publicItems')
        .mockResolvedValue(page([item('i1', 'Dark mode', 'todo')]))
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.find('[data-testid="portal-views"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="portal-board"]').exists()).toBe(false)

      await wrapper.get('[data-testid="portal-view-v1"]').trigger('click')
      await flushPromises()
      expect(items).toHaveBeenLastCalledWith('l1', '', '', '', 'v1')
      expect(wrapper.get('[data-testid="portal-board"]').text()).toContain('Dark mode')
      // The empty column stays because the view asks for it.
      expect(wrapper.find('[data-testid="portal-board-done"]').exists()).toBe(true)
      expect(window.location.search).toContain('view=v1')

      await wrapper.get('[data-testid="portal-view-v2"]').trigger('click')
      await flushPromises()
      expect(wrapper.get('[data-testid="portal-table"]').text()).toContain('Dark mode')

      await wrapper.get('[data-testid="portal-view-list"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-testid="portal-table"]').exists()).toBe(false)
      expect(window.location.search).not.toContain('view=')
    })

    it('shows no tabs when nothing is shared, and forgets a view that is no longer shared', async () => {
      window.history.replaceState(null, '', '/portal?list=l1&view=gone')
      vi.spyOn(api, 'publicLists').mockResolvedValue([list])
      const items = vi
        .spyOn(api, 'publicItems')
        .mockResolvedValue(page([item('i1', 'Dark', 'todo')]))
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.find('[data-testid="portal-views"]').exists()).toBe(false)
      expect(items).toHaveBeenCalledWith('l1', '')
    })

    it('uses the whole width of the window', async () => {
      vi.spyOn(api, 'publicLists').mockResolvedValue([list])
      vi.spyOn(api, 'publicItems').mockResolvedValue(page([]))
      const wrapper = mount(PortalView)
      await flushPromises()
      expect(wrapper.get('[data-testid="portal"]').classes().join(' ')).not.toMatch(/max-w-/)
    })
  })
})
