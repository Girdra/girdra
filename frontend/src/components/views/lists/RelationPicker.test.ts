import { mount, flushPromises } from '@vue/test-utils'
import { fieldOptions } from '@/test/selectField'
import { describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import RelationPicker from './RelationPicker.vue'

describe('RelationPicker', () => {
  it('searches the generic items and selects their identity', async () => {
    vi.spyOn(api, 'listRelationChoices').mockResolvedValue([
      {
        domain: 'item',
        id: 'task-1',
        label: 'Clean the extractor hood',
        available: true,
        archived: false,
      },
    ])
    const wrapper = mount(RelationPicker, {
      props: { value: undefined, label: 'Linked task' },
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
          label: 'Clean the extractor hood',
          available: true,
          archived: false,
        },
      },
    ])
  })

  it('offers no relation to the domains out of scope', () => {
    const wrapper = mount(RelationPicker, { props: { value: undefined, label: 'Linked item' } })
    expect(fieldOptions(wrapper, 'Domain of Linked item').map((option) => option.value)).toEqual([
      'item',
    ])
  })

  it('lets an existing relation be removed with a named action', async () => {
    const wrapper = mount(RelationPicker, {
      props: {
        value: {
          type: 'relation',
          relation: { domain: 'maintenance', id: 'old', label: 'Old one' },
        },
        label: 'Linked task',
      },
    })
    await wrapper.get('button[aria-label="Clear Linked task"]').trigger('click')
    expect(wrapper.emitted('change')?.[0]).toEqual([null])
  })
})
