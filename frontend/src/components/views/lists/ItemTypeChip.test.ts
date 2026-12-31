import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { resetTaskTypesForTests, useTaskTypes } from '@/composables/useTaskTypes'
import ItemTypeChip from './ItemTypeChip.vue'

afterEach(resetTaskTypesForTests)

describe('ItemTypeChip', () => {
  it('affiche le nom libre d’un type non configuré', () => {
    const wrapper = mount(ItemTypeChip, { props: { name: 'achat' } })
    expect(wrapper.text()).toBe('achat')
    expect(wrapper.classes()).toContain('bg-tag-slate')
  })

  it('prend nom au singulier et couleur de la configuration', () => {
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
