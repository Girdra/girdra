import { effectScope, nextTick, reactive, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OrganizationField, OrganizationItem } from '@/lib/api'
import { useItemPanel } from './useItemPanel'

const { saveOrganizationItem, getOrganizationItem } = vi.hoisted(() => ({
  saveOrganizationItem: vi.fn(),
  getOrganizationItem: vi.fn(),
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
  api: { saveOrganizationItem },
  getOrganizationItem,
}))
const { ApiError } = await import('@/lib/api')

const item = (id: string, extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id,
  listId: 'l1',
  type: 'task',
  title: `Title ${id}`,
  description: '',
  status: 'To do',
  order: 1,
  version: 1,
  ...extra,
})

let scope = effectScope()
function setup(initial: OrganizationItem[] = [item('a'), item('b', { parentId: 'a' })]) {
  const items = ref<Record<string, OrganizationItem[]>>({ l1: initial })
  const route = reactive({ query: {} as Record<string, string> })
  const replace = vi.fn(async ({ query }: { query: Record<string, string> }) => {
    route.query = Object.fromEntries(
      Object.entries(query).filter(([, value]) => value !== undefined),
    )
  })
  const reload = vi.fn(async () => undefined)
  const panel = scope.run(() =>
    useItemPanel({
      route: route as never,
      router: { replace } as never,
      items,
      selectedItemId: ref(''),
      selectedListId: ref('l1'),
      reload,
    }),
  )!
  return { panel, items, route, replace, reload }
}

beforeEach(() => {
  vi.useFakeTimers()
  saveOrganizationItem.mockReset().mockImplementation(async (current, changes) => ({
    ...current,
    ...changes,
    version: current.version + 1,
  }))
  getOrganizationItem.mockReset()
  scope = effectScope()
})
afterEach(() => {
  scope.stop()
  vi.useRealTimers()
})

describe('useItemPanel — automatic saving', () => {
  it('hydrates a partial snapshot item from REST before opening its details', async () => {
    const partial = item('a', { syncSnapshotPartial: true })
    const complete = item('a', { description: 'Description read by REST' })
    getOrganizationItem.mockResolvedValue(complete)
    const { panel, items } = setup([partial])

    await panel.openItem(partial)

    expect(getOrganizationItem).toHaveBeenCalledWith('a')
    expect(panel.draft.value?.description).toBe('Description read by REST')
    expect(items.value.l1![0]!.syncSnapshotPartial).toBeUndefined()
  })

  it('opens the item at once, then merges the description read by REST', async () => {
    const partial = item('a', { syncSnapshotPartial: true })
    let resolveItem!: (value: OrganizationItem) => void
    getOrganizationItem.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveItem = resolve
        }),
    )
    const { panel } = setup([partial])

    const opening = panel.openItem(partial)

    expect(panel.draft.value?.id).toBe('a')
    expect(panel.draft.value?.syncSnapshotPartial).toBe(true)
    resolveItem(item('a', { description: 'Read afterwards' }))
    await opening

    expect(panel.draft.value?.description).toBe('Read afterwards')
    expect(panel.draft.value?.syncSnapshotPartial).toBeUndefined()
    expect(panel.dirty.value).toBe(false)
  })

  it('does not send the description of an item that is still partial', async () => {
    const partial = item('a', { syncSnapshotPartial: true })
    getOrganizationItem.mockRejectedValue(new Error('offline'))
    const { panel } = setup([partial])

    await panel.openItem(partial)
    panel.draft.value!.title = 'Renamed'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)

    const changes = saveOrganizationItem.mock.calls[0]![1] as Record<string, unknown>
    expect(changes).toMatchObject({ title: 'Renamed' })
    expect(changes).not.toHaveProperty('description')
  })

  it('does not reopen a closed panel when partial-item hydration resolves late', async () => {
    const partial = item('a', { syncSnapshotPartial: true })
    const complete = item('a', { description: 'Description read by REST' })
    let resolveItem!: (value: OrganizationItem) => void
    getOrganizationItem.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveItem = resolve
        }),
    )
    const { panel } = setup([partial])

    const opening = panel.openItem(partial)
    await panel.closeItem()
    resolveItem(complete)
    await opening

    expect(panel.isOpen.value).toBe(false)
  })

  it('saves after a short pause, without closing, and says so', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    expect(panel.dirty.value).toBe(false)
    panel.draft.value!.title = 'New title'
    await nextTick()
    expect(panel.dirty.value).toBe(true)
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a' }),
      expect.objectContaining({ title: 'New title' }),
    )
    expect(panel.state.value).toBe('saved')
    expect(panel.isOpen.value).toBe(true)
    expect(panel.dirty.value).toBe(false)
    expect(items.value.l1![0]!.title).toBe('New title')
    expect(panel.draft.value!.version).toBe(2)
  })

  it('groups several keystrokes into a single save', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    for (const title of ['N', 'No', 'Nou']) {
      panel.draft.value!.title = title
      await nextTick()
      await vi.advanceTimersByTimeAsync(300)
    }
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenCalledTimes(1)
    expect(saveOrganizationItem.mock.calls[0]![1].title).toBe('Nou')
  })

  it('refuses an empty title without calling the server', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = '   '
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    expect(panel.state.value).toBe('error')
    expect(panel.error.value).toBe('The title is required.')
  })

  it('saves the custom fields typed as text', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.setField({ id: 'f', type: 'amount' } as OrganizationField, '12,50')
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem.mock.calls[0]![1].fields).toEqual({
      f: { type: 'amount', amount: 1250 },
    })
  })

  it('saves the choice to hide the Pull Request badges', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    expect(panel.draft.value!.showPullRequestBadge).toBeUndefined()
    panel.draft.value!.showPullRequestBadge = false
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem.mock.calls[0]![1].showPullRequestBadge).toBe(false)
  })

  it('saves what is pending before closing', async () => {
    const { panel, items, route } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.description = 'Details'
    await nextTick()
    await panel.closeItem()
    expect(saveOrganizationItem).toHaveBeenCalledOnce()
    expect(panel.isOpen.value).toBe(false)
    expect(route.query.item).toBeUndefined()
  })

  it('saves the item left when moving to the next one', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Updated'
    await nextTick()
    panel.openItem(items.value.l1![1]!)
    await vi.advanceTimersByTimeAsync(0)
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a' }),
      expect.objectContaining({ title: 'Updated' }),
    )
    expect(panel.draft.value!.id).toBe('b')
    expect(panel.draft.value!.title).toBe('Title b')
  })

  it('keeps the changes made while sending', async () => {
    const { panel, items } = setup()
    let release: (value: OrganizationItem) => void = () => undefined
    saveOrganizationItem.mockImplementationOnce(
      (current) =>
        new Promise(
          (resolve) => (release = (saved) => resolve({ ...saved, version: current.version + 1 })),
        ),
    )
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Premier'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    panel.draft.value!.description = 'Added while sending'
    release({ ...items.value.l1![0]!, title: 'Premier' })
    await vi.advanceTimersByTimeAsync(0)
    expect(panel.draft.value!.description).toBe('Added while sending')
    expect(panel.draft.value!.version).toBe(2)
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenCalledTimes(2)
  })
})

describe('useItemPanel — conflict and error', () => {
  it('lets the server value win in a conflict on the same field', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new ApiError('conflit', 409))
    const { panel, items, reload } = setup()
    reload.mockImplementation(async () => {
      items.value = {
        l1: [item('a', { title: 'Server version', description: 'Remote', version: 2 }), item('b')],
      }
    })
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'My draft'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(panel.state.value).toBe('idle')
    expect(panel.draft.value).toMatchObject({
      title: 'Server version',
      description: 'Remote',
      version: 2,
    })
    expect(saveOrganizationItem).toHaveBeenCalledTimes(1)
  })

  it('applies a change without conflict again after a 409 with the current version', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new ApiError('conflit', 409))
    const { panel, items, reload } = setup()
    reload.mockImplementation(async () => {
      items.value = {
        l1: [item('a', { description: 'Remote description', version: 2 }), item('b')],
      }
    })
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Local title'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenCalledTimes(2)
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      expect.objectContaining({ version: 2, description: 'Remote description' }),
      expect.objectContaining({ title: 'Local title' }),
    )
    expect(panel.state.value).toBe('saved')
  })

  it('rebases a local change on a different remote field', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Local title'
    await nextTick()
    items.value.l1![0] = item('a', { description: 'Remote description', version: 2 })
    panel.refresh()
    expect(panel.draft.value).toMatchObject({
      title: 'Local title',
      description: 'Remote description',
      version: 2,
    })
    expect(panel.dirty.value).toBe(true)
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      expect.objectContaining({ version: 2, description: 'Remote description' }),
      expect.objectContaining({ title: 'Local title' }),
    )
  })

  it('the server version replaces a concurrent local edit of the same field', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Outdated local title'
    await nextTick()
    items.value.l1![0] = item('a', { title: 'Server title', version: 2 })
    panel.refresh()
    expect(panel.draft.value!.title).toBe('Server title')
    expect(panel.dirty.value).toBe(false)
  })

  it('ignores a save answer older than the version already shown', async () => {
    const { panel, items } = setup()
    let release: (value: OrganizationItem) => void = () => undefined
    saveOrganizationItem.mockImplementationOnce(() => new Promise((resolve) => (release = resolve)))
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Saved title'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    items.value.l1![0] = item('a', { title: 'Recent version', version: 4 })
    release(item('a', { title: 'Late answer', version: 2 }))
    await vi.advanceTimersByTimeAsync(0)
    expect(items.value.l1![0]).toMatchObject({ title: 'Recent version', version: 4 })
    expect(panel.draft.value).toMatchObject({ title: 'Recent version', version: 4 })
  })

  it('reports a network error without losing the input', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new Error('offline'))
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Offline'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(panel.state.value).toBe('error')
    expect(panel.error.value).toContain('Could not save')
    expect(panel.draft.value!.title).toBe('Offline')
    expect(panel.dirty.value).toBe(true)
  })

  it('resumes only once after the reconnection without announcing a success offline', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new Error('offline'))
    const { panel, items, reload } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'To synchronize'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(panel.state.value).toBe('error')
    expect(panel.dirty.value).toBe(true)
    window.dispatchEvent(new Event('online'))
    await vi.advanceTimersByTimeAsync(700)
    expect(reload).toHaveBeenCalledOnce()
    expect(saveOrganizationItem).toHaveBeenCalledTimes(2)
    expect(panel.state.value).toBe('saved')
  })
})

describe('useItemPanel — hierarchy and address', () => {
  it('exposes the parent and the children of the open item', () => {
    const { panel, items } = setup([
      item('a'),
      item('b', { parentId: 'a' }),
      item('c', { parentId: 'a' }),
    ])
    panel.openItem(items.value.l1![0]!)
    expect(panel.children.value.map((entry) => entry.id)).toEqual(['b', 'c'])
    panel.openItem(items.value.l1![1]!)
    expect(panel.parent.value?.id).toBe('a')
    expect(panel.children.value).toEqual([])
  })

  it('reflects the open item in the address and follows ?item=', async () => {
    const { panel, items, route, replace } = setup()
    panel.openItem(items.value.l1![0]!)
    expect(replace).toHaveBeenCalledWith({ query: { item: 'a' } })
    route.query = { item: 'b' }
    await nextTick()
    expect(panel.draft.value!.id).toBe('b')
    route.query = {}
    await nextTick()
    expect(panel.isOpen.value).toBe(false)
  })
})
