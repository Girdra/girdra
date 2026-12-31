import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Connector, GitHubListMappings } from '@/types/api'
import GitHubListMappingCard from './GitHubListMappingCard.vue'

const { githubConnectorListMappings, saveGitHubConnectorListMappings } = vi.hoisted(() => ({
  githubConnectorListMappings: vi.fn(),
  saveGitHubConnectorListMappings: vi.fn(),
}))

vi.mock('@/lib/api', () => ({
  api: { githubConnectorListMappings, saveGitHubConnectorListMappings },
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
      listName: 'Développement',
      openStatusId: 'testing',
      closedStatusId: 'done',
      workflows: [{ id: 10, name: 'Promotion production', state: 'active' }],
      workflowRules: [],
    },
  ],
  lists: [
    {
      id: 'list-1',
      name: 'Développement',
      pullRequestClosingStatusId: 'done',
      statuses: [
        { id: 'deployed', name: 'A déployé', group: 'active' },
        { id: 'testing', name: 'A tester', group: 'active' },
        { id: 'done', name: 'Clôturé', group: 'done' },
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

describe('GitHubListMappingCard', () => {
  beforeEach(() => {
    githubConnectorListMappings.mockReset().mockResolvedValue(mappingState)
    saveGitHubConnectorListMappings.mockReset().mockResolvedValue(mappingState)
  })

  it('enregistre les workflows requis, les statuts sources et le statut cible d’une règle', async () => {
    const wrapper = mount(GitHubListMappingCard, {
      props: { connector: { id: 'connector-1' } as Connector },
      global: { stubs: { SelectField: SelectStub } },
    })
    await flushPromises()

    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Ajouter une règle'))!
      .trigger('click')
    const workflow = wrapper.get('input[type="checkbox"]')
    await workflow.setValue(true)
    const testingStatus = wrapper
      .findAll('label')
      .find((label) => label.text().includes('A tester'))!
      .get('input[type="checkbox"]')
    await testingStatus.setValue(true)
    const deployedStatus = wrapper
      .findAll('label')
      .find((label) => label.text().includes('A déployé'))!
      .get('input[type="checkbox"]')
    await deployedStatus.setValue(true)
    await wrapper
      .get('select[aria-label="Statut cible de la règle 1 pour acme/girdra"]')
      .setValue('done')

    const save = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Enregistrer le mapping'))!
    await save.trigger('click')
    await flushPromises()

    expect(saveGitHubConnectorListMappings).toHaveBeenCalledWith('connector-1', {
      version: 3,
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
  })
})
