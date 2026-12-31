import { flushPromises, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { describe, expect, it } from 'vitest'
import type { OrganizationField } from '@/lib/api'
import FieldCell from './FieldCell.vue'

const field = (type: string, extra: Partial<OrganizationField> = {}): OrganizationField => ({
  id: 'f1',
  listId: 'l1',
  name: 'Budget',
  type,
  version: 1,
  ...extra,
})

describe('FieldCell', () => {
  it('reads an amount in euros and converts it to cents', async () => {
    const wrapper = mount(FieldCell, {
      props: { field: field('amount'), value: undefined, itemLabel: 'Painting' },
    })
    await wrapper.get('[aria-label="Budget of Painting: . Edit"]').trigger('click')
    const input = wrapper.get('input[aria-label="Budget of Painting"]')
    await input.setValue('1,250.5')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('change')![0]).toEqual([{ type: 'amount', amount: 125050 }])
  })

  it('refuses a value it does not understand without saving anything', async () => {
    const wrapper = mount(FieldCell, {
      props: { field: field('number'), value: undefined, itemLabel: 'Painting' },
    })
    await wrapper.get('[aria-label="Budget of Painting: . Edit"]').trigger('click')
    const input = wrapper.get('input[aria-label="Budget of Painting"]')
    await input.setValue('a lot')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('change')).toBeUndefined()
    expect(wrapper.emitted('invalid')![0]![0]).toContain('Budget')
  })

  it('clears a text value when the input is emptied', async () => {
    const wrapper = mount(FieldCell, {
      props: {
        field: field('text'),
        value: { type: 'text', text: 'Wood' },
        itemLabel: 'Painting',
      },
    })
    await wrapper.get('[aria-label^="Budget of Painting: Wood"]').trigger('click')
    const input = wrapper.get('input[aria-label="Budget of Painting"]')
    await input.setValue('')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('change')![0]).toEqual([null])
  })

  it('checks, chooses and dates', async () => {
    const checkbox = mount(FieldCell, {
      props: { field: field('checkbox'), value: undefined, itemLabel: 'X' },
    })
    await checkbox.get('input[type="checkbox"]').setValue(true)
    expect(checkbox.emitted('change')![0]).toEqual([{ type: 'checkbox', checkbox: true }])
    await checkbox.get('input[type="checkbox"]').setValue(false)
    expect(checkbox.emitted('change')![1]).toEqual([null])

    const select = mount(FieldCell, {
      props: {
        field: field('select', { options: ['Low', 'High'] }),
        value: undefined,
        itemLabel: 'X',
      },
    })
    await chooseField(select, 'Budget of X', 'High')
    expect(select.emitted('change')![0]).toEqual([{ type: 'select', option: 'High' }])

    const date = mount(FieldCell, {
      props: { field: field('date'), value: undefined, itemLabel: 'X' },
    })
    await date.get('input').setValue('11/02/2026')
    await date.get('input').trigger('keydown.enter')
    expect(date.emitted('change')![0]).toEqual([{ type: 'date', date: '2026-11-02T00:00:00Z' }])
  })

  it('shows and changes a standard priority with its colored indicator', async () => {
    const wrapper = mount(FieldCell, {
      props: {
        field: field('select', {
          name: 'Priority',
          provenance: 'standard:priority',
          options: ['Urgent', 'High', 'Normal', 'Low'],
        }),
        value: { type: 'select', option: 'Urgent' },
        itemLabel: 'Repair',
      },
    })

    expect(wrapper.text()).toContain('Urgent')
    expect(wrapper.find('svg').exists()).toBe(true)
    await chooseField(wrapper, 'Priority of Repair', 'High')
    expect(wrapper.emitted('change')![0]).toEqual([{ type: 'select', option: 'High' }])
  })

  it('selects several values and lets them be removed', async () => {
    const wrapper = mount(FieldCell, {
      props: {
        field: field('multi-select', { options: ['Wood', 'Metal'] }),
        value: { type: 'multi-select', options: ['Wood'] },
        itemLabel: 'Door',
      },
      attachTo: document.body,
    })
    await wrapper.get('button[aria-label="Budget of Door"]').trigger('click')
    await flushPromises()
    const choices = [...document.querySelectorAll<HTMLButtonElement>('[role="checkbox"]')]
    const metal = choices.find((choice) => choice.textContent?.includes('Metal'))
    if (!metal) throw new Error('Missing option')
    metal.click()
    expect(wrapper.emitted('change')?.at(-1)).toEqual([
      { type: 'multi-select', options: ['Wood', 'Metal'] },
    ])
    await wrapper.setProps({ value: { type: 'multi-select', options: ['Wood', 'Metal'] } })
    metal.click()
    expect(wrapper.emitted('change')?.at(-1)).toEqual([{ type: 'multi-select', options: ['Wood'] }])
    wrapper.unmount()
  })

  it('stays read-only for an item linked to a resource', () => {
    const wrapper = mount(FieldCell, {
      props: { field: field('checkbox'), value: undefined, itemLabel: 'X', readonly: true },
    })
    expect(wrapper.get('input').attributes('disabled')).toBeDefined()
  })
})
