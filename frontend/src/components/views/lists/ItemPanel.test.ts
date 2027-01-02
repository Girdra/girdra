import { flushPromises, mount } from '@vue/test-utils'
import { chooseField, fieldBy, fieldOptions } from '@/test/selectField'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { ItemCommentPage, OrganizationField, OrganizationItem } from '@/lib/api'
import { resetTaskTypesForTests, useTaskTypes } from '@/composables/useTaskTypes'
import type { TaskType } from '@/lib/api'
import { dueAtFromInputValue } from '@/lib/itemDueAt'
import ItemPanel from './ItemPanel.vue'

afterEach(() => {
  document.body.innerHTML = ''
  resetTaskTypesForTests()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const item = (extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id: 'a',
  publicId: 'HS-394',
  listId: 'l',
  type: 'task',
  title: 'Insulate the attic',
  description: 'Details',
  status: 'To do',
  order: 1,
  version: 3,
  ...extra,
})
const statuses = [
  { id: '1', name: 'To do', group: 'active' as const },
  { id: '2', name: 'Done', group: 'done' as const },
]
const priority = {
  id: 'prio',
  listId: 'l',
  name: 'Priority',
  type: 'select',
  provenance: 'standard:priority',
  options: ['Urgent', 'High', 'Normal', 'Low'],
  version: 1,
} as OrganizationField

async function openTab(name: string) {
  ;[...document.body.querySelectorAll<HTMLElement>('[role="tab"]')]
    .find((tab) => tab.textContent?.trim() === name)!
    .click()
  await flushPromises()
}

async function mountPanel(props: Record<string, unknown> = {}, draft: OrganizationItem = item()) {
  const wrapper = mount(ItemPanel, {
    attachTo: document.body,
    props: {
      open: true,
      mode: 'panel',
      statuses,
      fields: [priority],
      types: ['task', 'bug'],
      readonly: false,
      state: 'idle',
      dirty: false,
      error: '',
      crumbs: [{ label: 'Home' }, { label: 'Building sites', to: '/lists?listId=l' }],
      children: [],
      notifications: [],
      position: { index: 1, total: 3 },
      draft,
      ...props,
    },
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } },
  })
  await flushPromises()
  return wrapper
}
const body = () => document.body
const text = () => body().textContent ?? ''

describe('ItemPanel', () => {
  it('closes the side panel on Escape even when the focus is elsewhere', async () => {
    const wrapper = await mountPanel()
    const outsideButton = document.createElement('button')
    document.body.append(outsideButton)
    outsideButton.focus()
    const event = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })

    outsideButton.dispatchEvent(event)

    expect(event.defaultPrevented).toBe(true)
    expect(wrapper.emitted('close')).toHaveLength(1)
    outsideButton.remove()
    wrapper.unmount()
  })

  it('does nothing with Escape when the panel is closed', async () => {
    const wrapper = await mountPanel({ open: false })
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toBeUndefined()
    wrapper.unmount()
  })

  it('lets Escape close another dialog on top first', async () => {
    const wrapper = await mountPanel()
    const dialog = document.createElement('div')
    dialog.setAttribute('role', 'dialog')
    dialog.setAttribute('aria-modal', 'true')
    dialog.setAttribute('data-state', 'open')
    document.body.append(dialog)

    const firstEscape = new KeyboardEvent('keydown', {
      key: 'Escape',
      bubbles: true,
      cancelable: true,
    })
    window.dispatchEvent(firstEscape)
    expect(firstEscape.defaultPrevented).toBe(false)
    expect(wrapper.emitted('close')).toBeUndefined()

    dialog.remove()
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }),
    )
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('lets Escape close a dropdown before the panel', async () => {
    const wrapper = await mountPanel()
    const listbox = document.createElement('div')
    listbox.setAttribute('role', 'listbox')
    listbox.setAttribute('data-state', 'open')
    document.body.append(listbox)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toBeUndefined()

    listbox.remove()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('shares and keeps the display of the activity between two panels', async () => {
    const firstPanel = await mountPanel()
    const firstToggle = body().querySelector<HTMLButtonElement>(
      '[aria-label="Show or hide the activity"]',
    )!
    const initialVisibility = firstToggle.getAttribute('aria-expanded') === 'true'

    firstToggle.click()
    await flushPromises()

    expect(body().querySelector('.item-panel-activity') !== null).toBe(!initialVisibility)
    firstPanel.unmount()
    const secondPanel = await mountPanel()
    expect(body().querySelector('.item-panel-activity') !== null).toBe(!initialVisibility)
    body().querySelector<HTMLButtonElement>('[aria-label="Show or hide the activity"]')!.click()
    await flushPromises()
    expect(body().querySelector('.item-panel-activity') !== null).toBe(initialVisibility)
    secondPanel.unmount()
  })

  it('keeps the properties in two columns when the activity is hidden', async () => {
    const wrapper = await mountPanel()
    const properties = body().querySelector<HTMLElement>('[aria-label="Properties"]')!
    const toggle = body().querySelector<HTMLButtonElement>(
      '[aria-label="Show or hide the activity"]',
    )!
    const initiallyVisible = toggle.getAttribute('aria-expanded') === 'true'
    if (!initiallyVisible) {
      toggle.click()
      await flushPromises()
    }

    expect(properties.classList.contains('is-split')).toBe(true)
    toggle.click()
    await flushPromises()
    expect(properties.classList.contains('is-split')).toBe(true)

    if (initiallyVisible) {
      toggle.click()
      await flushPromises()
    }
    wrapper.unmount()
  })

  it('invalidates the previous cursor while a new search loads', async () => {
    let resolveNewSearch!: (page: ItemCommentPage) => void
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = new URL(String(input), 'https://girdra.test')
      if (url.pathname.endsWith('/comments')) {
        if (url.searchParams.get('q') === 'new search') {
          return new Promise<Response>((resolve) => {
            resolveNewSearch = (page) =>
              resolve(new Response(JSON.stringify(page), { status: 200 }))
          })
        }
        return new Response(JSON.stringify({ items: [], nextCursor: 'ancien-curseur' }), {
          status: 200,
        })
      }
      return new Response('[]', { status: 200 })
    })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountPanel()

    expect(text()).toContain('Load more')
    expect(body().querySelector('input[type="search"]')).toBeNull()
    await openTab('Comments')
    const search = body().querySelector<HTMLInputElement>('input[type="search"]')
    if (!search) throw new Error('no search field')
    search.value = 'new search'
    search.dispatchEvent(new Event('input', { bubbles: true }))
    await vi.waitFor(() => expect(resolveNewSearch).toBeDefined())

    const commentRequests = fetchMock.mock.calls
      .map(([input]) => new URL(String(input), 'https://girdra.test'))
      .filter((url) => url.pathname.endsWith('/comments'))
    expect(commentRequests).toHaveLength(2)
    expect(commentRequests[1]?.searchParams.get('q')).toBe('new search')
    expect(commentRequests[1]?.searchParams.has('cursor')).toBe(false)
    expect(text()).not.toContain('Load more')

    resolveNewSearch({ items: [], nextCursor: 'new-cursor' })
    await flushPromises()

    expect(text()).toContain('Load more')

    // The search does not follow into the activity, where its field is not shown.
    await openTab('Activity')
    const last = fetchMock.mock.calls
      .map(([input]) => new URL(String(input), 'https://girdra.test'))
      .filter((url) => url.pathname.endsWith('/comments'))
      .at(-1)
    expect(last?.searchParams.get('q') || '').toBe('')
    wrapper.unmount()
  })

  it('shows the two threads apart, and lets the team write in either', async () => {
    const page: ItemCommentPage = {
      items: [
        {
          id: 'c1',
          itemId: 'item-1',
          body: 'Internal note',
          author: 'team@example.org',
          visibility: 'internal',
          version: 1,
          createdAt: '2027-01-01T00:00:00Z',
          updatedAt: '2027-01-01T00:00:00Z',
        },
        {
          id: 'c2',
          itemId: 'item-1',
          body: 'Public answer',
          author: 'portal:v1',
          visibility: 'public',
          visitor: { id: 'v1', login: 'octocat', avatarUrl: '' },
          version: 1,
          createdAt: '2027-01-01T00:00:00Z',
          updatedAt: '2027-01-01T00:00:00Z',
        },
      ],
    }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = new URL(String(input), 'https://girdra.test')
        return new Response(url.pathname.endsWith('/comments') ? JSON.stringify(page) : '[]', {
          status: 200,
        })
      }),
    )
    const wrapper = await mountPanel()
    await openTab('Comments')

    const threads = [...body().querySelectorAll('[data-thread]')].map((node) =>
      node.getAttribute('data-thread'),
    )
    expect(threads).toEqual(['internal', 'public'])
    // The words of a visitor are theirs: the team can archive them, not edit them.
    expect(text()).toContain('octocat')
    const public_ = body().querySelector('[data-thread="public"]')!
    expect(public_.textContent).not.toContain('Edit')
    expect(body().querySelector('[data-thread="internal"]')!.textContent).toContain('Edit')

    const composer = body().querySelector('[data-testid="comment-thread"]')!
    const internal = composer.querySelector<HTMLInputElement>('input[value="internal"]')!
    expect(internal.checked).toBe(true)
    expect(text()).toContain('Only the team reads it.')
    composer.querySelector<HTMLInputElement>('input[value="public"]')!.click()
    await flushPromises()
    expect(text()).toContain('Everybody who reads the portal can read it.')
    wrapper.unmount()
  })

  it('names the type once in its field and hides the technical version', async () => {
    const wrapper = await mountPanel()
    const field = body().querySelector('#item-type')!.parentElement!
    expect(field.textContent?.match(/Task/g)).toHaveLength(1)
    expect(text()).not.toContain('Version')
    wrapper.unmount()
  })

  it('separates the activity filter from the comments and the history', async () => {
    const wrapper = await mountPanel({}, item({ createdAt: '2026-08-22T12:00:00Z' }))
    expect(text()).toContain('Comments')
    expect(text()).toContain('History')
    expect(text()).toContain('All')
    expect(body().querySelector('form.grid')).not.toBeNull()

    const history = [...body().querySelectorAll('button')].find((button) =>
      button.textContent?.includes('History'),
    )
    history?.click()
    await flushPromises()
    expect(body().querySelector('form.grid')).toBeNull()
    expect(text()).toContain('Created')
    wrapper.unmount()
  })

  it('keeps the time of the due date in a UTC instant', async () => {
    const wrapper = await mountPanel({}, item({ dueAt: '2027-01-02T00:00:00Z' }))
    const input = body().querySelector<HTMLInputElement>('#item-due-time')
    expect(input?.type).toBe('time')
    if (!input) throw new Error('no due date field')
    input.value = '09:30'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    input.dispatchEvent(new Event('blur'))
    await flushPromises()
    const expected = dueAtFromInputValue('2027-01-02T09:30')
    if (expected === null || expected === undefined) throw new Error('missing UTC conversion')
    expect(wrapper.emitted('update:draft')?.at(-1)?.[0]).toMatchObject({
      dueAt: expected,
    })
    wrapper.unmount()
  })

  it('does not save the intermediate states and refuses a DST time when submitted', async () => {
    vi.stubEnv('TZ', 'Europe/Paris')
    expect(Intl.DateTimeFormat().resolvedOptions().timeZone).toBe('Europe/Paris')
    const savedDueAt = '2027-03-28T01:30:00Z'
    const wrapper = await mountPanel({}, item({ dueAt: savedDueAt }))
    const input = body().querySelector<HTMLInputElement>('#item-due-time')
    if (!input) throw new Error('missing time field')

    input.value = '02:00'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    expect(wrapper.emitted('update:draft')).toBeUndefined()

    input.dispatchEvent(new Event('change', { bubbles: true }))
    await flushPromises()
    expect(wrapper.emitted('update:draft')).toBeUndefined()

    input.dispatchEvent(new Event('blur'))
    await flushPromises()
    expect(wrapper.emitted('update:draft')).toBeUndefined()
    expect(input.value).toBe('03:30')
    expect(text()).toContain('This local time does not exist or happens twice')
    wrapper.unmount()
  })

  it('keeps the old due dates without a time and lets them be cleared', async () => {
    const wrapper = await mountPanel({}, item({ dueAt: '2027-01-02T00:00:00Z' }))
    const date = body().querySelector<HTMLInputElement>('input[aria-label="Due date"]')
    const time = body().querySelector<HTMLInputElement>('#item-due-time')
    expect(date?.value).toBe('01/02/2027')
    expect(time?.value).toBe('00:00')
    if (!date) throw new Error('no date field')
    body()
      .querySelector<HTMLButtonElement>('button[aria-label="Open the calendar: Due date"]')
      ?.click()
    await flushPromises()
    const clear = [...body().querySelectorAll<HTMLButtonElement>('button')].find(
      (button) => button.textContent?.trim() === 'Clear',
    )
    expect(clear).toBeDefined()
    clear?.click()
    await flushPromises()
    const updated = wrapper.emitted('update:draft')?.at(-1)?.[0] as OrganizationItem | undefined
    expect(updated).toBeDefined()
    expect(updated).not.toHaveProperty('dueAt')
    wrapper.unmount()
  })

  it('shows and copies the Girdra reference with an accessible feedback', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const wrapper = await mountPanel()
    const button = body().querySelector<HTMLButtonElement>(
      'button[aria-label="Copy the ID HS-394"]',
    )
    expect(text()).toContain('HS-394')
    expect(button).not.toBeNull()
    button?.click()
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith('HS-394')
    expect(
      [...body().querySelectorAll('[role="status"]')].some((status) =>
        status.textContent?.includes('copied'),
      ),
    ).toBe(true)
    wrapper.unmount()
  })

  it('keeps the save indicator compact and accessible', async () => {
    const wrapper = await mountPanel({ dirty: true })
    expect(text()).toContain('Saving')
    expect(body().querySelector('svg.animate-spin')).not.toBeNull()
    expect([...body().querySelectorAll('button')].some((b) => b.textContent === 'Save')).toBe(false)
    await wrapper.setProps({ state: 'saved', dirty: false })
    expect(text()).toContain('Saved')
    expect(body().querySelector('svg.animate-spin')).toBeNull()
    wrapper.unmount()
  })

  it('shows the location, the properties and the fields of the list', async () => {
    const wrapper = await mountPanel()
    expect(body().querySelector('nav[aria-label="Item location"]')?.textContent).toContain(
      'Building sites',
    )
    expect((body().querySelector('#item-title') as HTMLInputElement).value).toBe(
      'Insulate the attic',
    )
    expect(fieldBy(wrapper, 'item-status').props('modelValue')).toBe('To do')
    expect(body().querySelector('#field-prio')).not.toBeNull()
    expect(body().querySelector('section[aria-label="Attachments"]')).not.toBeNull()
    const properties = body().querySelector('[aria-label="Properties"]')
    expect(properties?.className).toContain('item-panel-properties')
    expect(properties?.className).not.toContain('sm:grid-cols-')
    expect(body().querySelector('label[for="field-prio"]')?.textContent).toContain('Priority')
    expect(body().querySelector('.item-panel-container')).not.toBeNull()
    wrapper.unmount()
  })

  it('keeps the custom fields in each opening mode', async () => {
    for (const mode of ['panel', 'modal', 'fullscreen'] as const) {
      const wrapper = await mountPanel({ mode })
      expect(body().querySelector('#field-prio')).not.toBeNull()
      expect(body().querySelector('label[for="field-prio"]')?.textContent).toContain('Priority')
      wrapper.unmount()
    }
  })

  it('shows and changes the amounts in euros in the item', async () => {
    const amount = { ...priority, id: 'budget', name: 'Budget', type: 'amount' }
    const wrapper = await mountPanel(
      { fields: [amount] },
      item({ fields: { budget: { type: 'amount', amount: 125050 } } }),
    )
    const trigger = body().querySelector<HTMLElement>('#field-budget')
    expect(trigger?.textContent).toContain('1')
    trigger?.click()
    await flushPromises()
    const input = body().querySelector<HTMLInputElement>('#field-budget')
    if (!input) throw new Error('Champ absent')
    expect(input.value).toBe('1250.50')
    input.value = '12,50'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    await flushPromises()
    expect(wrapper.emitted('field')?.at(-1)).toEqual([amount, '12.50'])
    wrapper.unmount()
  })

  it('also locks the fields of a projected list', async () => {
    const wrapper = await mountPanel({ readonly: true })
    expect((body().querySelector('#field-prio') as HTMLSelectElement).disabled).toBe(true)
    wrapper.unmount()
  })

  it('shows the priority color and emits the new selected value', async () => {
    const wrapper = await mountPanel(
      {},
      item({ fields: { prio: { type: 'select', option: 'Urgent' } } }),
    )
    expect(text()).toContain('Urgent')
    expect(body().querySelector('#field-prio')?.parentElement?.querySelector('svg')).not.toBeNull()
    await chooseField(wrapper, 'field-prio', 'High')
    await flushPromises()
    expect(wrapper.emitted('field')?.at(-1)).toEqual([priority, 'High'])
    wrapper.unmount()
  })

  it('disables the navigation at both ends of the list', async () => {
    const first = await mountPanel({ position: { index: 0, total: 3 } })
    expect(
      (body().querySelector('button[aria-label="Previous item"]') as HTMLButtonElement).disabled,
    ).toBe(true)
    expect(
      (body().querySelector('button[aria-label="Next item"]') as HTMLButtonElement).disabled,
    ).toBe(false)
    first.unmount()
    const last = await mountPanel({ position: { index: 2, total: 3 } })
    expect(
      (body().querySelector('button[aria-label="Next item"]') as HTMLButtonElement).disabled,
    ).toBe(true)
    last.unmount()
  })

  it('shows no generic banner for a remote change that is handled', async () => {
    const wrapper = await mountPanel()
    expect(text()).not.toContain('Changed elsewhere')
    expect(text()).not.toContain('the version check will decide')
    wrapper.unmount()
  })

  it('offers to retry after an error', async () => {
    const wrapper = await mountPanel({
      state: 'error',
      error: 'Could not save this item.',
    })
    ;[...body().querySelectorAll('[role="alert"] button')]
      .find((b) => b.textContent === 'Try again')!
      .dispatchEvent(new MouseEvent('click', { bubbles: true }))
    expect(wrapper.emitted('retry')).toHaveLength(1)
    wrapper.unmount()
  })

  it('locks an item linked to a source and explains why', async () => {
    const wrapper = await mountPanel(
      {},
      item({ sourceRef: { domain: 'item', id: 'p' }, source: { available: false } }),
    )
    expect(text()).toContain('Source unavailable')
    expect((body().querySelector('#item-title') as HTMLInputElement).readOnly).toBe(true)
    expect((body().querySelector('#item-status') as HTMLSelectElement).disabled).toBe(true)
    expect(body().querySelector('#item-child')).toBeNull()
    wrapper.unmount()
  })

  it('shows an archived item as read-only, with its restoration', async () => {
    const wrapper = await mountPanel(
      { archived: true },
      item({ archivedAt: '2026-10-01T00:00:00Z' }),
    )
    expect(text()).toContain('Archived item')
    ;[...body().querySelectorAll('button')].find((b) => b.textContent === 'Restore')!.click()
    expect(wrapper.emitted('restore')).toHaveLength(1)
    const description = body().querySelector('#item-description') as HTMLElement
    expect(description.getAttribute('contenteditable')).toBe('false')
    expect(description.getAttribute('aria-readonly')).toBe('true')
    wrapper.unmount()
  })

  it('warns when the parent is no longer available', async () => {
    const wrapper = await mountPanel({}, item({ parentId: 'gone' }))
    expect(text()).toContain('Parent unavailable')
    wrapper.unmount()
  })

  it('lists the sub-items', async () => {
    const child = item({
      id: 'c',
      title: 'Install the vapour barrier',
      parentId: 'a',
      status: 'Done',
    })
    const wrapper = await mountPanel({ children: [child] })
    const region = body().querySelector('section[aria-label="Sub-items"]')!
    expect(region.textContent).toContain('Install the vapour barrier')
    ;(region.querySelector('li button') as HTMLButtonElement).click()
    expect(wrapper.emitted('openItem')).toEqual([[child]])
    const input = body().querySelector('#item-child') as HTMLInputElement
    input.value = '  Buy the wool  '
    input.dispatchEvent(new Event('input', { bubbles: true }))
    ;(body().querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { cancelable: true }),
    )
    expect(wrapper.emitted('addChild')).toEqual([['Buy the wool']])
    wrapper.unmount()
  })

  it('emits the choice of the opening mode and the opening of the parent', async () => {
    const parent = item({ id: 'p', title: 'Renovate' })
    const wrapper = await mountPanel({ parent }, item({ parentId: 'p' }))
    ;(body().querySelector('button[aria-label="Full screen"]') as HTMLButtonElement).click()
    expect(wrapper.emitted('mode')).toEqual([['fullscreen']])
    ;(body().querySelector('nav button') as HTMLButtonElement).click()
    expect(wrapper.emitted('openItem')).toEqual([[parent]])
    wrapper.unmount()
  })

  it('shows the fields of the type and of the list in the properties', async () => {
    const severity = {
      id: 'sev',
      listId: 'l',
      name: 'Severity',
      type: 'select',
      options: ['High'],
      version: 1,
    } as OrganizationField
    useTaskTypes().all.value = [
      {
        id: 't',
        name: 'bug',
        singularName: 'Bug',
        pluralName: 'Bugs',
        icon: 'bug',
        color: 'red',
        description: '',
        order: 1,
        statuses: [],
        fields: ['severity'],
        defaultForLists: false,
        active: true,
        version: 1,
      } satisfies TaskType,
    ]
    const wrapper = await mountPanel(
      { fields: [priority, severity], types: ['task', 'bug'] },
      item({ type: 'bug' }),
    )
    const properties = body().querySelector('[aria-label="Properties"]')!
    expect(properties.querySelectorAll('#field-sev')).toHaveLength(1)
    expect(properties.querySelectorAll('#field-prio')).toHaveLength(1)
    expect(
      properties.compareDocumentPosition(
        [...body().querySelectorAll('h3')].find(
          (heading) => heading.textContent === 'Description',
        )!,
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    // the configured name is shown in the singular, the type stays that of the item
    expect(fieldBy(wrapper, 'item-type').props('modelValue')).toBe('bug')
    expect(body().querySelector('#item-type')!.textContent).toContain('Bug')
    wrapper.unmount()
  })

  it('keeps a free type that is no longer configured in the choice', async () => {
    const wrapper = await mountPanel({}, item({ type: 'achat' }))
    const options = fieldOptions(wrapper, 'item-type').map((option) => option.label)
    expect(options).toEqual(['Task', 'bug', 'achat'])
    wrapper.unmount()
  })
})
