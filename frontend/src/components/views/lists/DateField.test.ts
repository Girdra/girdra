import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DateField from './DateField.vue'

describe('DateField', () => {
  it('displays and selects dates in French day/month/year format', async () => {
    const wrapper = mount(DateField, {
      props: { modelValue: '2026-12-03', label: 'Échéance' },
    })
    expect(wrapper.get('input').element.value).toBe('03/12/2026')

    await wrapper.get('button[aria-label="Ouvrir le calendrier : Échéance"]').trigger('click')
    await wrapper.get('button[aria-label="jeudi 3 décembre 2026"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['2026-12-03'])
  })

  it('parses French date shortcuts and clears a date', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-02T12:00:00Z'))
    const wrapper = mount(DateField, {
      props: { modelValue: '', label: 'Date' },
    })
    await wrapper.get('input').trigger('focus')
    await wrapper.get('input').setValue('demain')
    await wrapper.get('input').trigger('keydown.enter')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['2026-12-03'])

    await wrapper.get('button[aria-label="Ouvrir le calendrier : Date"]').trigger('click')
    const clear = wrapper.findAll('button').find((button) => button.text() === 'Effacer')
    await clear!.trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([''])
    vi.useRealTimers()
  })

  it('rejects impossible typed dates', async () => {
    const wrapper = mount(DateField, {
      props: { modelValue: '', label: 'Échéance' },
    })
    await wrapper.get('input').trigger('focus')
    await wrapper.get('input').setValue('31/02/2026')
    await wrapper.get('input').trigger('keydown.enter')
    expect(wrapper.emitted('invalid')).toHaveLength(1)
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})
