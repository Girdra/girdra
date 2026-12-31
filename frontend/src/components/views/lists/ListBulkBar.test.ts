import { mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { describe, expect, it } from 'vitest'
import ListBulkBar from './ListBulkBar.vue'

describe('ListBulkBar', () => {
  it('applies a standard priority to the whole selection', async () => {
    const field = {
      id: 'standard:priority:list',
      listId: 'list',
      name: 'Priority',
      type: 'select',
      provenance: 'standard:priority',
      options: ['Urgent', 'High', 'Normal', 'Low'],
      version: 1,
    }
    const wrapper = mount(ListBulkBar, {
      props: { count: 2, statuses: [], types: [], fields: [field] },
    })
    await chooseField(wrapper, 'Field to change for the selection', field.id)
    await chooseField(wrapper, 'New value for Priority', 'Urgent')
    expect(wrapper.find('svg').exists()).toBe(true)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Apply')!
      .trigger('click')
    expect(wrapper.emitted('apply')?.[0]).toEqual([field.id, { type: 'select', option: 'Urgent' }])
  })
})
