import { computed, onScopeDispose, ref, watch } from 'vue'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import {
  api,
  type ItemLinkBadge,
  type ItemPullRequest,
  type OrganizationField,
  type OrganizationItem,
  type OrganizationList,
} from '@/lib/api'
import type { ViewState } from '@/lib/listViews'

type Options = {
  list: () => OrganizationList
  items: () => OrganizationItem[]
  activeItems: () => OrganizationItem[]
  fields: () => Map<string, OrganizationField>
  visibleColumns: () => string[]
  view: () => ViewState
  selectedListId: () => string
  selectedItemId: () => string
  isAdmin: () => boolean
  /** Items mounted by the views; when absent, all the items of the list count. */
  rendered?: () => ReadonlySet<string>
}

/** Side projections of the list: never a second source of writes. */
export function useListEnrichment(options: Options) {
  const activeList = computed(options.list)
  const listItems = computed(options.items)
  const activeItems = computed(options.activeItems)
  const fieldById = computed(options.fields)
  const visibleColumns = computed(options.visibleColumns)
  const viewState = computed(options.view)
  const selectedListId = computed(options.selectedListId)
  const selectedItemId = computed(options.selectedItemId)
  const isAdmin = computed(options.isAdmin)

  // Only the mounted items need their badges: a list of thousands of items no longer triggers
  // dozens of requests. Without a view to tell, all of them count as mounted.
  const targetItems = computed(() => {
    const rendered = options.rendered?.()
    return rendered ? listItems.value.filter((item) => rendered.has(item.id)) : listItems.value
  })
  const targetIds = computed(() => targetItems.value.map((item) => item.id))
  const badgePublicIDs = computed(() =>
    [
      ...new Set(
        targetItems.value
          .filter((item) => item.showPullRequestBadge !== false && item.publicId)
          .map((item) => item.publicId!),
      ),
    ].sort(),
  )
  const chunk = <T>(values: T[], size: number) =>
    Array.from({ length: Math.ceil(values.length / size) }, (_, index) =>
      values.slice(index * size, (index + 1) * size),
    )
  const amountColumns = computed(() =>
    visibleColumns.value.filter((column) => {
      if (!column.startsWith('field:')) return false
      return fieldById.value.get(column.slice('field:'.length))?.type === 'amount'
    }),
  )
  const viewTotals = ref<Awaited<ReturnType<typeof api.organizationViewTotals>> | null>(null)
  let totalsGeneration = 0
  watch(
    () =>
      JSON.stringify([
        activeList.value.id,
        activeItems.value.map((item) => item.id),
        amountColumns.value,
        viewState.value.groupBy,
      ]),
    async () => {
      const generation = ++totalsGeneration
      const columns = amountColumns.value
      if (columns.length === 0) {
        viewTotals.value = null
        return
      }

      try {
        const totals = await api.organizationViewTotals(
          activeList.value.id,
          activeItems.value.map((item) => item.id),
          columns,
          viewState.value.groupBy,
        )
        if (generation === totalsGeneration) viewTotals.value = totals
      } catch {
        if (generation === totalsGeneration) viewTotals.value = null
      }
    },
    { immediate: true },
  )
  const pullRequestsByPublicID = ref<Record<string, ItemPullRequest[]>>({})
  const pullRequestFetched = new Set<string>()
  let pullRequestBatchGeneration = 0
  /** `reset` clears everything (other list); `onlyMissing` only reads the badges still unknown. */
  async function loadPullRequests(reset = false, onlyMissing = false) {
    const generation = ++pullRequestBatchGeneration
    if (reset) {
      pullRequestsByPublicID.value = {}
      pullRequestFetched.clear()
    }
    const publicIDs = badgePublicIDs.value.filter(
      (id) => !onlyMissing || !pullRequestFetched.has(id),
    )
    if (!publicIDs.length || !isAdmin.value) return

    try {
      const results = await Promise.all(
        chunk(publicIDs, 100).map((batch) =>
          api.listItemPullRequestsByPublicIDs(activeList.value.id, batch),
        ),
      )
      if (generation !== pullRequestBatchGeneration) return
      for (const id of publicIDs) pullRequestFetched.add(id)
      pullRequestsByPublicID.value = {
        ...pullRequestsByPublicID.value,
        ...Object.fromEntries(
          results.flat().map((result) => [result.publicId, result.pullRequests]),
        ),
      }
    } catch {
      // A live read that fails keeps the last known badges.
    }
  }
  let pullRequestsList = ''
  watch(
    () => `${selectedListId.value}\u0000${badgePublicIDs.value.join('\u0000')}`,
    () => {
      const changedList = pullRequestsList !== selectedListId.value
      pullRequestsList = selectedListId.value
      void loadPullRequests(changedList, !changedList)
    },
    { immediate: true },
  )
  let pullRequestRefreshTimer: ReturnType<typeof setTimeout> | undefined
  useLiveRefresh(
    (event) => {
      if (event.workspaceId && event.workspaceId !== activeList.value.spaceId) return
      clearTimeout(pullRequestRefreshTimer)
      pullRequestRefreshTimer = setTimeout(() => void loadPullRequests(), 400)
    },
    { only: ['github'] },
  )
  onScopeDispose(() => {
    clearTimeout(pullRequestRefreshTimer)
    clearTimeout(linkBadgeTimer)
    pullRequestBatchGeneration++
  })
  const attachmentCounts = ref<Record<string, number>>({})
  const attachmentFetched = new Set<string>()
  let attachmentCountGeneration = 0
  let attachmentList = ''
  async function fetchAttachmentCounts(onlyMissing: boolean) {
    const generation = ++attachmentCountGeneration
    const listId = activeList.value.id
    if (attachmentList !== listId) {
      attachmentList = listId
      attachmentFetched.clear()
      attachmentCounts.value = {}
    }
    const itemIDs = targetIds.value.filter((id) => !onlyMissing || !attachmentFetched.has(id))
    // Attachments are not shared with members yet.
    if (!itemIDs.length || !isAdmin.value) return

    try {
      const results = await Promise.all(
        chunk(itemIDs, 200).map((batch) => api.attachmentCounts(listId, batch)),
      )
      if (generation !== attachmentCountGeneration) return
      const next = { ...attachmentCounts.value }
      for (const id of itemIDs) {
        delete next[id]
        attachmentFetched.add(id)
      }
      attachmentCounts.value = Object.assign(next, ...results)
    } catch {
      if (generation === attachmentCountGeneration) attachmentCounts.value = {}
    }
  }
  /** Reads the counters of the displayed items again (after an attachment is added or removed). */
  const loadAttachmentCounts = () => fetchAttachmentCounts(false)
  watch(
    () => `${activeList.value.id}\u0000${targetIds.value.join('\u0000')}`,
    () => void fetchAttachmentCounts(true),
    { immediate: true },
  )
  const linkBadges = ref<Record<string, ItemLinkBadge>>({})
  const linkFetchedVersions = new Map<string, string>()
  let linkBadgeGeneration = 0
  let linkBadgeList = ''
  let linkBadgeSelected = ''
  let linkBadgeTimer: ReturnType<typeof setTimeout> | undefined
  async function fetchLinkBadges(onlyMissing: boolean) {
    const generation = ++linkBadgeGeneration
    const listId = activeList.value.id
    if (linkBadgeList !== listId) {
      linkBadgeList = listId
      linkFetchedVersions.clear()
      linkBadges.value = {}
    }
    const itemIDs = targetItems.value.filter(
      (item) => !onlyMissing || !linkFetchedVersions.has(item.id),
    )
    // Relations are not projected with the sharing permissions yet. Keeping the route for
    // administrators only avoids silent 403 responses and any leak of links.
    if (!itemIDs.length || !isAdmin.value) {
      if (!isAdmin.value) linkBadges.value = {}
      return
    }

    try {
      const results = await Promise.all(
        chunk(
          itemIDs.map((item) => item.id),
          200,
        ).map((batch) => api.listItemLinkBadges(listId, batch)),
      )
      if (generation !== linkBadgeGeneration) return
      const next = { ...linkBadges.value }
      for (const item of itemIDs) {
        delete next[item.id]
        linkFetchedVersions.set(item.id, `${item.version}:${item.status}`)
      }
      linkBadges.value = Object.assign(next, ...results)
    } catch {
      if (generation === linkBadgeGeneration) linkBadges.value = {}
    }
  }
  /** Reads the badges of all displayed items again (a blocker changed elsewhere). */
  const loadLinkBadges = () => fetchLinkBadges(false)
  // A finished blocker or a relation added from the panel changes the counters: read again when a
  // status, a version or the open item changes, grouping bursts; an item that appears is only read
  // once, without reading the others again.
  watch(
    () =>
      `${activeList.value.id}\u0000${selectedItemId.value}\u0000${targetItems.value
        .map((item) => `${item.id}:${item.version}:${item.status}`)
        .join('\u0000')}`,
    () => {
      clearTimeout(linkBadgeTimer)
      const changedList = linkBadgeList !== activeList.value.id
      const selectionChanged = linkBadgeSelected !== selectedItemId.value
      linkBadgeSelected = selectedItemId.value
      const stale = targetItems.value.some((item) => {
        const fetched = linkFetchedVersions.get(item.id)
        return fetched !== undefined && fetched !== `${item.version}:${item.status}`
      })
      if (changedList || !(stale || selectionChanged)) {
        void fetchLinkBadges(!changedList)
        return
      }
      linkBadgeTimer = setTimeout(() => void fetchLinkBadges(false), 300)
    },
    { immediate: true },
  )
  const linkBadgeFor = (item: OrganizationItem) => linkBadges.value[item.id]

  const pullRequestsFor = (item: OrganizationItem) =>
    item.showPullRequestBadge === false || !item.publicId
      ? []
      : (pullRequestsByPublicID.value[item.publicId] ?? [])
  return {
    amountColumns,
    viewTotals,
    attachmentCounts,
    loadAttachmentCounts,
    loadLinkBadges,
    pullRequestsFor,
    linkBadgeFor,
  }
}
