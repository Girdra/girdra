import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DateField from './DateField.vue'

describe('DateField', () => {
  it('displays and selects dates in the order of the region', async () => {
    const wrapper = mount(DateField, {
      props: { modelValue: '2026-12-03', label: 'Due date' },
    })
    expect(wrapper.get('input').element.value).toBe('12/03/2026')

    await wrapper.get('button[aria-label="Open the calendar: Due date"]').trigger('click')
    await wrapper.get('button[aria-label="Thursday, December 3, 2026"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['2026-12-03'])
  })

  it('parses date shortcuts and clears a date', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-02T12:00:00Z'))
    const wrapper = mount(DateField, {
      props: { modelValue: '', label: 'Date' },
    })
    await wrapper.get('input').trigger('focus')
    await wrapper.get('input').setValue('tomorrow')
    await wrapper.get('input').trigger('keydown.enter')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['2026-12-03'])

    await wrapper.get('button[aria-label="Open the calendar: Date"]').trigger('click')
    const clear = wrapper.findAll('button').find((button) => button.text() === 'Clear')
    await clear!.trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([''])
    vi.useRealTimers()
  })

  it('rejects impossible typed dates', async () => {
    const wrapper = mount(DateField, {
      props: { modelValue: '', label: 'Due date' },
    })
    await wrapper.get('input').trigger('focus')
    await wrapper.get('input').setValue('31/02/2026')
    await wrapper.get('input').trigger('keydown.enter')
    expect(wrapper.emitted('invalid')).toHaveLength(1)
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})
