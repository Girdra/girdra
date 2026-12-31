import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SelectField from '@/components/ds/SelectField.vue'
import { resetTaskTypesForTests } from '@/composables/useTaskTypes'
import type { TaskType } from '@/lib/api'
import TaskTypesView from './TaskTypesView.vue'

const mocks = vi.hoisted(() => ({
  listTaskTypes: vi.fn(),
  createTaskType: vi.fn(),
  saveTaskType: vi.fn(),
  archiveTaskType: vi.fn(),
  replaceBaseTaskType: vi.fn(),
  retireTaskType: vi.fn(),
  restoreTaskType: vi.fn(),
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

const type = (name: string, order: number, extra: Partial<TaskType> = {}): TaskType => ({
  id: name,
  name,
  singularName: name,
  pluralName: `${name}s`,
  icon: 'bug',
  color: 'red',
  description: '',
  order,
  statuses: [],
  fields: [],
  defaultForLists: false,
  active: true,
  version: 1,
  ...extra,
})

const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const mountView = async () => {
  const wrapper = mount(TaskTypesView, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  })
  await settle()
  return wrapper
}
const dialog = () => document.body.querySelector('[role="dialog"]')

beforeEach(() => {
  resetTaskTypesForTests()
  for (const mock of Object.values(mocks)) mock.mockReset()
})
afterEach(() => {
  document.body.innerHTML = ''
})

describe('Settings › Item types', () => {
  it('lists the types in order with their summary', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 2, {
        description: 'A defect',
        statuses: ['In progress'],
        fields: ['Severity'],
        defaultForLists: true,
      }),
      type('Task', 1),
    ])
    const wrapper = await mountView()
    const rows = wrapper.findAll('ul[aria-label="Item types"] > li')
    expect(rows.map((row) => row.get('p').text().split(' ')[0])).toEqual(['Task', 'Bug'])
    expect(rows[1]!.text()).toContain('default')
    expect(rows[1]!.text()).toContain('status In progress')
    expect(rows[1]!.text()).toContain('1 field')
    wrapper.unmount()
  })

  it('can still be displayed when the API returns missing arrays', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 1, {
        statuses: null as unknown as string[],
        fields: null as unknown as string[],
      }),
    ])
    const wrapper = await mountView()
    expect(wrapper.get('ul[aria-label="Item types"]').text()).toContain('Bug')
    wrapper.unmount()
  })

  it('offers the common types when nothing is configured', async () => {
    mocks.listTaskTypes.mockResolvedValue([])
    mocks.createTaskType.mockImplementation(async (input) => type(input.name, input.order ?? 1))
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('No item types')
    // The text must not announce a number other than the four types on offer.
    expect(wrapper.text()).not.toContain('three types')
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Add Task, Bug, User Story and Idea'))!
      .trigger('click')
    await settle()
    expect(mocks.createTaskType).toHaveBeenCalledTimes(4)
    expect(wrapper.findAll('ul[aria-label="Item types"] > li')).toHaveLength(4)
    wrapper.unmount()
  })

  it('creates a type from the dialog, with a preview', async () => {
    mocks.listTaskTypes.mockResolvedValue([type('Task', 1)])
    mocks.createTaskType.mockImplementation(async (input) => type(input.name, 2, input))
    const wrapper = await mountView()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('New type'))!
      .trigger('click')
    await settle()
    const name = dialog()!.querySelector('input[maxlength="60"]') as HTMLInputElement
    name.value = 'Milestone'
    name.dispatchEvent(new Event('input', { bubbles: true }))
    await settle()
    expect(dialog()!.textContent).toContain('Preview')
    expect(dialog()!.querySelector('[aria-live="polite"]')!.textContent).toContain('Milestone')
    ;(dialog()!.querySelector('button[aria-label="Milestone"]') as HTMLButtonElement).click()
    ;(dialog()!.querySelector('input[type="radio"][value="green"]') as HTMLInputElement).click()
    await settle()
    ;(dialog()!.querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { cancelable: true }),
    )
    await settle()
    expect(mocks.createTaskType).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Milestone',
        singularName: 'Milestone',
        pluralName: 'Milestone',
        icon: 'rocket',
        color: 'green',
        defaultForLists: false,
        active: true,
      }),
    )
    expect(wrapper.text()).toContain('Milestone')
    expect(dialog()).toBeNull()
    wrapper.unmount()
  })

  it('edits a type with its current values filled in', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 1, {
        pluralName: 'Defects',
        statuses: ['In progress'],
        fields: ['Severity', 'Browser'],
      }),
    ])
    mocks.saveTaskType.mockImplementation(async (current, changes) => ({
      ...current,
      ...changes,
      version: 2,
    }))
    const wrapper = await mountView()
    await wrapper.get('button[aria-label="Edit Bug"]').trigger('click')
    await settle()
    const field = (label: string) =>
      [...dialog()!.querySelectorAll('label')]
        .find((entry) => entry.textContent?.includes(label))!
        .querySelector('input,textarea') as HTMLInputElement
    expect(field('Plural name').value).toBe('Defects')
    expect(field('Default status').value).toBe('In progress')
    expect(field('Related fields').value).toBe('Severity, Browser')
    field('Description').value = 'A defect to fix'
    field('Description').dispatchEvent(new Event('input', { bubbles: true }))
    ;(dialog()!.querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { cancelable: true }),
    )
    await settle()
    expect(mocks.saveTaskType).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'Bug' }),
      expect.objectContaining({
        name: 'Bug',
        description: 'A defect to fix',
        fields: ['Severity', 'Browser'],
        statuses: ['In progress'],
      }),
    )
    wrapper.unmount()
  })

  it('moves a type to a target then restores it from the archived types', async () => {
    const source = type('Bug', 1, { defaultForLists: true })
    const target = type('Task', 2)
    const retiredSource = type('Bug', 1, {
      archivedAt: '2026-10-01T00:00:00Z',
      version: 2,
      defaultForLists: false,
    })
    mocks.listTaskTypes
      .mockResolvedValueOnce([source, target])
      .mockResolvedValueOnce([retiredSource, { ...target, defaultForLists: true, version: 2 }])
    mocks.retireTaskType.mockResolvedValue(retiredSource)
    mocks.restoreTaskType.mockResolvedValue(type('Bug', 1, { version: 3, defaultForLists: false }))
    const wrapper = await mountView()
    await wrapper.get('button[aria-label="Remove Bug"]').trigger('click')
    await settle()
    const replacement = wrapper
      .findAllComponents(SelectField)
      .find((field) => field.props('ariaLabel') === 'Replacement type')!
    expect(replacement.props('options')).toContainEqual({ value: 'Task', label: 'Task' })
    replacement.vm.$emit('update:modelValue', 'Task')
    await settle()
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('Transfer and remove'))!
      .click()
    await settle()
    expect(mocks.retireTaskType).toHaveBeenCalledWith(source, 'Task')
    expect(wrapper.get('ul[aria-label="Item types"]').text()).toContain('Task')
    expect(wrapper.get('ul[aria-label="Item types"]').text()).not.toContain('Bug')
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Show the archived types'))!
      .trigger('click')
    await wrapper.get('button[aria-label="Restore Bug"]').trigger('click')
    await settle()
    expect(wrapper.findAll('ul[aria-label="Item types"] > li')).toHaveLength(2)
    wrapper.unmount()
  })

  it('maps the base task value to a configured type', async () => {
    const target = type('Bug', 1)
    const mappedTarget = { ...target, defaultForLists: true, version: 2 }
    mocks.listTaskTypes.mockResolvedValueOnce([target]).mockResolvedValueOnce([mappedTarget])
    mocks.replaceBaseTaskType.mockResolvedValue(mappedTarget)
    const wrapper = await mountView()

    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Map to a configured type'))!
      .trigger('click')
    await settle()
    expect(dialog()!.textContent).toContain('Map the base value “task”')
    const replacement = wrapper
      .findAllComponents(SelectField)
      .find((field) => field.props('ariaLabel') === 'Replacement type')!
    expect(replacement.props('options')).toContainEqual({ value: 'Bug', label: 'Bug' })
    replacement.vm.$emit('update:modelValue', 'Bug')
    await settle()
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('Map and replace'))!
      .click()
    await settle()

    expect(mocks.replaceBaseTaskType).toHaveBeenCalledWith(target)
    expect(wrapper.get('ul[aria-label="Item types"]').text()).toContain('default')
    wrapper.unmount()
  })

  it('disables Move up at the top and Move down at the bottom', async () => {
    mocks.listTaskTypes.mockResolvedValue([type('A', 1), type('B', 2)])
    const wrapper = await mountView()
    expect(wrapper.get('button[aria-label="Move A up"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('button[aria-label="Move B down"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('button[aria-label="Move A down"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('reports a failed loading with a way to retry', async () => {
    mocks.listTaskTypes
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce([type('Bug', 1)])
    const wrapper = await mountView()
    expect(wrapper.get('[role="alert"]').text()).toContain('Could not load')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Try again')!
      .trigger('click')
    await settle()
    expect(wrapper.text()).toContain('Bug')
    wrapper.unmount()
  })

  it('cuts off a very long name without overflowing', async () => {
    const long = 'Intervention technique '.repeat(10).trim()
    mocks.listTaskTypes.mockResolvedValue([type(long, 1)])
    const wrapper = await mountView()
    const title = wrapper.get('ul[aria-label="Item types"] p.truncate')
    expect(title.attributes('title')).toBe(long)
    wrapper.unmount()
  })
})
