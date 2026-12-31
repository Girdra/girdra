import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type ListStatus, type OrganizationItem } from '@/lib/api'
import { useItemActions } from './useItemActions'

const {
  saveOrganizationItem,
  createOrganizationItem,
  archiveOrganizationItem,
  restoreOrganizationItem,
  setOrganizationItemParent,
  bulkUpdateOrganizationItems,
} = vi.hoisted(() => ({
  saveOrganizationItem: vi.fn(),
  createOrganizationItem: vi.fn(),
  archiveOrganizationItem: vi.fn(),
  restoreOrganizationItem: vi.fn(),
  setOrganizationItemParent: vi.fn(),
  bulkUpdateOrganizationItems: vi.fn(),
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
  api: {
    saveOrganizationItem,
    createOrganizationItem,
    archiveOrganizationItem,
    restoreOrganizationItem,
    setOrganizationItemParent,
    bulkUpdateOrganizationItems,
  },
}))

const statuses: ListStatus[] = [
  { id: '1', name: 'To do', group: 'active' },
  { id: '2', name: 'In progress', group: 'active' },
  { id: '3', name: 'Done', group: 'done' },
]
const item = (id: string, status: string, order: number): OrganizationItem => ({
  id,
  listId: 'l1',
  type: 'task',
  title: `Title ${id}`,
  description: '',
  status,
  order,
  version: 1,
})

function setup(initial: OrganizationItem[]) {
  const items = ref<Record<string, OrganizationItem[]>>({ l1: initial })
  const reload = vi.fn().mockResolvedValue(undefined)
  const actions = useItemActions({ items, statuses: () => statuses, reload })
  return { items, reload, actions }
}

describe('useItemActions', () => {
  beforeEach(() => {
    saveOrganizationItem.mockReset()
    createOrganizationItem.mockReset()
    bulkUpdateOrganizationItems.mockReset()
    // The server omits empty dates instead of sending null.
    saveOrganizationItem.mockImplementation(async (current, changes) =>
      Object.fromEntries(
        Object.entries({ ...current, ...changes, version: current.version + 1 }).filter(
          ([, value]) => value !== null,
        ),
      ),
    )
    bulkUpdateOrganizationItems.mockImplementation(
      async (_listId: string, targets: Array<{ id: string; version: number; order?: number }>) => ({
        items: targets.map((target) => ({
          id: target.id,
          version: target.version + 1,
          order: target.order ?? 0,
          completedAt: null,
        })),
      }),
    )
  })

  it('changes the status at once and completes the item in a done status', async () => {
    const { items, actions } = setup([item('a', 'To do', 1024)])
    const pending = actions.setStatus(items.value.l1![0]!, 'Done')
    expect(items.value.l1![0]!.status).toBe('Done')
    expect(items.value.l1![0]!.localWritePending).toBe(true)
    await pending
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a' }),
      expect.objectContaining({ status: 'Done', completedAt: expect.any(String) }),
    )
    expect(items.value.l1![0]!.completedAt).toBeTruthy()
    expect(items.value.l1![0]!.version).toBe(2)
    expect(items.value.l1![0]!.localWritePending).toBeUndefined()
  })

  it('removes the optimistic value before resolving a version conflict', async () => {
    const { items, actions, reload } = setup([item('a', 'To do', 1024)])
    reload.mockImplementation(async () => {
      items.value = { ...items.value, l1: [item('a', 'To do', 1024)] }
    })
    saveOrganizationItem.mockRejectedValueOnce(new ApiError('outdated version', 409))

    await actions.setStatus(items.value.l1![0]!, 'In progress')

    expect(reload).toHaveBeenCalledOnce()
    expect(items.value.l1![0]!.status).toBe('To do')
    expect(items.value.l1![0]!.localWritePending).toBeUndefined()
  })

  it('reopens a completed item that goes back to an active status', async () => {
    const done = { ...item('a', 'Done', 1024), completedAt: '2026-10-01T00:00:00Z' }
    const { items, actions } = setup([done])
    await actions.setStatus(done, 'In progress')
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      done,
      expect.objectContaining({ status: 'In progress', completedAt: null }),
    )
    expect(items.value.l1![0]!.completedAt).toBeUndefined()
  })

  it('does not touch the items attached to a business resource', async () => {
    const linked = { ...item('a', 'To do', 1024), sourceRef: { domain: 'purchases', id: 'p1' } }
    const { actions } = setup([linked])
    await actions.setStatus(linked, 'Done')
    await actions.rename(linked, 'Other')
    await actions.place(linked, 'Done', 0, [linked])
    expect(saveOrganizationItem).not.toHaveBeenCalled()
  })

  it('renames without saving an empty or unchanged title', async () => {
    const { items, actions } = setup([item('a', 'To do', 1024)])
    await actions.rename(items.value.l1![0]!, '   ')
    await actions.rename(items.value.l1![0]!, 'Title a')
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    await actions.rename(items.value.l1![0]!, '  New  ')
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ title: 'New' }),
    )
  })

  it('sets and clears the due date', async () => {
    const { items, actions } = setup([item('a', 'To do', 1024)])
    await actions.setDueDay(items.value.l1![0]!, '2026-11-02')
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({ dueAt: '2026-11-02T00:00:00Z' }),
    )
    await actions.setDueDay(items.value.l1![0]!, '')
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({ dueAt: null }),
    )
    expect(items.value.l1![0]!.dueAt).toBeUndefined()
  })

  it('sets and clears the value of an added field without touching the others', async () => {
    const withField = {
      ...item('a', 'To do', 1024),
      fields: { f1: { type: 'text', text: 'Wood' }, f2: { type: 'number', number: 3 } },
    }
    const { items, actions } = setup([withField])
    await actions.setField(withField, 'f1', null)
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      withField,
      expect.objectContaining({ fields: { f2: { type: 'number', number: 3 } } }),
    )
    expect(items.value.l1![0]!.fields).toEqual({ f2: { type: 'number', number: 3 } })
    await actions.setField(items.value.l1![0]!, 'f3', { type: 'checkbox', checkbox: true })
    expect(items.value.l1![0]!.fields?.f3).toEqual({ type: 'checkbox', checkbox: true })
  })

  it('puts a card between two neighbours without touching the others', async () => {
    const a = item('a', 'In progress', 1024)
    const b = item('b', 'In progress', 2048)
    const c = item('c', 'To do', 512)
    const { items, actions } = setup([a, b, c])
    await actions.place(c, 'In progress', 1, [a, b])
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledTimes(1)
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledWith(
      'l1',
      [{ id: 'c', version: 1, order: 1536 }],
      { status: 'In progress' },
    )
    expect(items.value.l1!.find((entry) => entry.id === 'c')!.status).toBe('In progress')
  })

  it('renumbers the column when there is no room left between two ranks', async () => {
    const a = item('a', 'In progress', 10)
    const b = item('b', 'In progress', 11)
    const c = item('c', 'To do', 500)
    const { actions } = setup([a, b, c])
    await actions.place(c, 'In progress', 1, [a, b])
    const targets = bulkUpdateOrganizationItems.mock.calls[0]![1] as Array<{
      id: string
      order?: number
    }>
    const orders = targets
      .map((target) => [target.id, target.order])
      .sort(([a], [b]) => String(a).localeCompare(String(b)))
    expect(orders).toEqual([
      ['a', 1024],
      ['b', 3072],
      ['c', 2048],
    ])
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledTimes(1)
  })

  it('does nothing when the card is dropped at its own place', async () => {
    const a = item('a', 'In progress', 1024)
    const b = item('b', 'In progress', 2048)
    const { actions } = setup([a, b])
    await actions.place(b, 'In progress', 1, [a, b])
    expect(saveOrganizationItem).not.toHaveBeenCalled()
  })

  it('reloads the list and explains a version conflict', async () => {
    const { ApiError } = await import('@/lib/api')
    saveOrganizationItem.mockRejectedValueOnce(new ApiError('conflit', 409))
    const { items, reload, actions } = setup([item('a', 'To do', 1024)])
    await actions.setStatus(items.value.l1![0]!, 'In progress')
    expect(reload).toHaveBeenCalled()
    expect(actions.notice.value).toContain('changed elsewhere')
  })

  it('reloads the list after a failure to cancel the optimistic display', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new Error('network'))
    const { items, reload, actions } = setup([item('a', 'To do', 1024)])
    await actions.setStatus(items.value.l1![0]!, 'In progress')
    expect(reload).toHaveBeenCalled()
    expect(actions.notice.value).toBe('Could not change the status.')
  })

  it('adds an item to the chosen column', async () => {
    createOrganizationItem.mockResolvedValue(item('n', 'To do', 5000))
    const { items, actions } = setup([])
    await actions.create('l1', ' New ', 'task', 'In progress')
    expect(createOrganizationItem).toHaveBeenCalledWith('l1', 'task', 'New')
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'n' }),
      expect.objectContaining({ status: 'In progress' }),
    )
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['n'])
    expect(items.value.l1![0]!.status).toBe('In progress')
  })

  it('merges the creation answer with the live echo and avoids a useless status update', async () => {
    const created = item('n', 'To do', 0)
    const { items, actions } = setup([])
    createOrganizationItem.mockImplementationOnce(async () => {
      // A live reload can arrive before the create request resolves.
      items.value = { l1: [created] }
      return created
    })

    await actions.create('l1', ' New one ', 'task', 'To do')

    expect(saveOrganizationItem).not.toHaveBeenCalled()
    expect(items.value.l1).toEqual([created])
  })
})

describe('useItemActions — actions of the menu', () => {
  beforeEach(() => {
    for (const mock of [
      saveOrganizationItem,
      createOrganizationItem,
      archiveOrganizationItem,
      restoreOrganizationItem,
      setOrganizationItemParent,
      bulkUpdateOrganizationItems,
    ])
      mock.mockReset()
    saveOrganizationItem.mockImplementation(async (current, changes) => ({
      ...current,
      ...changes,
      version: current.version + 1,
    }))
  })

  it('changes the type and the assignment, without a call when nothing changes', async () => {
    const { items, actions } = setup([item('a', 'To do', 1024)])
    const current = items.value.l1![0]!
    await actions.setType(current, 'task')
    await actions.setOwner(current, '')
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    await actions.setType(current, 'bug')
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(current, { type: 'bug' })
    await actions.setOwner(items.value.l1![0]!, 'Ada')
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(expect.objectContaining({ id: 'a' }), {
      owner: 'Ada',
    })
  })

  it('applies a common change to the selection with a single bulk request', async () => {
    const first = { ...item('a', 'To do', 1024), fields: { other: { type: 'text', text: 'A' } } }
    const second = {
      ...item('b', 'In progress', 2048),
      fields: { other: { type: 'text', text: 'B' } },
    }
    const { items, actions } = setup([first, second])
    bulkUpdateOrganizationItems.mockResolvedValueOnce({
      items: [
        { id: 'a', version: 2, order: 4096, completedAt: null },
        { id: 'b', version: 2, order: 5120, completedAt: null },
      ],
    })

    const success = await actions.bulkUpdate(
      [first, second],
      { type: 'bug', fields: { priority: { type: 'select', option: 'High' } } },
      { a: 4096, b: 5120 },
    )

    expect(success).toBe(true)
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledOnce()
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledWith(
      'l1',
      [
        { id: 'a', version: 1, order: 4096 },
        { id: 'b', version: 1, order: 5120 },
      ],
      { type: 'bug', fields: { priority: { type: 'select', option: 'High' } } },
    )
    expect(items.value.l1).toMatchObject([
      {
        id: 'a',
        type: 'bug',
        order: 4096,
        version: 2,
        fields: { other: { text: 'A' }, priority: { option: 'High' } },
      },
      {
        id: 'b',
        type: 'bug',
        order: 5120,
        version: 2,
        fields: { other: { text: 'B' }, priority: { option: 'High' } },
      },
    ])
  })

  it('sets a due date relative to the local day', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 9, 30, 12))
    const { items, actions } = setup([item('a', 'To do', 1024)])
    await actions.setDueIn(items.value.l1![0]!, 2)
    vi.useRealTimers()
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ dueAt: '2026-11-01T00:00:00Z' }),
    )
  })

  it('archives logically: the item leaves the list, then comes back when the server refuses', async () => {
    const { items, actions, reload } = setup([item('a', 'To do', 1024), item('b', 'To do', 2048)])
    archiveOrganizationItem.mockResolvedValueOnce({
      ...item('a', 'To do', 1024),
      archivedAt: 'x',
    })
    const pending = actions.archive(items.value.l1![0]!)
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['b'])
    await pending
    expect(archiveOrganizationItem).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }))

    archiveOrganizationItem.mockRejectedValueOnce(new Error('boom'))
    await actions.archive(items.value.l1![0]!)
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['b'])
    expect(actions.notice.value).toBe('Could not archive this item.')
    expect(reload).toHaveBeenCalled()
  })

  it('does not archive an item linked to a business resource', async () => {
    const linked = { ...item('a', 'To do', 1024), sourceRef: { domain: 'purchases', id: 'p1' } }
    const { actions } = setup([linked])
    await actions.archive(linked)
    expect(archiveOrganizationItem).not.toHaveBeenCalled()
  })

  it('restores then reads the list again', async () => {
    const { actions, reload } = setup([])
    restoreOrganizationItem.mockResolvedValueOnce(item('a', 'To do', 1024))
    await actions.restore(item('a', 'To do', 1024))
    expect(restoreOrganizationItem).toHaveBeenCalled()
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('duplicates and copies the status, the due date and the fields', async () => {
    const original = {
      ...item('a', 'In progress', 1024),
      description: 'Details',
      dueAt: '2026-11-02T00:00:00Z',
      fields: { f1: { type: 'text', text: 'x' } },
    }
    const { items, actions } = setup([original])
    createOrganizationItem.mockResolvedValueOnce({
      ...item('copy', 'To do', 2048),
      title: 'Title a (copy)',
    })
    const copy = await actions.duplicate(original)
    expect(createOrganizationItem).toHaveBeenCalledWith('l1', 'task', 'Title a (copy)')
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'copy' }),
      expect.objectContaining({
        description: 'Details',
        status: 'In progress',
        dueAt: '2026-11-02T00:00:00Z',
        fields: original.fields,
      }),
    )
    expect(copy?.id).toBe('copy')
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['a', 'copy'])
  })

  it('moves to another list, except with a parent or children', async () => {
    const { items, actions } = setup([
      item('a', 'To do', 1024),
      { ...item('c', 'To do', 2048), isParent: true },
    ])
    await actions.moveToList(items.value.l1![1]!, 'l2')
    await actions.moveToList(items.value.l1![0]!, 'l1')
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    await actions.moveToList(items.value.l1![0]!, 'l2')
    expect(saveOrganizationItem).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }), {
      listId: 'l2',
    })
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['c'])
    expect(items.value.l2!.map((entry) => entry.id)).toEqual(['a'])
  })

  it('sets, changes and detaches the parent then reads the list again', async () => {
    const { actions, reload } = setup([])
    setOrganizationItemParent.mockResolvedValue(item('a', 'To do', 1024))
    await actions.setParent(item('a', 'To do', 1024), 'p1')
    expect(setOrganizationItemParent).toHaveBeenLastCalledWith(expect.anything(), 'p1')
    await actions.setParent({ ...item('a', 'To do', 1024), parentId: 'p1' })
    expect(setOrganizationItemParent).toHaveBeenLastCalledWith(expect.anything(), undefined)
    await actions.setParent({ ...item('a', 'To do', 1024), parentId: 'p1' }, 'p1')
    expect(setOrganizationItemParent).toHaveBeenCalledTimes(2)
    expect(reload).toHaveBeenCalledTimes(2)
  })

  it('creates a sub-item', async () => {
    const { actions, reload } = setup([])
    createOrganizationItem.mockResolvedValueOnce(item('child', 'To do', 1))
    await actions.createChild(item('p1', 'To do', 1024), '  Step  ')
    expect(createOrganizationItem).toHaveBeenCalledWith('l1', 'task', 'Step', 'p1')
    expect(reload).toHaveBeenCalled()
  })
})
