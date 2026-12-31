import { flushPromises, mount } from '@vue/test-utils'
import { chooseField, fieldBy } from '@/test/selectField'
import { describe, expect, it } from 'vitest'
import type { ListStatus } from '@/lib/api'
import StatusesEditor from './StatusesEditor.vue'

const statuses: ListStatus[] = [
  { id: '1', name: 'To do', color: 'gray', group: 'active' },
  { id: '2', name: 'Done', color: 'green', group: 'done' },
]

describe('StatusesEditor', () => {
  it('saves nothing until something changes', () => {
    const wrapper = mount(StatusesEditor, { props: { statuses } })
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
  })

  it('renames, reorders, adds then saves and keeps the ids', async () => {
    const wrapper = mount(StatusesEditor, { props: { statuses } })
    await wrapper.get('input[aria-label="Name of status 1"]').setValue('Idea')
    await wrapper.get('button[aria-label="Move Idea down"]').trigger('click')
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('Add a status'))!
      .trigger('click')
    await wrapper.get('form').trigger('submit')
    const [saved] = wrapper.emitted('save')![0] as [Array<Record<string, unknown>>]
    expect(saved).toHaveLength(3)
    expect(saved.map((s) => s.name)).toEqual(['Done', 'Idea', 'Status 3'])
    expect(saved[1]).toMatchObject({ id: '1', color: 'gray' })
    expect(saved[2]).not.toHaveProperty('id')
  })

  it('refuses an empty name, a duplicate and the lack of an active status', async () => {
    const wrapper = mount(StatusesEditor, { props: { statuses } })
    await wrapper.get('input[aria-label="Name of status 1"]').setValue(' ')
    expect(wrapper.get('[role="alert"]').text()).toContain('needs a name')
    await wrapper.get('input[aria-label="Name of status 1"]').setValue('done')
    expect(wrapper.get('[role="alert"]').text()).toContain('have the same name')
    await wrapper.get('input[aria-label="Name of status 1"]').setValue('Other')
    await chooseField(wrapper, 'Meaning of Other', 'done')
    expect(wrapper.get('[role="alert"]').text()).toContain('Active')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('save')).toBeUndefined()
  })

  it('offers and applies a set saved from another list', async () => {
    const wrapper = mount(StatusesEditor, {
      attachTo: document.body,
      props: {
        statuses,
        statusSets: [],
        otherStatusSets: [
          {
            listId: 'other',
            listName: 'Project',
            set: {
              id: 'set-1',
              name: 'Kanban',
              statuses: [
                { id: 'a', name: 'Idea', color: 'gray', group: 'active' },
                { id: 'b', name: 'completed', color: 'green', group: 'done' },
              ],
            },
          },
        ],
      },
    })
    expect(fieldBy(wrapper, 'Saved status set').props('options')).toContainEqual({
      value: 'other:set-1',
      label: 'Kanban (Project)',
    })
    await chooseField(wrapper, 'Saved status set', 'other:set-1')
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('Apply with mapping'))!
      .trigger('click')
    await flushPromises()
    // The mapping dialog is rendered in a portal, outside the component.
    const apply = [...document.body.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Apply the set'),
    )!
    apply.click()
    await flushPromises()
    const [applied, sets, mapping] = wrapper.emitted('save')![0] as [
      Array<Record<string, unknown>>,
      unknown[],
      Record<string, string>,
    ]
    expect(applied.map((s) => s.name)).toEqual(['Idea', 'completed'])
    // The set of another list is not copied into this one.
    expect(sets).toEqual([])
    // Same name first, otherwise same meaning.
    expect(mapping).toEqual({ 'To do': 'Idea', Done: 'completed' })
    wrapper.unmount()
  })
})
