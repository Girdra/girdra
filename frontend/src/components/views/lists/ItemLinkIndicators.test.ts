import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { LIST_CONTEXT_KEY, type ListContext } from '@/composables/useListContext'
import type { ItemLinkBadge, OrganizationItem } from '@/lib/api'
import ItemPullRequestBadges from './ItemPullRequestBadges.vue'

const item: OrganizationItem = {
  id: 'a',
  listId: 'l',
  type: 'task',
  title: 'Paint the living room',
  description: '',
  status: 'To do',
  order: 1,
  version: 1,
}

function mountBadges(badge?: ItemLinkBadge) {
  const context = { linkBadgeFor: () => badge, pullRequestsFor: () => [] } as unknown as ListContext
  return mount(ItemPullRequestBadges, {
    props: { item, compact: true },
    global: { provide: { [LIST_CONTEXT_KEY as unknown as string]: context } },
  })
}

describe('ItemLinkIndicators', () => {
  it('shows nothing without an active relation', () => {
    expect(mountBadges({ related: 0, blockedBy: 0, blocking: 0 }).html()).not.toContain(
      'item-link-indicators',
    )
    expect(mountBadges(undefined).find('[data-testid="item-link-indicators"]').exists()).toBe(false)
  })

  it('shows a small yellow icon for a linked item', () => {
    const wrapper = mountBadges({ related: 2, blockedBy: 0, blocking: 0 })
    const icon = wrapper.get('[data-testid="item-link-related"]')
    expect(icon.classes()).toContain('text-fg-related')
    expect(icon.attributes('aria-label')).toBe('Paint the living room: Related to 2 items')
    expect(wrapper.find('[data-testid="item-link-dependency"]').exists()).toBe(false)
  })

  it('shows a small red icon for a blocked or blocking item', () => {
    const wrapper = mountBadges({ related: 1, blockedBy: 1, blocking: 2 })
    const icon = wrapper.get('[data-testid="item-link-dependency"]')
    expect(icon.classes()).toContain('text-fg-danger')
    expect(icon.attributes('title')).toBe('Blocked by 1 open item · Blocks 2 items')
    expect(wrapper.find('[data-testid="item-link-related"]').exists()).toBe(true)
  })
})
