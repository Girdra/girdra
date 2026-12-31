import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Select } from '@/components/ui/select'
import SelectField from './SelectField.vue'

const options = [
  { value: '', label: 'All' },
  { value: 'open', label: 'Open' },
]

describe('SelectField', () => {
  it('shows the chosen option, including the empty value, without a native control', () => {
    const wrapper = mount(SelectField, {
      props: { modelValue: '', options, ariaLabel: 'State' },
    })
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.get('button[aria-label="State"]').text()).toContain('All')
    wrapper.unmount()
  })

  it('returns the empty string for the “all” option and ignores an unchanged value', async () => {
    const wrapper = mount(SelectField, {
      props: { modelValue: 'open', options, ariaLabel: 'State' },
    })
    expect(wrapper.get('button[aria-label="State"]').text()).toContain('Open')
    const root = wrapper.getComponent(Select)
    root.vm.$emit('update:modelValue', '__empty__')
    root.vm.$emit('update:modelValue', 'open')
    expect(wrapper.emitted('update:modelValue')).toEqual([['']])
    wrapper.unmount()
  })

  it('shows the placeholder when the value matches no option', () => {
    const wrapper = mount(SelectField, {
      props: { modelValue: '', options: options.slice(1), placeholder: 'Choose a status' },
    })
    expect(wrapper.text()).toContain('Choose a status')
    wrapper.unmount()
  })
})
