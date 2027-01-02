import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import MultiPicker from './MultiPicker.vue'

const options = Array.from({ length: 40 }, (_, index) => ({
  value: `type-${index}`,
  label: index === 7 ? 'Épique' : `Type ${index}`,
}))
const props = { label: 'Types', emptyHint: 'All types', noOptions: 'None', options }

describe('MultiPicker', () => {
  it('filters by search, ignoring accents, and selects only what is shown', async () => {
    const wrapper = mount(MultiPicker, { props: { ...props, modelValue: [] } })
    expect(wrapper.text()).toContain('All types')
    await wrapper.get('input[type="search"]').setValue('epique')
    expect(wrapper.findAll('input[type="checkbox"]')).toHaveLength(1)
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Select shown')!
      .trigger('click')
    expect(wrapper.emitted('update:modelValue')!.at(-1)).toEqual([['type-7']])
  })

  it('keeps many selected values compact, as chips with a counter', () => {
    const wrapper = mount(MultiPicker, {
      props: { ...props, modelValue: options.slice(0, 12).map((option) => option.value) },
    })
    expect(wrapper.text()).toContain('12 selected')
    expect(wrapper.findAll('[aria-label="Selection"] li')).toHaveLength(7)
    expect(wrapper.text()).toContain('+6')
  })

  it('removes a value from its chip', async () => {
    const wrapper = mount(MultiPicker, { props: { ...props, modelValue: ['type-1', 'type-2'] } })
    await wrapper.get('[aria-label="Remove Type 1"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')!.at(-1)).toEqual([['type-2']])
  })

  it('says so when nothing can be picked', () => {
    const wrapper = mount(MultiPicker, { props: { ...props, options: [], modelValue: [] } })
    expect(wrapper.text()).toContain('None')
    expect(wrapper.find('input').exists()).toBe(false)
  })
})
