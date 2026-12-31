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
  name: 'Development',
  description: '',
  domain: '',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  statuses: [
    { id: 'doing', name: 'In progress', group: 'active' },
    { id: 'testing', name: 'To test', group: 'active' },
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

  it('lets a legacy target status and the default behaviour be chosen', async () => {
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

    expect(
      fieldBy(wrapper, 'Status after a pull request closes the item').props('options'),
    ).toContainEqual({
      value: '',
      label: 'Default (done status, otherwise closed)',
    })
    await chooseField(wrapper, 'Status after a pull request closes the item', 'testing')
    expect(updateOrganizationList).toHaveBeenCalledWith(list, [], {
      pullRequestClosingStatusId: 'testing',
    })
    await chooseField(wrapper, 'Status after a pull request closes the item', '')
    expect(updateOrganizationList).toHaveBeenLastCalledWith(list, [], {
      pullRequestClosingStatusId: '',
    })
  })

  it('offers the status sets saved from the other lists', () => {
    const kanban = { id: 'set-1', name: 'Kanban', statuses: [] }
    const other: OrganizationList = { ...list, id: 'list-2', name: 'Home', statusSets: [kanban] }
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
      { listId: 'list-2', listName: 'Home', set: kanban },
    ])
  })
})
