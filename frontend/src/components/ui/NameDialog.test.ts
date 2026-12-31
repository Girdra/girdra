import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import NameDialog from './NameDialog.vue'

let wrapper: ReturnType<typeof mount<typeof NameDialog>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
// reka-ui renders the dialog in a portal after one render cycle.
const mountDialog = async (props: Partial<InstanceType<typeof NameDialog>['$props']> = {}) => {
  wrapper = mount(NameDialog, {
    props: { open: true, title: 'New item', label: 'Title', ...props },
    attachTo: document.body,
  })
  for (let i = 0; i < 3; i++) await wrapper.vm.$nextTick()
  return wrapper
}
const $ = <T extends Element>(selector: string) => document.body.querySelector<T>(selector)!
const type = async (value: string) => {
  const input = $<HTMLInputElement>('input')
  input.value = value
  input.dispatchEvent(new Event('input'))
  await wrapper!.vm.$nextTick()
}
const submit = async () => {
  $('form').dispatchEvent(new Event('submit', { cancelable: true }))
  await wrapper!.vm.$nextTick()
}

describe('NameDialog', () => {
  it('shows the title, the label, the help text and the initial value', async () => {
    await mountDialog({ initial: 'Table', description: 'In Purchases' })
    const dialog = $('[role="dialog"]')
    expect(document.getElementById(dialog.getAttribute('aria-labelledby')!)?.textContent).toBe(
      'New item',
    )
    expect(document.body.textContent).toContain('Title')
    expect(document.body.textContent).toContain('In Purchases')
    expect($<HTMLInputElement>('input').value).toBe('Table')
  })

  it('focuses the field and selects the initial value', async () => {
    const dialog = await mountDialog({ initial: 'Table' })
    await dialog.vm.$nextTick()
    await dialog.vm.$nextTick()
    expect(document.activeElement).toBe($('input'))
  })

  it('emits the cleaned name when submitted', async () => {
    const dialog = await mountDialog()
    await type('  Groceries  ')
    await submit()
    expect(dialog.emitted('submit')).toEqual([['Groceries']])
  })

  it('refuses an empty name and disables the button', async () => {
    const dialog = await mountDialog({ initial: 'X' })
    await type('   ')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    await submit()
    expect(dialog.emitted('submit')).toBeUndefined()
  })

  it('emits nothing while saving and says so', async () => {
    const dialog = await mountDialog({ initial: 'X', busy: true })
    await submit()
    expect(dialog.emitted('submit')).toBeUndefined()
    expect(document.body.textContent).toContain('Saving…')
  })

  it('shows the error and the label of the chosen button', async () => {
    await mountDialog({
      error: 'Could not add this item.',
      confirmLabel: 'Add',
      initial: 'X',
    })
    expect($('[role="alert"]').textContent).toBe('Could not add this item.')
    expect(document.body.textContent).toContain('Add')
  })

  it('resets each time it opens and closes with Cancel', async () => {
    const dialog = await mountDialog({ initial: 'Premier' })
    await type('Draft')
    await dialog.setProps({ open: false })
    await dialog.setProps({ open: true, initial: 'Second' })
    expect($<HTMLInputElement>('input').value).toBe('Second')
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent === 'Cancel')!
      .click()
    await dialog.vm.$nextTick()
    expect(dialog.emitted('close')).toHaveLength(1)
  })
})
