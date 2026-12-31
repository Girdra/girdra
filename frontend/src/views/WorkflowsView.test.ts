import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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
  name: 'Travaux',
  description: '',
  domain: 'tasks',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  spaceId: 'space-1',
  statuses: [
    { id: 'todo', name: 'À faire', group: 'active' },
    { id: 'doing', name: 'En cours', group: 'active' },
    { id: 'done', name: 'Terminé', group: 'done' },
  ],
  version: 1,
}

const created = {
  id: 'workflow-1',
  ownerId: 'owner',
  workspaceId: 'space-1',
  name: 'Relancer les travaux',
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
  mocks.listOrganizationSpaces.mockResolvedValue([{ id: 'space-1', name: 'Maison' }])
  mocks.listOrganizationLists.mockResolvedValue([baseList])
  mocks.listWorkflows.mockResolvedValue([])
  mocks.createWorkflow.mockResolvedValue(created)
  mocks.setWorkflowActive.mockResolvedValue({ ...created, active: true, version: 2 })
})

afterEach(() => {
  document.body.innerHTML = ''
})

describe('Paramètres › Automatisations', () => {
  it('ne rend pas de second repère main dans celui de la coque', () => {
    expect(mount(WorkflowsView).find('main').exists()).toBe(false)
  })

  it('crée et active une règle de durée dans un statut avec une action de changement de statut', async () => {
    const wrapper = mount(WorkflowsView, { attachTo: document.body })
    await flushPromises()

    await wrapper.get('input[maxlength="120"]').setValue('Relancer les travaux')
    await wrapper.get('input[type="number"]').setValue(3)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Créer et activer')!
      .trigger('click')
    await flushPromises()

    expect(mocks.createWorkflow).toHaveBeenCalledWith(
      expect.objectContaining({
        workspaceId: 'space-1',
        name: 'Relancer les travaux',
        triggers: [
          expect.objectContaining({
            kind: 'status_age',
            source: 'productivity',
            event: 'status_age',
            status: 'À faire',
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
    expect(wrapper.text()).toContain('L’automatisation est activée.')
    wrapper.unmount()
  })
})
