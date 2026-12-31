import { flushPromises, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetItemTemplatesForTests } from '@/composables/useItemTemplates'
import { resetTaskTypesForTests } from '@/composables/useTaskTypes'
import type { ItemTemplate } from '@/lib/api'
import ItemTemplatesView from './ItemTemplatesView.vue'

const mocks = vi.hoisted(() => ({
  listItemTemplates: vi.fn(),
  createItemTemplate: vi.fn(),
  saveItemTemplate: vi.fn(),
  archiveItemTemplate: vi.fn(),
  restoreItemTemplate: vi.fn(),
  listTaskTypes: vi.fn(),
}))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  },
  api: mocks,
}))

const template = (name: string, extra: Partial<ItemTemplate> = {}): ItemTemplate => ({
  id: name,
  name,
  itemType: 'task',
  description: '',
  body: '',
  defaultStatus: '',
  fields: [],
  relations: [],
  provenance: 'personal',
  version: 1,
  ...extra,
})
const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const mountView = async () => {
  const wrapper = mount(ItemTemplatesView, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  })
  await settle()
  return wrapper
}
const dialog = () => document.body.querySelector('[role="dialog"]')

beforeEach(() => {
  resetItemTemplatesForTests()
  resetTaskTypesForTests()
  for (const mock of Object.values(mocks)) mock.mockReset()
  mocks.listTaskTypes.mockResolvedValue([])
})
afterEach(() => {
  document.body.innerHTML = ''
})

describe('Settings › Item templates', () => {
  it('lists the templates with their version and origin', async () => {
    mocks.listItemTemplates.mockResolvedValue([
      template('Visit', { version: 3, defaultStatus: 'In progress' }),
    ])
    const wrapper = await mountView()
    const row = wrapper.get('ul[aria-label="Item templates"] > li')
    expect(row.text()).toContain('version 3')
    expect(row.text()).toContain('Personal')
    expect(row.text()).toContain('status In progress')
    wrapper.unmount()
  })

  it('explains the empty state and offers to create a template', async () => {
    mocks.listItemTemplates.mockResolvedValue([])
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('No templates')
    expect(wrapper.text()).toContain('Save as a template')
    wrapper.unmount()
  })

  it('creates a template with a choice field', async () => {
    mocks.listItemTemplates.mockResolvedValue([])
    mocks.createItemTemplate.mockImplementation(async (input) => template(input.name, input))
    const wrapper = await mountView()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('New template'))!
      .trigger('click')
    await settle()
    const name = dialog()!.querySelector('input[maxlength="120"]') as HTMLInputElement
    name.value = 'Visit'
    name.dispatchEvent(new Event('input', { bubbles: true }))
    ;[...dialog()!.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('Add a field'))!
      .click()
    await settle()
    const fieldName = dialog()!.querySelector(
      'input[aria-label="Name of field 1"]',
    ) as HTMLInputElement
    fieldName.value = 'Priority'
    fieldName.dispatchEvent(new Event('input', { bubbles: true }))
    await chooseField(wrapper, 'Type of field 1', 'select')
    await settle()
    const options = dialog()!.querySelector(
      'input[aria-label="Options of field 1"]',
    ) as HTMLInputElement
    options.value = 'High, Low'
    options.dispatchEvent(new Event('input', { bubbles: true }))
    ;(dialog()!.querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { cancelable: true }),
    )
    await settle()
    expect(mocks.createItemTemplate).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Visit',
        fields: [{ name: 'Priority', type: 'select', order: 0, options: ['High', 'Low'] }],
      }),
    )
    expect(dialog()).toBeNull()
    wrapper.unmount()
  })

  it('announces the next version when a template is edited', async () => {
    mocks.listItemTemplates.mockResolvedValue([template('Visit', { version: 2 })])
    const wrapper = await mountView()
    await wrapper.get('button[aria-label="Edit Visit"]').trigger('click')
    await settle()
    expect(dialog()!.textContent).toContain('creates version 3')
    wrapper.unmount()
  })

  it('duplicates, archives then restores', async () => {
    mocks.listItemTemplates.mockResolvedValue([template('Visit')])
    mocks.createItemTemplate.mockImplementation(async (input) => template(input.name))
    mocks.archiveItemTemplate.mockResolvedValue(template('Visit', { archivedAt: 'x', version: 2 }))
    mocks.restoreItemTemplate.mockResolvedValue(template('Visit', { version: 3 }))
    const wrapper = await mountView()
    await wrapper.get('button[aria-label="Duplicate Visit"]').trigger('click')
    await settle()
    expect(mocks.createItemTemplate).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'Visit (copy)' }),
    )
    expect(wrapper.findAll('ul[aria-label="Item templates"] > li')).toHaveLength(2)
    await wrapper.get('button[aria-label="Archive Visit"]').trigger('click')
    await settle()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Show the archived templates'))!
      .trigger('click')
    await wrapper.get('button[aria-label="Restore Visit"]').trigger('click')
    await settle()
    expect(wrapper.findAll('ul[aria-label="Item templates"] > li')).toHaveLength(2)
    wrapper.unmount()
  })
})
