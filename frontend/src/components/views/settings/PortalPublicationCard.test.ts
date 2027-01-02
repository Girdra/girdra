import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import PortalPublicationCard from './PortalPublicationCard.vue'

const saved = {
  kind: 'list' as const,
  id: 'l1',
  published: true,
  statusIds: [],
  itemTypes: [],
  itemPrefixes: [],
  fieldIds: [],
  showDescription: false,
  acceptComments: false,
  acceptRequests: false,
  showClosed: false,
  viewIds: [],
  updatedAt: '2027-01-01T00:00:00Z',
}

async function mountCard(publications = [] as (typeof saved)[]) {
  vi.spyOn(api, 'listOrganizationSpaces').mockResolvedValue([
    { id: 's1', name: 'Product' },
  ] as never)
  vi.spyOn(api, 'listOrganizationFolders').mockResolvedValue([])
  vi.spyOn(api, 'listOrganizationLists').mockResolvedValue([{ id: 'l1', name: 'Roadmap' }] as never)
  vi.spyOn(api, 'portalPublications').mockResolvedValue(publications)
  vi.spyOn(api, 'portalHosts').mockResolvedValue([])
  vi.spyOn(api, 'listTaskTypes').mockResolvedValue([
    { id: 't1', name: 'Feature' },
    { id: 't2', name: 'Bug' },
    { id: 't3', name: 'Old', archivedAt: '2026-01-01T00:00:00Z' },
  ] as never)
  vi.spyOn(api, 'listItemPrefixes').mockResolvedValue(['GIR', 'TASK'])
  const view = (id: string, name: string, kind: string, archivedAt?: string) =>
    ({ id, name, archivedAt, configuration: { kind, listIds: ['l1'] } }) as never
  vi.spyOn(api, 'listSavedViews').mockResolvedValue([
    view('v1', 'Board', 'board'),
    view('v2', 'Month', 'calendar'),
    view('v3', 'Old board', 'board', '2026-01-01T00:00:00Z'),
  ])
  const wrapper = mount(PortalPublicationCard, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('PortalPublicationCard', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('edits a setting with pickers for the item types and the prefixes', async () => {
    const save = vi.spyOn(api, 'savePortalPublication').mockResolvedValue(saved)
    const wrapper = await mountCard([saved])
    expect(wrapper.get('[data-testid="publications"]').text()).toContain('All types')

    await wrapper.get('[aria-label="Edit the setting of Roadmap"]').trigger('click')
    await flushPromises()
    const panel = document.body
    const box = (name: string) =>
      [...panel.querySelectorAll<HTMLLabelElement>('label')]
        .find((label) => label.textContent?.trim() === name)
        ?.querySelector<HTMLInputElement>('input[type="checkbox"]')
    // The archived type is not offered.
    expect(box('Old')).toBeUndefined()
    box('Bug')!.click()
    box('Accept requests from visitors')!.click()
    box('Accept comments from visitors')!.click()
    const rules = panel.querySelector<HTMLInputElement>('[data-testid="publication-rules-url"]')!
    rules.value = ' https://example.org/conduct '
    rules.dispatchEvent(new Event('input'))
    box("Show the closed statuses (archived, won't do)")!.click()
    box('TASK')!.click()
    await flushPromises()
    expect(panel.textContent).toContain('1 selected')
    ;[...panel.querySelectorAll('button')]
      .find((button) => button.textContent?.trim() === 'Save the setting')!
      .click()
    await flushPromises()

    expect(save).toHaveBeenCalledWith({
      kind: 'list',
      id: 'l1',
      published: true,
      statusIds: [],
      fieldIds: [],
      showDescription: false,
      showClosed: true,
      acceptRequests: true,
      acceptComments: true,
      rulesUrl: 'https://example.org/conduct',
      viewIds: [],
      itemTypes: ['Bug'],
      itemPrefixes: ['TASK'],
    })
    wrapper.unmount()
    document.body.innerHTML = ''
  })

  it('shares any saved view, except an archived one', async () => {
    const save = vi.spyOn(api, 'savePortalPublication').mockResolvedValue(saved)
    const wrapper = await mountCard([saved])
    await wrapper.get('[aria-label="Edit the setting of Roadmap"]').trigger('click')
    await flushPromises()
    const panel = document.body
    const box = (name: string) =>
      [...panel.querySelectorAll<HTMLLabelElement>('label')]
        .find((label) => label.textContent?.trim() === name)
        ?.querySelector<HTMLInputElement>('input[type="checkbox"]')
    expect(box('Month · calendar')).toBeDefined()
    expect(box('Old board · board')).toBeUndefined()
    box('Board · board')!.click()
    await flushPromises()
    ;[...panel.querySelectorAll('button')]
      .find((button) => button.textContent?.trim() === 'Save the setting')!
      .click()
    await flushPromises()
    expect(save).toHaveBeenCalledWith(expect.objectContaining({ viewIds: ['v1'] }))
    wrapper.unmount()
    document.body.innerHTML = ''
  })

  it('removes a setting', async () => {
    const remove = vi.spyOn(api, 'deletePortalPublication').mockResolvedValue(undefined)
    const wrapper = await mountCard([saved])
    expect(wrapper.get('[data-testid="publications"]').text()).toContain('Roadmap')

    await wrapper.get('[aria-label="Remove the setting of Roadmap"]').trigger('click')
    await flushPromises()
    expect(remove).toHaveBeenCalledWith('list', 'l1')
    expect(wrapper.find('[data-testid="publications"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('adds and removes a domain', async () => {
    const add = vi
      .spyOn(api, 'addPortalHost')
      .mockResolvedValue({ name: 'community.example.org', createdAt: '2027-01-01T00:00:00Z' })
    const wrapper = await mountCard()
    expect(wrapper.get('[data-testid="portal-hosts"]').text()).toContain('No domain')

    const input = wrapper.get('[aria-label="Domain name"]')
    await input.setValue(' community.example.org ')
    vi.mocked(api.portalHosts).mockResolvedValue([
      { name: 'community.example.org', createdAt: '2027-01-01T00:00:00Z' },
    ])
    await wrapper.get('[data-testid="portal-hosts"] button').trigger('click')
    await flushPromises()
    expect(add).toHaveBeenCalledWith('community.example.org')
    expect(wrapper.get('[data-testid="portal-hosts"]').text()).toContain('community.example.org')

    const remove = vi.spyOn(api, 'deletePortalHost').mockResolvedValue(undefined)
    await wrapper.get('[aria-label="Remove the domain community.example.org"]').trigger('click')
    await flushPromises()
    expect(remove).toHaveBeenCalledWith('community.example.org')
  })
})
