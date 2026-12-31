import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import ListCards from './ListCards.vue'

describe('ListCards', () => {
  it('affiche l’identifiant immuable avant le titre', () => {
    const item: OrganizationItem = {
      id: 'item-1',
      publicId: 'HS-394',
      listId: 'list-1',
      type: 'task',
      title: 'Réparer la fenêtre',
      description: '',
      status: 'À faire',
      order: 1,
      version: 1,
    }
    const wrapper = mount(ListCards, {
      props: { items: [item], columnIds: ['title'] },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    const id = wrapper.get('button[aria-label="Copier l’identifiant HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Réparer la fenêtre') ?? 0,
    )
  })

  it('n’affiche pas de badge de statut sous la carte même si la colonne est sélectionnée', () => {
    const item: OrganizationItem = {
      id: 'item-1',
      listId: 'list-1',
      type: 'task',
      title: 'Réparer la fenêtre',
      description: '',
      status: 'À faire',
      order: 1,
      version: 1,
    }
    const wrapper = mount(ListCards, {
      props: { items: [item], columnIds: ['title', 'status'] },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })

    expect(wrapper.text()).not.toContain('À faire')
  })

  it('ne monte qu’une fenêtre de cartes et affiche la suite à la demande', async () => {
    const items = Array.from({ length: 250 }, (_, index): OrganizationItem => ({
      id: `c${index}`,
      listId: 'list-1',
      type: 'task',
      title: `Carte ${index}`,
      description: '',
      status: 'À faire',
      order: index,
      version: 1,
    }))
    const wrapper = mount(ListCards, {
      props: { items, columnIds: ['title'] },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })

    expect(wrapper.findAll('article')).toHaveLength(100)
    const more = wrapper.get('li.col-span-full button')
    expect(more.text()).toContain('Afficher 150 de plus')

    await more.trigger('click')

    expect(wrapper.findAll('article')).toHaveLength(250)
    expect(wrapper.find('li.col-span-full').exists()).toBe(false)
  })
})
