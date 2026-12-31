import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { SavedView } from '@/lib/api'
import AddViewModal from './AddViewModal.vue'

let wrapper: ReturnType<typeof mount<typeof AddViewModal>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
const mountModal = async (open = true, templates: SavedView[] = []) => {
  wrapper = mount(AddViewModal, { props: { open: false, templates }, attachTo: document.body })
  await wrapper.setProps({ open })
  return wrapper
}
const $ = <T extends Element>(selector: string) => document.body.querySelector<T>(selector)!

describe('AddViewModal', () => {
  it('offers the view templates and creates the view from the chosen one', async () => {
    const template: SavedView = {
      id: 'tpl',
      ownerId: 'o',
      name: 'Board · Girdra',
      domain: 'follow_up_list',
      filters: {},
      sort: '',
      groupBy: '',
      density: 'confortable',
      version: 1,
      location: { level: 'template' },
      configuration: {
        kind: 'board',
        listIds: ['girdra'],
        columns: [],
        filters: [],
        sorts: [],
        density: 'comfortable',
      },
    }
    await mountModal(true, [template])
    expect(document.body.textContent).toContain('From a template')
    expect(document.body.textContent).toContain('Template · Board')
    const radio = $<HTMLInputElement>('input[value="template:tpl"]')
    radio.checked = true
    radio.dispatchEvent(new Event('change'))
    await wrapper!.vm.$nextTick()
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Board · Girdra')
    $('form').dispatchEvent(new Event('submit', { cancelable: true }))
    expect(wrapper!.emitted('createFromTemplate')).toEqual([['tpl', 'Board · Girdra', true]])
    expect(wrapper!.emitted('create')).toBeUndefined()
    $<HTMLButtonElement>('button[aria-label="Delete the template Board · Girdra"]').click()
    expect(wrapper!.emitted('removeTemplate')).toEqual([['tpl']])
  })

  it('shows the templates section even when empty and lets the current view be saved', async () => {
    await mountModal()
    expect(document.body.textContent).toContain('From a template')
    expect(document.body.textContent).toContain('No templates yet')
    const save = [...document.body.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Save the current view as a template'),
    )
    save!.click()
    expect(wrapper!.emitted('saveCurrentAsTemplate')).toEqual([[]])
    expect(wrapper!.emitted('create')).toBeUndefined()
  })

  it('offers the view types, with List selected and pinned', async () => {
    await mountModal()
    const labels = [...document.body.querySelectorAll('[role="radiogroup"] label')].map(
      (label) => label.textContent,
    )
    expect(labels).toHaveLength(5)
    expect(labels.join(' ')).toContain('Calendar')
    expect($<HTMLInputElement>('input[value="list"]').checked).toBe(true)
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('List')
    expect($<HTMLInputElement>('input[type="checkbox"]').checked).toBe(true)
  })

  it('filters the types by search and tells when there is no result', async () => {
    await mountModal()
    const search = $<HTMLInputElement>('input[type="search"]')
    search.value = 'calend'
    search.dispatchEvent(new Event('input'))
    await wrapper!.vm.$nextTick()
    expect(document.body.querySelectorAll('[role="radiogroup"] label')).toHaveLength(1)
    search.value = 'zzz'
    search.dispatchEvent(new Event('input'))
    await wrapper!.vm.$nextTick()
    expect(document.body.textContent).toContain('No type of view matches')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
  })

  it('names the view after its type until the name is changed', async () => {
    await mountModal()
    const radio = $<HTMLInputElement>('input[value="table"]')
    radio.checked = true
    radio.dispatchEvent(new Event('change'))
    await wrapper!.vm.$nextTick()
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Table')
    const name = $<HTMLInputElement>('input[maxlength="80"]')
    name.value = 'My purchases'
    name.dispatchEvent(new Event('input'))
    const cards = $<HTMLInputElement>('input[value="cards"]')
    cards.checked = true
    cards.dispatchEvent(new Event('change'))
    await wrapper!.vm.$nextTick()
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('My purchases')
  })

  it('creates the view with its name, its type and the pin option', async () => {
    await mountModal()
    const radio = $<HTMLInputElement>('input[value="calendar"]')
    radio.checked = true
    radio.dispatchEvent(new Event('change'))
    const pin = $<HTMLInputElement>('input[type="checkbox"]')
    pin.checked = false
    pin.dispatchEvent(new Event('change'))
    const name = $<HTMLInputElement>('input[maxlength="80"]')
    name.value = '  Due dates '
    name.dispatchEvent(new Event('input'))
    await wrapper!.vm.$nextTick()
    $('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await wrapper!.vm.$nextTick()
    expect(wrapper!.emitted('create')).toEqual([['Due dates', 'calendar', false]])
  })

  it('disables the button while saving and without a name', async () => {
    await mountModal()
    const name = $<HTMLInputElement>('input[maxlength="80"]')
    name.value = ' '
    name.dispatchEvent(new Event('input'))
    await wrapper!.vm.$nextTick()
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    await wrapper!.setProps({ busy: true })
    expect(document.body.textContent).toContain('Adding…')
  })

  it('resets the form each time it opens', async () => {
    await mountModal()
    const name = $<HTMLInputElement>('input[maxlength="80"]')
    name.value = 'Draft'
    name.dispatchEvent(new Event('input'))
    await wrapper!.setProps({ open: false })
    await wrapper!.setProps({ open: true })
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('List')
  })
})
