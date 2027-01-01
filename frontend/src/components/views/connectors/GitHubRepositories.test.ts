import { defineComponent, h } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Connector, GitHubListMappings } from '@/types/api'
import GitHubRepositories from './GitHubRepositories.vue'

const mocks = vi.hoisted(() => ({
  githubConnectorListMappings: vi.fn(),
  saveGitHubConnectorListMappings: vi.fn(),
  createGitHubMappedList: vi.fn(),
  githubSyncStatus: vi.fn(),
  syncGitHubIssues: vi.fn(),
}))

vi.mock('@/lib/api', () => ({
  api: mocks,
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  },
}))

const mappingState: GitHubListMappings = {
  version: 3,
  mappings: [
    {
      repository: 'acme/girdra',
      listId: 'list-1',
      listName: 'Development',
      openStatusId: 'testing',
      closedStatusId: 'done',
      workflows: [{ id: 10, name: 'Production promotion', state: 'active' }],
      workflowRules: [],
    },
  ],
  lists: [
    {
      id: 'list-1',
      name: 'Development',
      pullRequestClosingStatusId: 'done',
      statuses: [
        { id: 'deployed', name: 'To deploy', group: 'active' },
        { id: 'testing', name: 'A tester', group: 'active' },
        { id: 'done', name: 'Closed', group: 'done' },
      ],
    },
  ],
}

const SelectStub = defineComponent({
  props: {
    modelValue: { type: String, default: '' },
    options: { type: Array, default: () => [] },
    ariaLabel: { type: String, default: '' },
    disabled: { type: Boolean, default: false },
  },
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    return () =>
      h(
        'select',
        {
          'aria-label': props.ariaLabel,
          disabled: props.disabled,
          value: props.modelValue,
          onChange: (event: Event) =>
            emit('update:modelValue', (event.target as HTMLSelectElement).value),
        },
        (props.options as Array<{ value: string; label: string }>).map((option) =>
          h('option', { value: option.value }, option.label),
        ),
      )
  },
})

let wrapper: VueWrapper

const mountRepositories = async () => {
  wrapper = mount(GitHubRepositories, {
    props: { connector: { id: 'connector-1', version: 3 } as Connector },
    attachTo: document.body,
    global: {
      stubs: {
        SelectField: SelectStub,
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
      },
    },
  })
  await flushPromises()
}

/** The panel is teleported: search the whole page. */
const byLabel = <T extends HTMLElement = HTMLElement>(label: string) =>
  document.body.querySelector<T>(`[aria-label="${label}"]`)!
const button = (text: string) =>
  [...document.body.querySelectorAll('button')].find((entry) => entry.textContent?.trim() === text)!
const click = async (element: HTMLElement) => {
  element.click()
  await flushPromises()
}
const choose = async (label: string, value: string) => {
  const select = byLabel<HTMLSelectElement>(label)
  select.value = value
  select.dispatchEvent(new Event('change'))
  await flushPromises()
}

const repositories = (count: number): GitHubListMappings => ({
  ...mappingState,
  mappings: Array.from({ length: count }, (_, index) => ({
    ...mappingState.mappings[0]!,
    repository: `acme/service-${index}`,
    ...(index === 1 ? { listId: '', listName: '' } : {}),
    ...(index === 2 ? { workflowRuleError: 'a source status is not in the list' } : {}),
    lastEvent: { event: 'push', status: 'processed', receivedAt: new Date().toISOString() },
  })),
})

describe('GitHubRepositories', () => {
  beforeEach(() => {
    for (const mock of Object.values(mocks)) mock.mockReset()
    mocks.githubConnectorListMappings.mockResolvedValue(mappingState)
    mocks.saveGitHubConnectorListMappings.mockResolvedValue(mappingState)
    mocks.githubSyncStatus.mockResolvedValue({ status: 'idle', errors: [] })
  })
  afterEach(() => wrapper.unmount())

  it('saves the required workflows, the source statuses and the target status of a rule', async () => {
    await mountRepositories()
    await click(byLabel('Edit acme/girdra'))
    await click(button('Add a rule'))
    await click(byLabel('Production promotion'))
    // The rule reads as a sentence without leaving the panel.
    expect(document.body.textContent).toContain('When “Production promotion” succeeds')
    // The proposed rule starts from the closing status already chosen for the list.
    expect(byLabel('A tester').getAttribute('aria-checked')).toBe('true')
    expect(byLabel('To deploy').getAttribute('aria-checked')).toBe('true')
    await choose('Target status of rule 1 for acme/girdra', 'done')
    await click(button('Save'))

    expect(mocks.saveGitHubConnectorListMappings).toHaveBeenCalledWith('connector-1', {
      version: 3,
      repository: 'acme/girdra',
      mappings: { 'acme/girdra': 'list-1' },
      statusMappings: { 'acme/girdra': { open: 'testing', closed: 'done' } },
      workflowRules: {
        'acme/girdra': [
          {
            workflowIds: [10],
            branch: '',
            sourceStatusIds: ['deployed', 'testing'],
            targetStatusId: 'done',
          },
        ],
      },
    })
    expect(wrapper.emitted('updated')).toHaveLength(1)
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
  })

  it('restores the saved rules when the original list is chosen again', async () => {
    const rule = {
      workflowIds: [10],
      branch: 'main',
      sourceStatusIds: ['testing'],
      targetStatusId: 'done',
    }
    mocks.githubConnectorListMappings.mockResolvedValue({
      ...mappingState,
      mappings: [{ ...mappingState.mappings[0], workflowRules: [rule] }],
    })
    await mountRepositories()
    await click(byLabel('Edit acme/girdra'))
    await choose('Girdra list for acme/girdra', '')
    expect(document.body.textContent).toContain('its rules are deleted')
    await choose('Girdra list for acme/girdra', 'list-1')
    expect(byLabel('Delete rule 1 for acme/girdra')).not.toBeNull()
    // Nothing changed: nothing to save.
    expect(button('Save').disabled).toBe(true)
  })

  it('opens a repository whose merge rule comes with null instead of a workflow list', async () => {
    const rule = {
      onMerge: true,
      workflowIds: null,
      branch: 'main',
      sourceStatusIds: ['testing'],
      targetStatusId: 'done',
    }
    mocks.githubConnectorListMappings.mockResolvedValue({
      ...mappingState,
      mappings: [{ ...mappingState.mappings[0], workflowRules: [rule] }],
    })
    await mountRepositories()
    await click(byLabel('Edit acme/girdra'))
    expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()
    expect(byLabel('Delete rule 1 for acme/girdra')).not.toBeNull()
  })

  it('keeps the unsaved settings when the connector was changed elsewhere', async () => {
    const { ApiError } = await import('@/lib/api')
    mocks.saveGitHubConnectorListMappings.mockRejectedValueOnce(
      new (ApiError as unknown as new (message: string, status: number) => Error)('conflit', 409),
    )
    await mountRepositories()
    await click(byLabel('Edit acme/girdra'))
    await choose('Girdra status when the issue is open for acme/girdra', 'deployed')
    mocks.githubConnectorListMappings.mockResolvedValue({ ...mappingState, version: 4 })
    await click(button('Save'))
    expect(document.body.textContent).toContain('Your settings are still here')
    await click(button('Save'))
    expect(mocks.saveGitHubConnectorListMappings).toHaveBeenLastCalledWith(
      'connector-1',
      expect.objectContaining({
        version: 4,
        statusMappings: { 'acme/girdra': { open: 'deployed', closed: 'done' } },
      }),
    )
  })

  it('shows the repositories to fix first, then searches and filters a long list', async () => {
    mocks.githubConnectorListMappings.mockResolvedValue(repositories(12))
    await mountRepositories()
    const names = () => wrapper.findAll('h4').map((title) => title.text())
    expect(names()).toHaveLength(12)
    expect(names()[0]).toBe('acme/service-2')
    expect(names().at(-1)).toBe('acme/service-1')

    await click(button('No list 1'))
    expect(names()).toEqual(['acme/service-1'])
    await wrapper.get('input[type="search"]').setValue('service-9')
    expect(wrapper.text()).toContain('No matching repositories')
    await click(button('Show all the repositories'))
    expect(names()).toHaveLength(12)
  })

  it('explains a failed loading and offers to retry', async () => {
    mocks.githubConnectorListMappings.mockRejectedValueOnce(new Error('Authorization expired.'))
    await mountRepositories()
    expect(wrapper.get('[role="alert"]').text()).toContain('Authorization expired.')
    await click(button('Try again'))
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('acme/girdra')
  })

  it('reports a failed synchronization on the repository', async () => {
    mocks.githubSyncStatus.mockResolvedValue({
      status: 'partial',
      errors: [{ repository: 'Acme/Girdra', message: 'Issues GitHub inaccessibles' }],
    })
    await mountRepositories()
    expect(wrapper.get('[data-health="error"]').text()).toContain('Issues GitHub inaccessibles')
  })
})
