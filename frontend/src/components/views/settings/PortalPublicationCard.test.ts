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
  fieldIds: [],
  showDescription: false,
  updatedAt: '2027-01-01T00:00:00Z',
}

async function mountCard(publications = [] as (typeof saved)[]) {
  vi.spyOn(api, 'listOrganizationSpaces').mockResolvedValue([
    { id: 's1', name: 'Product' },
  ] as never)
  vi.spyOn(api, 'listOrganizationFolders').mockResolvedValue([])
  vi.spyOn(api, 'listOrganizationLists').mockResolvedValue([{ id: 'l1', name: 'Roadmap' }] as never)
  vi.spyOn(api, 'portalPublications').mockResolvedValue(publications)
  const wrapper = mount(PortalPublicationCard)
  await flushPromises()
  return wrapper
}

describe('PortalPublicationCard', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('publishes a list with the chosen options', async () => {
    const save = vi.spyOn(api, 'savePortalPublication').mockResolvedValue(saved)
    const wrapper = await mountCard()
    expect(wrapper.text()).toContain('No publication setting.')

    await wrapper.get('[data-testid="publication-node"]').setValue('list:l1')
    await wrapper.get('input:not([type])').setValue('Feature, Bug')
    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(save).toHaveBeenCalledWith({
      kind: 'list',
      id: 'l1',
      published: true,
      statusIds: [],
      fieldIds: [],
      showDescription: false,
      itemTypes: ['Feature', 'Bug'],
    })
  })

  it('removes a setting', async () => {
    const remove = vi.spyOn(api, 'deletePortalPublication').mockResolvedValue(undefined)
    const wrapper = await mountCard([saved])
    expect(wrapper.get('[data-testid="publications"]').text()).toContain('Roadmap')

    await wrapper.get('[aria-label="Remove the setting of Roadmap"]').trigger('click')
    await flushPromises()
    expect(remove).toHaveBeenCalledWith('list', 'l1')
    expect(wrapper.find('[data-testid="publications"]').exists()).toBe(false)
  })
})
