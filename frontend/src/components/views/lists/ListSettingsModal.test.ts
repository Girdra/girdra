import { mount } from '@vue/test-utils'
import { chooseField, fieldBy } from '@/test/selectField'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { OrganizationList } from '@/lib/api'
import ListSettingsModal from './ListSettingsModal.vue'

const { updateOrganizationList } = vi.hoisted(() => ({
  updateOrganizationList: vi.fn(),
}))

vi.mock('@/lib/api', () => ({
  api: { updateOrganizationList },
  ApiError: class ApiError extends Error {
    status: number
    constructor(message: string, status: number) {
      super(message)
      this.status = status
    }
  },
}))

const list: OrganizationList = {
  id: 'list-1',
  ownerId: 'owner',
  name: 'Développement',
  description: '',
  domain: '',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  statuses: [
    { id: 'doing', name: 'En cours', group: 'active' },
    { id: 'testing', name: 'À tester', group: 'active' },
  ],
  version: 1,
}

describe('ListSettingsModal', () => {
  beforeEach(() => {
    updateOrganizationList.mockReset()
    updateOrganizationList.mockImplementation(async (_list, _commands, changes) => ({
      ...list,
      pullRequestClosingStatusId: changes.pullRequestClosingStatusId,
      version: 2,
    }))
  })

  it('permet de choisir un statut cible legacy et le comportement par défaut', async () => {
    const wrapper = mount(ListSettingsModal, {
      props: {
        open: true,
        list,
        readonly: false,
        savedViews: [],
        dashboards: [],
        reload: vi.fn().mockResolvedValue(undefined),
        lists: [list],
        items: {},
        fields: [],
      },
      global: {
        stubs: {
          Modal: { template: '<div><slot /></div>' },
          FieldsManager: true,
          StatusesEditor: true,
        },
      },
    })

    expect(fieldBy(wrapper, 'Statut après clôture d’une PR').props('options')).toContainEqual({
      value: '',
      label: 'Par défaut (statut terminé, sinon clôturé)',
    })
    await chooseField(wrapper, 'Statut après clôture d’une PR', 'testing')
    expect(updateOrganizationList).toHaveBeenCalledWith(list, [], {
      pullRequestClosingStatusId: 'testing',
    })
    await chooseField(wrapper, 'Statut après clôture d’une PR', '')
    expect(updateOrganizationList).toHaveBeenLastCalledWith(list, [], {
      pullRequestClosingStatusId: '',
    })
  })

  it('propose les jeux de statuts enregistrés depuis les autres listes', () => {
    const kanban = { id: 'set-1', name: 'Kanban', statuses: [] }
    const other: OrganizationList = { ...list, id: 'list-2', name: 'Maison', statusSets: [kanban] }
    const wrapper = mount(ListSettingsModal, {
      props: {
        open: true,
        list,
        readonly: false,
        savedViews: [],
        dashboards: [],
        reload: vi.fn().mockResolvedValue(undefined),
        lists: [list, other],
        items: {},
        fields: [],
      },
      global: {
        stubs: {
          Modal: { template: '<div><slot /></div>' },
          FieldsManager: true,
          StatusesEditor: true,
        },
      },
    })

    expect(wrapper.getComponent({ name: 'StatusesEditor' }).props('otherStatusSets')).toEqual([
      { listId: 'list-2', listName: 'Maison', set: kanban },
    ])
  })
})
