import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import ListCards from './ListCards.vue'

describe('ListCards', () => {
  it('shows the immutable id before the title', () => {
    const item: OrganizationItem = {
      id: 'item-1',
      publicId: 'HS-394',
      listId: 'list-1',
      type: 'task',
      title: 'Fix the window',
      description: '',
      status: 'To do',
      order: 1,
      version: 1,
    }
    const wrapper = mount(ListCards, {
      props: { items: [item], columnIds: ['title'] },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    const id = wrapper.get('button[aria-label="Copy the ID HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Fix the window') ?? 0,
    )
  })

  it('shows no status badge under the card even when the column is selected', () => {
    const item: OrganizationItem = {
      id: 'item-1',
      listId: 'list-1',
      type: 'task',
      title: 'Fix the window',
      description: '',
      status: 'To do',
      order: 1,
      version: 1,
    }
    const wrapper = mount(ListCards, {
      props: { items: [item], columnIds: ['title', 'status'] },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })

    expect(wrapper.text()).not.toContain('To do')
  })

  it('mounts only a window of cards and shows the rest on demand', async () => {
    const items = Array.from({ length: 250 }, (_, index): OrganizationItem => ({
      id: `c${index}`,
      listId: 'list-1',
      type: 'task',
      title: `Carte ${index}`,
      description: '',
      status: 'To do',
      order: index,
      version: 1,
    }))
    const wrapper = mount(ListCards, {
      props: { items, columnIds: ['title'] },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })

    expect(wrapper.findAll('article')).toHaveLength(100)
    const more = wrapper.get('li.col-span-full button')
    expect(more.text()).toContain('Show 150 more')

    await more.trigger('click')

    expect(wrapper.findAll('article')).toHaveLength(250)
    expect(wrapper.find('li.col-span-full').exists()).toBe(false)
  })
})
