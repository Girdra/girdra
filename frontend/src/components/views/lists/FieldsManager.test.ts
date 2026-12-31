import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import FieldsManager from './FieldsManager.vue'

const fields = [
  {
    id: 'priority',
    listId: 'list',
    name: 'Priorité',
    type: 'select',
    options: ['Basse', 'Haute'],
    order: 1,
    version: 1,
  },
  {
    id: 'archived',
    listId: 'list',
    name: 'Ancien champ',
    type: 'text',
    order: 2,
    version: 2,
    archivedAt: '2026-01-01T00:00:00Z',
  },
]

describe('FieldsManager', () => {
  it('présente les champs actifs et archivés dans les réglages en lecture seule', () => {
    const wrapper = mount(FieldsManager, {
      props: { listId: 'list', fields, readonly: true },
      global: { stubs: { FieldDialog: true } },
    })

    expect(wrapper.text()).toContain('Priorité')
    expect(wrapper.text()).toContain('Ancien champ')
    expect(wrapper.text()).toContain('Archivé')
    expect(wrapper.find('button').exists()).toBe(false)
  })
})
