import { flushPromises, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ItemTemplate, OrganizationList } from '@/lib/api'

const mocks = vi.hoisted(() => ({ listOrganizationFields: vi.fn() }))
vi.mock('@/lib/api', () => ({ api: mocks }))
const NewItemDialog = (await import('./NewItemDialog.vue')).default

const list = (statuses: string[]) =>
  ({
    id: 'l1',
    name: 'Building site',
    statuses: statuses.map((name) => ({ id: name, name, color: '', group: 'active' })),
  }) as unknown as OrganizationList
const template: ItemTemplate = {
  id: 't1',
  name: 'Site visit',
  itemType: 'Bug',
  description: 'To prepare',
  body: '',
  defaultStatus: 'in progress',
  fields: [{ name: 'Priority', type: 'select', order: 0, options: [] }],
  relations: [],
  provenance: 'personal',
  version: 2,
}

const mountDialog = (statuses = ['To do', 'In progress']) =>
  mount(NewItemDialog, {
    props: {
      open: true,
      lists: [list(statuses)],
      listId: 'l1',
      types: ['task', 'Bug'],
      templates: [template],
    },
    attachTo: document.body,
  })

beforeEach(() => {
  mocks.listOrganizationFields.mockReset()
  mocks.listOrganizationFields.mockResolvedValue([])
  document.body.innerHTML = ''
})

describe('NewItemDialog with templates', () => {
  it('fills the title, type, description and status from the template, with a preview', async () => {
    const wrapper = mountDialog()
    await chooseField(wrapper, 'Template', 't1')
    await flushPromises()
    const title = document.body.querySelector<HTMLInputElement>('input[required]')!
    expect(title.value).toBe('Site visit')
    const preview = document.body.querySelector('[aria-label="Template preview"]')!
    expect(preview.textContent).toContain('In progress')
    expect(preview.textContent).toContain('To prepare')
    expect(preview.textContent).toContain('missing from the list')
    document.body.querySelector('form')!.dispatchEvent(new Event('submit'))
    expect(wrapper.emitted('submit')![0]![0]).toEqual({
      listId: 'l1',
      type: 'Bug',
      title: 'Site visit',
      description: 'To prepare',
      status: 'In progress',
    })
    wrapper.unmount()
  })

  it('reports a status of the template that the list does not have and does not apply it', async () => {
    const wrapper = mountDialog(['To do'])
    await chooseField(wrapper, 'Template', 't1')
    await flushPromises()
    expect(document.body.textContent).toContain('does not exist in this list')
    document.body.querySelector('form')!.dispatchEvent(new Event('submit'))
    expect(wrapper.emitted('submit')![0]![0]).not.toHaveProperty('status')
    wrapper.unmount()
  })

  it('keeps a title already typed when a template is chosen', async () => {
    const wrapper = mountDialog()
    const title = document.body.querySelector<HTMLInputElement>('input[required]')!
    title.value = 'My title'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    await chooseField(wrapper, 'Template', 't1')
    await flushPromises()
    expect(title.value).toBe('My title')
    wrapper.unmount()
  })
})
