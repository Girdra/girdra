import { mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { describe, expect, it } from 'vitest'
import ListBulkBar from './ListBulkBar.vue'

describe('ListBulkBar', () => {
  it('applique une priorité standard à toute la sélection', async () => {
    const field = {
      id: 'standard:priority:list',
      listId: 'list',
      name: 'Priorité',
      type: 'select',
      provenance: 'standard:priority',
      options: ['Urgente', 'Haute', 'Normale', 'Basse'],
      version: 1,
    }
    const wrapper = mount(ListBulkBar, {
      props: { count: 2, statuses: [], types: [], fields: [field] },
    })
    await chooseField(wrapper, 'Champ à modifier pour la sélection', field.id)
    await chooseField(wrapper, 'Nouvelle valeur pour Priorité', 'Urgente')
    expect(wrapper.find('svg').exists()).toBe(true)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Appliquer')!
      .trigger('click')
    expect(wrapper.emitted('apply')?.[0]).toEqual([field.id, { type: 'select', option: 'Urgente' }])
  })
})
