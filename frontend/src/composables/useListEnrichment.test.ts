import { effectScope, nextTick, ref } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defaultViewState } from '@/lib/listViews'
import type { OrganizationField, OrganizationItem, OrganizationList } from '@/lib/api'
import { useListEnrichment } from './useListEnrichment'

const calls = vi.hoisted(() => ({
  organizationViewTotals: vi.fn(),
  listItemPullRequestsByPublicIDs: vi.fn(),
  attachmentCounts: vi.fn(),
  listItemLinkBadges: vi.fn(),
}))
vi.mock('@/lib/api', () => ({ api: calls }))
const live = vi.hoisted(() => ({
  refresh: undefined as ((event: { workspaceId?: string }) => void) | undefined,
}))
vi.mock('@/composables/useLiveUpdates', () => ({
  useLiveRefresh: (callback: typeof live.refresh) => {
    live.refresh = callback
  },
}))

afterEach(() => {
  vi.resetAllMocks()
})

const item = (id: string, publicId: string): OrganizationItem =>
  ({
    id,
    publicId,
    listId: 'list-1',
    type: 'task',
    title: 'Carte',
    description: '',
    status: 'Non commencé',
    order: 1024,
    version: 1,
  }) as OrganizationItem

describe('useListEnrichment', () => {
  it('relit les badges après une invalidation GitHub sans effacer les valeurs pendant la lecture', async () => {
    vi.useFakeTimers()
    const value = item('item-1', 'HS-1')
    const pull = { number: 7, state: 'open' } as NonNullable<
      ReturnType<ReturnType<typeof useListEnrichment>['pullRequestsFor']>
    >[number]
    calls.listItemPullRequestsByPublicIDs
      .mockResolvedValueOnce([{ publicId: 'HS-1', pullRequests: [pull] }])
      .mockResolvedValueOnce([{ publicId: 'HS-1', pullRequests: [{ ...pull, state: 'closed' }] }])
    calls.attachmentCounts.mockResolvedValue({})
    calls.listItemLinkBadges.mockResolvedValue({})
    const scope = effectScope()
    const enrichment = scope.run(() =>
      useListEnrichment({
        list: () => ({ id: 'list-1', spaceId: 'space-1' }) as OrganizationList,
        items: () => [value],
        activeItems: () => [value],
        fields: () => new Map(),
        visibleColumns: () => [],
        view: () => defaultViewState('list'),
        selectedListId: () => 'list-1',
        selectedItemId: () => '',
        isAdmin: () => true,
      }),
    )!
    await vi.advanceTimersByTimeAsync(0)
    expect(enrichment.pullRequestsFor(value)).toEqual([pull])
    live.refresh?.({ workspaceId: 'space-2' })
    await vi.advanceTimersByTimeAsync(400)
    expect(calls.listItemPullRequestsByPublicIDs).toHaveBeenCalledTimes(1)
    live.refresh?.({ workspaceId: 'space-1' })
    expect(enrichment.pullRequestsFor(value)).toEqual([pull])
    await vi.advanceTimersByTimeAsync(400)
    expect(enrichment.pullRequestsFor(value)[0]?.state).toBe('closed')
    scope.stop()
    vi.useRealTimers()
  })
  it('limite les projections à la liste active et ignore une réponse de PR périmée', async () => {
    let resolveOld!: (value: { publicId: string; pullRequests: [] }[]) => void
    calls.listItemPullRequestsByPublicIDs
      .mockImplementationOnce(() => new Promise((resolve) => (resolveOld = resolve)))
      .mockResolvedValueOnce([{ publicId: 'HS-2', pullRequests: [] }])
    calls.organizationViewTotals.mockResolvedValue({ total: {}, groups: {} })
    calls.attachmentCounts.mockResolvedValue({})
    calls.listItemLinkBadges.mockResolvedValue({})

    const list = ref({ id: 'list-1', spaceId: 'space-1' } as OrganizationList)
    const items = ref([item('item-1', 'HS-1')])
    const columns = ref(['title', 'field:price'])
    const fields = ref(new Map([['price', { id: 'price', type: 'amount' } as OrganizationField]]))
    const view = ref(defaultViewState('list'))
    const scope = effectScope()
    const enrichment = scope.run(() =>
      useListEnrichment({
        list: () => list.value,
        items: () => items.value,
        activeItems: () => items.value,
        fields: () => fields.value,
        visibleColumns: () => columns.value,
        view: () => view.value,
        selectedListId: () => list.value.id,
        selectedItemId: () => '',
        isAdmin: () => true,
      }),
    )!

    await nextTick()
    expect(enrichment.amountColumns.value).toEqual(['field:price'])
    expect(calls.listItemPullRequestsByPublicIDs).toHaveBeenCalledWith('list-1', ['HS-1'])
    expect(calls.organizationViewTotals).toHaveBeenCalledWith(
      'list-1',
      ['item-1'],
      ['field:price'],
      'status',
    )

    list.value = { ...list.value, id: 'list-2' }
    items.value = [item('item-2', 'HS-2')]
    await nextTick()
    resolveOld([{ publicId: 'HS-1', pullRequests: [] }])
    await nextTick()
    expect(enrichment.pullRequestsFor(items.value[0]!)).toEqual([])
    expect(calls.listItemPullRequestsByPublicIDs).toHaveBeenLastCalledWith('list-2', ['HS-2'])
    scope.stop()
  })

  it('ne demande pas les badges réservés à l’administration pour un membre', async () => {
    const value = item('item-1', 'HS-1')
    const scope = effectScope()
    const enrichment = scope.run(() =>
      useListEnrichment({
        list: () => ({ id: 'list-1' }) as OrganizationList,
        items: () => [value],
        activeItems: () => [value],
        fields: () => new Map(),
        visibleColumns: () => [],
        view: () => defaultViewState('list'),
        selectedListId: () => 'list-1',
        selectedItemId: () => '',
        isAdmin: () => false,
      }),
    )!
    await nextTick()

    expect(calls.listItemPullRequestsByPublicIDs).not.toHaveBeenCalled()
    expect(calls.attachmentCounts).not.toHaveBeenCalled()
    expect(calls.listItemLinkBadges).not.toHaveBeenCalled()
    expect(enrichment.linkBadgeFor(value)).toBeUndefined()
    scope.stop()
  })

  describe('éléments montés', () => {
    const many = Array.from({ length: 2000 }, (_, index) => item(`item-${index}`, `HS-${index}`))
    const setup = (rendered: () => ReadonlySet<string>, source = () => many) => {
      calls.listItemPullRequestsByPublicIDs.mockResolvedValue([])
      calls.attachmentCounts.mockResolvedValue({})
      calls.listItemLinkBadges.mockResolvedValue({})
      const scope = effectScope()
      const enrichment = scope.run(() =>
        useListEnrichment({
          list: () => ({ id: 'list-1', spaceId: 'space-1' }) as OrganizationList,
          items: source,
          activeItems: source,
          fields: () => new Map(),
          visibleColumns: () => [],
          view: () => defaultViewState('list'),
          selectedListId: () => 'list-1',
          selectedItemId: () => '',
          isAdmin: () => true,
          rendered,
        }),
      )!
      return { scope, enrichment }
    }
    const first = (count: number, offset = 0) =>
      new Set(many.slice(offset, offset + count).map((entry) => entry.id))

    it('ne demande badges, liens et pièces jointes que pour les éléments montés', async () => {
      const { scope } = setup(() => first(100))
      await nextTick()

      expect(calls.attachmentCounts).toHaveBeenCalledTimes(1)
      expect(calls.attachmentCounts.mock.calls[0]![1]).toHaveLength(100)
      expect(calls.listItemLinkBadges).toHaveBeenCalledTimes(1)
      expect(calls.listItemLinkBadges.mock.calls[0]![1]).toHaveLength(100)
      expect(calls.listItemPullRequestsByPublicIDs).toHaveBeenCalledTimes(1)
      expect(calls.listItemPullRequestsByPublicIDs.mock.calls[0]![1]).toHaveLength(100)
      scope.stop()
    })

    it('ne lit que les nouveaux éléments quand la fenêtre grandit', async () => {
      const shown = ref(first(100))
      const { scope } = setup(() => shown.value)
      await nextTick()

      shown.value = first(150)
      await nextTick()

      expect(calls.attachmentCounts).toHaveBeenCalledTimes(2)
      expect(calls.attachmentCounts.mock.calls[1]![1]).toEqual(
        many.slice(100, 150).map((entry) => entry.id),
      )
      expect(calls.listItemLinkBadges.mock.calls[1]![1]).toHaveLength(50)
      expect(calls.listItemPullRequestsByPublicIDs.mock.calls[1]![1]).toHaveLength(50)
      scope.stop()
    })

    it('regroupe la relecture des badges de liens après un changement de statut', async () => {
      vi.useFakeTimers()
      const source = ref(many.slice(0, 100))
      const { scope } = setup(
        () => new Set(source.value.map((entry) => entry.id)),
        () => source.value,
      )
      await vi.advanceTimersByTimeAsync(0)
      expect(calls.listItemLinkBadges).toHaveBeenCalledTimes(1)

      source.value = source.value.map((entry, index) =>
        index === 3 ? { ...entry, version: 2, status: 'Clôturé' } : entry,
      )
      source.value = source.value.map((entry, index) =>
        index === 4 ? { ...entry, version: 2, status: 'Clôturé' } : entry,
      )
      await vi.advanceTimersByTimeAsync(100)
      expect(calls.listItemLinkBadges).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(300)

      expect(calls.listItemLinkBadges).toHaveBeenCalledTimes(2)
      expect(calls.listItemLinkBadges.mock.calls[1]![1]).toHaveLength(100)
      scope.stop()
      vi.useRealTimers()
    })
  })
})
