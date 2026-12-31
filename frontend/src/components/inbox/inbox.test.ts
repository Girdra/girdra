import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { GirdraNotification } from '@/types/api'

const mocks = vi.hoisted(() => ({ getOrganizationItem: vi.fn() }))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  },
  api: mocks,
}))
vi.mock('@/composables/useTaskTypes', () => ({
  useTaskTypes: () => ({ all: { value: [] }, load: () => Promise.resolve() }),
}))
const { ApiError } = await import('@/lib/api')
const InboxRow = (await import('./InboxRow.vue')).default
const InboxItemPane = (await import('./InboxItemPane.vue')).default

const notice = (extra: Partial<GirdraNotification> = {}): GirdraNotification => ({
  id: 'n1',
  type: 'comment.reply',
  severity: 'info',
  title: 'Marie replied',
  body: 'Thanks, I will come on Thursday',
  itemId: 'i1',
  createdAt: new Date().toISOString(),
  context: { itemTitle: 'Smoke detector' },
  ...extra,
})
const stubs = { RouterLink: { template: '<a><slot /></a>' } }

beforeEach(() => mocks.getOrganizationItem.mockReset())

describe('InboxRow', () => {
  it('shows an unread notification in bold', () => {
    const wrapper = mount(InboxRow, {
      props: { notification: notice(), tab: 'primary', selected: false },
    })
    const row = wrapper.get('li')
    expect(row.attributes('data-unread')).toBe('true')
    expect(wrapper.get('.font-semibold').text()).toBe('Marie replied')
    expect(wrapper.text()).toContain('Reply')
    expect(wrapper.text()).toContain('Smoke detector')
    expect(wrapper.text()).toContain('Unread')
  })

  it('is no longer bold once read and offers to mark it unread', async () => {
    const wrapper = mount(InboxRow, {
      props: { notification: notice({ readAt: 'x' }), tab: 'primary', selected: true },
    })
    expect(wrapper.get('li').attributes('data-unread')).toBe('false')
    expect(wrapper.find('.font-semibold').exists()).toBe(false)
    await wrapper.get('button[aria-label^="Mark as unread"]').trigger('click')
    expect(wrapper.emitted('toggleRead')).toHaveLength(1)
    expect(wrapper.get('[data-inbox-open]').attributes('aria-current')).toBe('true')
  })

  it('clears from the Inbox and restores from the Cleared tab', async () => {
    const primary = mount(InboxRow, {
      props: { notification: notice(), tab: 'primary', selected: false },
    })
    await primary.get('button[aria-label^="Clear"]').trigger('click')
    expect(primary.emitted('archive')).toHaveLength(1)
    expect(primary.find('button[aria-label^="Restore"]').exists()).toBe(false)
    const cleared = mount(InboxRow, {
      props: { notification: notice(), tab: 'cleared', selected: false },
    })
    await cleared.get('button[aria-label^="Restore"]').trigger('click')
    expect(cleared.emitted('restore')).toHaveLength(1)
    expect(cleared.find('button[aria-label^="Clear"]').exists()).toBe(false)
  })

  it('opens on a click on the body of the notification', async () => {
    const wrapper = mount(InboxRow, {
      props: { notification: notice(), tab: 'primary', selected: false },
    })
    await wrapper.get('[data-inbox-open]').trigger('click')
    expect(wrapper.emitted('open')).toHaveLength(1)
  })

  it('opens the notification menu on a right click on the row', async () => {
    const wrapper = mount(InboxRow, {
      props: { notification: notice(), tab: 'primary', selected: false },
      attachTo: document.body,
    })
    wrapper.get('li').element.dispatchEvent(
      new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 20,
        clientY: 20,
      }),
    )
    await flushPromises()
    expect(document.body.textContent).toContain('Mark as read')
    expect(document.body.textContent).toContain('Clear')
    wrapper.unmount()
    document.body.innerHTML = ''
  })
})

describe('InboxItemPane', () => {
  it('reads the item when displayed without copying it into the notification', async () => {
    mocks.getOrganizationItem.mockResolvedValue({
      id: 'i1',
      listId: 'l1',
      type: 'task',
      title: 'Smoke detector',
      description: 'Replace the battery',
      status: 'In progress',
      order: 1,
      version: 1,
    })
    const wrapper = mount(InboxItemPane, { props: { notification: notice() }, global: { stubs } })
    await flushPromises()
    expect(mocks.getOrganizationItem).toHaveBeenCalledWith('i1')
    const article = wrapper.get('article')
    expect(article.text()).toContain('Smoke detector')
    expect(article.text()).toContain('Replace the battery')
    expect(wrapper.text()).toContain('Open the item')
  })

  it('says that an archived or deleted item cannot be found, without hiding the notification', async () => {
    mocks.getOrganizationItem.mockRejectedValueOnce(new ApiError('absent', 404))
    const wrapper = mount(InboxItemPane, { props: { notification: notice() }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('Item not found')
    expect(wrapper.text()).toContain('Marie replied')
    expect(wrapper.text()).toContain('Thanks, I will come on Thursday')
  })

  it('offers to retry when the loading fails', async () => {
    mocks.getOrganizationItem.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mount(InboxItemPane, { props: { notification: notice() }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('Could not load the item')
    mocks.getOrganizationItem.mockResolvedValue({ id: 'i1', listId: 'l1', title: 'T', status: '' })
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Try again')!
      .trigger('click')
    await flushPromises()
    expect(wrapper.find('article').exists()).toBe(true)
  })

  it('without a linked item, only shows the notification', async () => {
    const wrapper = mount(InboxItemPane, {
      props: { notification: notice({ itemId: '', route: '/lists?listId=tasks' }) },
      global: { stubs },
    })
    await flushPromises()
    expect(mocks.getOrganizationItem).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Thanks, I will come on Thursday')
  })

  it('closes from its button', async () => {
    mocks.getOrganizationItem.mockResolvedValue({ id: 'i1', listId: 'l1', title: 'T', status: '' })
    const wrapper = mount(InboxItemPane, { props: { notification: notice() }, global: { stubs } })
    await wrapper.get('button[aria-label="Close the pane"]').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })
})
