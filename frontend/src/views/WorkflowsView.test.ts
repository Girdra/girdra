import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SelectField from '@/components/ds/SelectField.vue'
import { t } from '@/i18n'
import WorkflowsView from './WorkflowsView.vue'

const workspace = vi.hoisted(() => ({ value: 'space-1' }))
const mocks = vi.hoisted(() => ({
  listOrganizationSpaces: vi.fn(),
  listOrganizationLists: vi.fn(),
  listWorkflows: vi.fn(),
  createWorkflow: vi.fn(),
  setWorkflowActive: vi.fn(),
}))

vi.mock('@/lib/workspaceScope', () => ({ activeWorkspaceId: workspace }))
vi.mock('@/lib/api', () => ({ api: mocks }))

const baseList = {
  id: 'list-1',
  ownerId: 'owner',
  name: 'Works',
  description: '',
  domain: 'tasks',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  spaceId: 'space-1',
  statuses: [
    { id: 'todo', name: 'To do', group: 'active' },
    { id: 'doing', name: 'In progress', group: 'active' },
    { id: 'done', name: 'Done', group: 'done' },
  ],
  version: 1,
}

const created = {
  id: 'workflow-1',
  ownerId: 'owner',
  workspaceId: 'space-1',
  name: 'Follow up on the works',
  version: 1,
  active: false,
  triggers: [],
  variables: [],
  actions: [],
  retry: { maxAttempts: 1, initialDelay: 0, maxDelay: 0 },
}

beforeEach(() => {
  workspace.value = 'space-1'
  for (const mock of Object.values(mocks)) mock.mockReset()
  mocks.listOrganizationSpaces.mockResolvedValue([{ id: 'space-1', name: 'Home' }])
  mocks.listOrganizationLists.mockResolvedValue([baseList])
  mocks.listWorkflows.mockResolvedValue([])
  mocks.createWorkflow.mockResolvedValue(created)
  mocks.setWorkflowActive.mockResolvedValue({ ...created, active: true, version: 2 })
})

afterEach(() => {
  document.body.innerHTML = ''
})

describe('Settings › Automations', () => {
  it('renders no second main landmark inside the one of the shell', () => {
    expect(mount(WorkflowsView).find('main').exists()).toBe(false)
  })

  it('creates and enables a rule on the time spent in a status that changes the status', async () => {
    const wrapper = mount(WorkflowsView, { attachTo: document.body })
    await flushPromises()

    await wrapper.get('input[maxlength="120"]').setValue('Follow up on the works')
    await wrapper.get('input[type="number"]').setValue(3)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Create and turn on')!
      .trigger('click')
    await flushPromises()

    expect(mocks.createWorkflow).toHaveBeenCalledWith(
      expect.objectContaining({
        workspaceId: 'space-1',
        name: 'Follow up on the works',
        triggers: [
          expect.objectContaining({
            kind: 'status_age',
            source: 'productivity',
            event: 'status_age',
            status: 'To do',
            days: 3,
            locationId: 'list-1',
          }),
        ],
        actions: [
          expect.objectContaining({
            tool: 'item.status.change',
            parameters: expect.objectContaining({
              itemId: expect.objectContaining({ reference: '$itemId' }),
              version: expect.objectContaining({ reference: '$itemVersion' }),
            }),
          }),
        ],
      }),
    )
    expect(mocks.setWorkflowActive).toHaveBeenCalledWith(created, true)
    expect(wrapper.text()).toContain('The automation is on.')
    wrapper.unmount()
  })

  it('loads the automations once when the page opens', async () => {
    mount(WorkflowsView)
    await flushPromises()
    expect(mocks.listOrganizationSpaces).toHaveBeenCalledOnce()
    expect(mocks.listWorkflows).toHaveBeenCalledOnce()
  })

  it('never shows the late answer of another space', async () => {
    mocks.listOrganizationSpaces.mockResolvedValue([
      { id: 'space-1', name: 'Home' },
      { id: 'space-2', name: 'Work' },
    ])
    const answers: Record<string, (values: unknown[]) => void> = {}
    mocks.listWorkflows.mockImplementation(
      (space: string) => new Promise((resolve) => (answers[space] = resolve)),
    )
    const wrapper = mount(WorkflowsView)
    await flushPromises()
    wrapper.findComponent(SelectField).vm.$emit('update:modelValue', 'space-2')
    await flushPromises()
    answers['space-2']!([{ ...created, id: 'workflow-2', name: 'Rule of Work' }])
    await flushPromises()
    answers['space-1']!([{ ...created, name: 'Rule of Home' }])
    await flushPromises()
    expect(wrapper.text()).toContain('Rule of Work')
    expect(wrapper.text()).not.toContain('Rule of Home')
  })

  it('says that the creation failed, even after the list is loaded again', async () => {
    mocks.createWorkflow.mockRejectedValue(new Error('offline'))
    const wrapper = mount(WorkflowsView)
    await flushPromises()
    await wrapper.get('input[maxlength="120"]').setValue('Follow up on the works')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Create and turn on')!
      .trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain(t('automation.createFailed'))
  })
})
