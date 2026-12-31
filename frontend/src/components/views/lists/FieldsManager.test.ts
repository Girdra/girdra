import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import FieldsManager from './FieldsManager.vue'

const fields = [
  {
    id: 'priority',
    listId: 'list',
    name: 'Priority',
    type: 'select',
    options: ['Low', 'High'],
    order: 1,
    version: 1,
  },
  {
    id: 'archived',
    listId: 'list',
    name: 'Old field',
    type: 'text',
    order: 2,
    version: 2,
    archivedAt: '2026-01-01T00:00:00Z',
  },
]

describe('FieldsManager', () => {
  it('shows the active and archived fields in the read-only settings', () => {
    const wrapper = mount(FieldsManager, {
      props: { listId: 'list', fields, readonly: true },
      global: { stubs: { FieldDialog: true } },
    })

    expect(wrapper.text()).toContain('Priority')
    expect(wrapper.text()).toContain('Old field')
    expect(wrapper.text()).toContain('Archived')
    expect(wrapper.find('button').exists()).toBe(false)
  })
})
