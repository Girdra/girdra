import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { Checklist } from '@/lib/api'
import ItemChecklists from './ItemChecklists.vue'

const initial = (): Checklist[] => [
  {
    id: 'c1',
    name: 'Boiler',
    entries: [
      { id: 'e1', text: 'Purger', checked: true },
      { id: 'e2', text: 'Filter', checked: false },
    ],
  },
]

const mountChecklists = (checklists = initial(), props: Record<string, unknown> = {}) =>
  mount(ItemChecklists, {
    props: {
      modelValue: checklists,
      'onUpdate:modelValue': (value: Checklist[]) => wrapper.setProps({ modelValue: value }),
      ...props,
    },
  })
let wrapper: ReturnType<typeof mountChecklists>

const last = () => wrapper.emitted('update:modelValue')!.at(-1)![0] as Checklist[]

describe('ItemChecklists', () => {
  it('shows the progress and adds a line with Enter', async () => {
    wrapper = mountChecklists()
    expect(wrapper.text()).toContain('1/2')
    const input = wrapper.get('input[aria-label="New line in Boiler"]')
    await input.setValue('Joint')
    await input.trigger('keydown', { key: 'Enter' })
    expect(last()[0]!.entries.map((entry) => entry.text)).toEqual(['Purger', 'Filter', 'Joint'])
    expect(last()[0]!.entries[2]!.id).not.toBe('')
    expect(wrapper.text()).toContain('1/3')
  })

  it('reorders with Alt+↓ and the buttons', async () => {
    wrapper = mountChecklists()
    await wrapper.get('input[aria-label="Line Purger"]').trigger('keydown', {
      key: 'ArrowDown',
      altKey: true,
    })
    expect(last()[0]!.entries.map((entry) => entry.id)).toEqual(['e2', 'e1'])
    await wrapper.get('button[aria-label="Move Filter down"]').trigger('click')
    expect(last()[0]!.entries.map((entry) => entry.id)).toEqual(['e1', 'e2'])
  })

  it('removes the converted line only after the creation is confirmed', async () => {
    const convertToSubitem = async () => true
    wrapper = mountChecklists(initial(), { convertToSubitem })
    await wrapper.get('button[aria-label="Convert Filter to a sub-item"]').trigger('click')
    expect(last()[0]!.entries.map((entry) => entry.id)).toEqual(['e1'])
  })

  it('keeps the line when the creation of the sub-item fails', async () => {
    const convertToSubitem = async () => false
    wrapper = mountChecklists(initial(), { convertToSubitem })
    await wrapper.get('button[aria-label="Convert Filter to a sub-item"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect((wrapper.get('input[aria-label="Line Filter"]').element as HTMLInputElement).value).toBe(
      'Filter',
    )
  })

  it('adds a named checklist', async () => {
    wrapper = mountChecklists([])
    await wrapper.get('button').trigger('click')
    expect(last()).toHaveLength(1)
    expect(last()[0]!.name).toBe('Checklist')
  })

  it('stays read-only without editing controls', () => {
    wrapper = mountChecklists(initial(), { readonly: true })
    expect(wrapper.find('input[aria-label="New line in Boiler"]').exists()).toBe(false)
    expect(wrapper.find('button[aria-label="Delete Purger"]').exists()).toBe(false)
  })

  it('offers neither a box nor a conversion in a template', () => {
    wrapper = mountChecklists(initial(), {
      template: true,
      convertToSubitem: async () => true,
    })
    expect(wrapper.find('[aria-label="Check Purger"]').exists()).toBe(false)
    expect(wrapper.find('button[aria-label="Convert Purger to a sub-item"]').exists()).toBe(false)
  })
})
