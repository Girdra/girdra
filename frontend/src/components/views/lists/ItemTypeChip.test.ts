import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { resetTaskTypesForTests, useTaskTypes } from '@/composables/useTaskTypes'
import ItemTypeChip from './ItemTypeChip.vue'

afterEach(resetTaskTypesForTests)

describe('ItemTypeChip', () => {
  it('shows the free name of a type that is not configured', () => {
    const wrapper = mount(ItemTypeChip, { props: { name: 'achat' } })
    expect(wrapper.text()).toBe('achat')
    expect(wrapper.classes()).toContain('bg-tag-slate')
  })

  it('takes the singular name and the color of the configuration', () => {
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
        fields: [],
        defaultForLists: false,
        active: true,
        version: 1,
      },
    ]
    const wrapper = mount(ItemTypeChip, { props: { name: 'BUG' } })
    expect(wrapper.text()).toBe('Bug')
    expect(wrapper.classes()).toContain('bg-tag-red')
  })
})
