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

/** Le panneau est téléporté : on cherche dans toute la page. */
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
    ...(index === 2 ? { workflowRuleError: 'un statut source est absent de la liste' } : {}),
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

  it('enregistre les workflows requis, les statuts sources et le statut cible d’une règle', async () => {
    await mountRepositories()
    await click(byLabel('Modifier acme/girdra'))
    await click(button('Ajouter une règle'))
    await click(byLabel('Promotion production'))
    // Sans quitter le panneau, la règle se relit comme une phrase.
    expect(document.body.textContent).toContain('Quand «\u00a0Promotion production\u00a0» réussit')
    // La règle proposée part du statut de clôture déjà choisi pour la liste.
    expect(byLabel('A tester').getAttribute('aria-checked')).toBe('true')
    expect(byLabel('A déployé').getAttribute('aria-checked')).toBe('true')
    await choose('Statut cible de la règle 1 pour acme/girdra', 'done')
    await click(button('Enregistrer'))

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

  it('rend les règles enregistrées quand on revient à la liste d’origine', async () => {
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
    await click(byLabel('Modifier acme/girdra'))
    await choose('Liste Girdra pour acme/girdra', '')
    expect(document.body.textContent).toContain('ses règles sont effacées')
    await choose('Liste Girdra pour acme/girdra', 'list-1')
    expect(byLabel('Supprimer la règle 1 pour acme/girdra')).not.toBeNull()
    // Rien n'a changé : rien à enregistrer.
    expect(button('Enregistrer').disabled).toBe(true)
  })

  it('garde les réglages en cours quand le connecteur a changé ailleurs', async () => {
    const { ApiError } = await import('@/lib/api')
    mocks.saveGitHubConnectorListMappings.mockRejectedValueOnce(
      new (ApiError as unknown as new (message: string, status: number) => Error)('conflit', 409),
    )
    await mountRepositories()
    await click(byLabel('Modifier acme/girdra'))
    await choose('Statut Girdra lorsque l’issue est ouverte pour acme/girdra', 'deployed')
    mocks.githubConnectorListMappings.mockResolvedValue({ ...mappingState, version: 4 })
    await click(button('Enregistrer'))
    expect(document.body.textContent).toContain('Vos réglages sont toujours là')
    await click(button('Enregistrer'))
    expect(mocks.saveGitHubConnectorListMappings).toHaveBeenLastCalledWith(
      'connector-1',
      expect.objectContaining({
        version: 4,
        statusMappings: { 'acme/girdra': { open: 'deployed', closed: 'done' } },
      }),
    )
  })

  it('montre d’abord les dépôts à corriger, puis cherche et filtre une longue liste', async () => {
    mocks.githubConnectorListMappings.mockResolvedValue(repositories(12))
    await mountRepositories()
    const names = () => wrapper.findAll('h4').map((title) => title.text())
    expect(names()).toHaveLength(12)
    expect(names()[0]).toBe('acme/service-2')
    expect(names().at(-1)).toBe('acme/service-1')

    await click(button('Sans liste 1'))
    expect(names()).toEqual(['acme/service-1'])
    await wrapper.get('input[type="search"]').setValue('service-9')
    expect(wrapper.text()).toContain('Aucun dépôt ne correspond')
    await click(button('Afficher tous les dépôts'))
    expect(names()).toHaveLength(12)
  })

  it('explique un chargement en échec et permet de réessayer', async () => {
    mocks.githubConnectorListMappings.mockRejectedValueOnce(new Error('Autorisation expirée.'))
    await mountRepositories()
    expect(wrapper.get('[role="alert"]').text()).toContain('Autorisation expirée.')
    await click(button('Réessayer'))
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('acme/girdra')
  })

  it('signale sur le dépôt une synchronisation en échec', async () => {
    mocks.githubSyncStatus.mockResolvedValue({
      status: 'partial',
      errors: [{ repository: 'Acme/Girdra', message: 'Issues GitHub inaccessibles' }],
    })
    await mountRepositories()
    expect(wrapper.get('[data-health="error"]').text()).toContain('Issues GitHub inaccessibles')
  })
})
