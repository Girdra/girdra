import { DOMWrapper, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { describe, expect, it } from 'vitest'
import FieldDialog from './FieldDialog.vue'

const body = () => new DOMWrapper(document.body)

describe('FieldDialog', () => {
  it('creates a text field with its name', async () => {
    const wrapper = mount(FieldDialog, { props: { open: true }, attachTo: document.body })
    await body().get('input[maxlength="60"]').setValue('  Supplier ')
    await body().get('form').trigger('submit')
    expect(wrapper.emitted('submit')![0]).toEqual([{ name: 'Supplier', type: 'text' }])
    wrapper.unmount()
  })

  it('requires at least one option for a choice field and cleans the list', async () => {
    const wrapper = mount(FieldDialog, { props: { open: true }, attachTo: document.body })
    await body().get('input[maxlength="60"]').setValue('Priority')
    await chooseField(wrapper, 'field-type', 'select')
    expect(body().get('[role="alert"]').text()).toContain('at least one option')
    await body().get('form').trigger('submit')
    expect(wrapper.emitted('submit')).toBeUndefined()
    await body().get('textarea').setValue('Low, High\nHigh ;  Urgent')
    await body().get('form').trigger('submit')
    expect(wrapper.emitted('submit')![0]).toEqual([
      { name: 'Priority', type: 'select', options: ['Low', 'High', 'Urgent'] },
    ])
    wrapper.unmount()
  })

  it('shows the error of the server', () => {
    const wrapper = mount(FieldDialog, {
      props: { open: true, error: 'This field already exists.' },
      attachTo: document.body,
    })
    expect(body().text()).toContain('This field already exists.')
    wrapper.unmount()
  })
})
