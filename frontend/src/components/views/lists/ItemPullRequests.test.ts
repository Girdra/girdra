import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { ItemPullRequest } from '@/lib/api'
import ItemPullRequests from './ItemPullRequests.vue'

const { listItemPullRequests } = vi.hoisted(() => ({ listItemPullRequests: vi.fn() }))
vi.mock('@/lib/api', () => ({
  api: { listItemPullRequests: (...args: unknown[]) => listItemPullRequests(...args) },
}))

afterEach(() => listItemPullRequests.mockReset())

const pull = (extra: Partial<ItemPullRequest> = {}): ItemPullRequest => ({
  repository: 'Acme/girdra',
  number: 12,
  title: 'Afficher le badge',
  url: 'https://github.com/Acme/girdra/pull/12',
  state: 'open',
  draft: false,
  merged: false,
  closing: false,
  reviewState: 'approved',
  checksState: 'success',
  updatedAt: '2026-11-26T00:00:00Z',
  ...extra,
})

describe('ItemPullRequests', () => {
  it('affiche un badge textuel ouvrant la PR dans GitHub', async () => {
    listItemPullRequests.mockResolvedValue([pull()])
    const wrapper = mount(ItemPullRequests, { props: { itemId: 'item', publicId: 'HS-649' } })
    await flushPromises()

    const link = wrapper.get('a')
    expect(link.text()).toContain('Ouverte')
    expect(link.attributes('href')).toBe('https://github.com/Acme/girdra/pull/12')
    expect(link.attributes('target')).toBe('_blank')
    expect(link.attributes('rel')).toBe('noopener noreferrer')
    wrapper.unmount()
  })

  it('affiche les états fusionnée et brouillon sous forme de texte', async () => {
    listItemPullRequests.mockResolvedValue([
      pull({ number: 13, merged: true, state: 'closed' }),
      pull({ number: 14, draft: true }),
    ])
    const wrapper = mount(ItemPullRequests, { props: { itemId: 'item', publicId: 'HS-649' } })
    await flushPromises()

    expect(wrapper.text()).toContain('Fusionnée')
    expect(wrapper.text()).toContain('Brouillon')
    wrapper.unmount()
  })

  it('explique que Closes est un fallback soumis aux règles Actions', async () => {
    listItemPullRequests.mockResolvedValue([pull({ merged: true, state: 'closed', closing: true })])
    const wrapper = mount(ItemPullRequests, { props: { itemId: 'item', publicId: 'HS-649' } })
    await flushPromises()

    expect(wrapper.text()).toContain('fallback si aucune règle Actions n’est configurée')
    expect(wrapper.text()).not.toContain('a clôturé cet élément')
    wrapper.unmount()
  })

  it('ne rend pas de badge vide sans Pull Request et annonce une erreur de lecture', async () => {
    listItemPullRequests.mockResolvedValue([])
    const empty = mount(ItemPullRequests, { props: { itemId: 'item', publicId: 'HS-649' } })
    await flushPromises()
    expect(empty.find('a').exists()).toBe(false)
    empty.unmount()

    listItemPullRequests.mockRejectedValue(new Error('offline'))
    const failed = mount(ItemPullRequests, { props: { itemId: 'item', publicId: 'HS-649' } })
    await flushPromises()
    expect(failed.get('[role="status"]').text()).toContain('Impossible de charger')
    failed.unmount()
  })
})
