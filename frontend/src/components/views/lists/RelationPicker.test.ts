import { mount, flushPromises } from '@vue/test-utils'
import { fieldOptions } from '@/test/selectField'
import { describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import RelationPicker from './RelationPicker.vue'

describe('RelationPicker', () => {
  it('recherche les éléments génériques et sélectionne leur identité', async () => {
    vi.spyOn(api, 'listRelationChoices').mockResolvedValue([
      {
        domain: 'item',
        id: 'task-1',
        label: 'Nettoyer la hotte',
        available: true,
        archived: false,
      },
    ])
    const wrapper = mount(RelationPicker, {
      props: { value: undefined, label: 'Tâche associée' },
    })
    await wrapper.get('input[type="search"]').setValue('hotte')
    await flushPromises()
    await wrapper.get('[role="option"]').trigger('click')
    expect(wrapper.emitted('change')?.[0]).toEqual([
      {
        type: 'relation',
        relation: {
          domain: 'item',
          id: 'task-1',
          label: 'Nettoyer la hotte',
          available: true,
          archived: false,
        },
      },
    ])
  })

  it('ne propose pas de relations vers les domaines hors scope', () => {
    const wrapper = mount(RelationPicker, { props: { value: undefined, label: 'Élément lié' } })
    expect(fieldOptions(wrapper, 'Domaine de Élément lié').map((option) => option.value)).toEqual([
      'item',
    ])
  })

  it('permet de retirer une relation existante avec une action nommée', async () => {
    const wrapper = mount(RelationPicker, {
      props: {
        value: {
          type: 'relation',
          relation: { domain: 'maintenance', id: 'old', label: 'Ancienne' },
        },
        label: 'Tâche associée',
      },
    })
    await wrapper.get('button[aria-label="Effacer Tâche associée"]').trigger('click')
    expect(wrapper.emitted('change')?.[0]).toEqual([null])
  })
})
