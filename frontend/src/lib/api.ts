import {
  downloadBlob,
  json,
  query,
  refreshAccessToken,
  request,
  upload,
  version,
} from '@/lib/api/client'
import { ApiError } from '@/lib/api/client'
import {
  archiveTaskType,
  createTaskType,
  listTaskTypes,
  replaceBaseTaskType,
  retireTaskType,
  restoreTaskType,
  saveTaskType,
} from '@/lib/api/taskTypes'
import { markSummaryItems } from '@/lib/itemCollection'
import {
  changeRecurrenceRule,
  listRecurrenceRules,
  previewRecurrence,
  saveRecurrenceRule,
} from '@/lib/api/recurrence'
import {
  archiveItemTemplate,
  createItemTemplate,
  listItemTemplates,
  restoreItemTemplate,
  saveItemTemplate,
} from '@/lib/api/itemTemplates'
import {
  cacheLists,
  cacheListItems,
  cachedLists,
  cachedListItems,
  clearOfflineData,
  enqueueCreate,
  enqueueUpdate,
  hasPendingOrCompletedCreate,
  upsertCachedItem,
} from '@/pwa/offlineStore'
export { ApiError, STALE_MESSAGE } from '@/lib/api/client'
// Compatible facade for the consumers of @/lib/api.
export * from '@/lib/api/taskTypes'
export * from '@/lib/api/recurrence'
export * from '@/lib/api/itemTemplates'

/** Apps pinned to the left rail, per member (order of the rail). */
/** Filters of the Pull requests page: empty = all. */
export type GitHubPullRequestFilters = {
  workspaceId: string
  repository: string
  state: '' | 'open' | 'closed'
  author: string
  review: '' | 'approved' | 'changes_requested' | 'pending'
  checks: '' | 'success' | 'failure' | 'pending'
}
/** Workflow whose current run and last run are always shown by a list linked to a repository. */
export type PinnedWorkflow = {
  listId: string
  repository: string
  workflowId: number
  workflowName?: string
}
export type GitHubAppPreferences = {
  pullRequestFilters: GitHubPullRequestFilters
  pinnedWorkflows: PinnedWorkflow[]
}
export type HomeWidget = 'deadlines' | 'to-process'
export type HomeAppPreferences = { widgets: HomeWidget[] }
export type AppPreferences = {
  version: number
  pinned: string[]
  github?: GitHubAppPreferences
  home?: HomeAppPreferences
}
/** Partial update: an absent part is kept by the server. */
export type AppPreferencesUpdate = {
  version: number
  pinned?: string[]
  github?: GitHubAppPreferences
  home?: HomeAppPreferences
}

export type CalendarAllDayReminder = 'none' | 'same-day-9h' | 'day-before-9h' | 'week-before-9h'
export type CalendarTimedReminder = 'none' | 'at-time' | '15m' | '30m' | '1h' | '1d'
/** Global iCal subscription: included lists, reminders and state of the private address. */
export type CalendarFeed = {
  version: number
  listIds: string[]
  allDayReminder: CalendarAllDayReminder
  timedReminder: CalendarTimedReminder
  /** A subscription address is published; its token is never read back. */
  active: boolean
  tokenHint?: string
  tokenCreatedAt?: string
  /** Refresh rate suggested to calendars (ISO 8601 duration). */
  refreshInterval: string
}
export type CalendarFeedUpdate = Pick<
  CalendarFeed,
  'version' | 'listIds' | 'allDayReminder' | 'timedReminder'
>
/** The only response that contains the token: Girdra only keeps its hash. */
export type CalendarToken = { feed: CalendarFeed; token: string; path: string }

export type SavedView = {
  id: string
  ownerId: string
  name: string
  domain: string
  filters: Record<string, string>
  sort: string
  groupBy: string
  density: 'confortable' | 'compact'
  configuration?: ViewConfiguration
  /** `template`: view template, stored outside any list. */
  location?: { level: 'list'; id: string } | { level: 'template'; id?: string }
  pinned?: boolean
  protected?: boolean
  default?: boolean
  icon?: string
  order?: number
  version: number
  archivedAt?: string
  createdAt?: string
}
export type SavedViewCreate = Omit<SavedView, 'id' | 'ownerId' | 'version'> & { id?: string }
export type ViewFilterExpressionGroup = {
  id: string
  parentId?: string
  logic: 'and' | 'or'
  order: number
}
export type ViewFilterExpressionFilter = {
  parentId?: string
  order: number
  field: string
  operator: string
  values: string[]
}
export type ViewFilterExpression = {
  logic: 'and' | 'or'
  groups: ViewFilterExpressionGroup[]
  filters: ViewFilterExpressionFilter[]
}
export type ViewConfiguration = {
  kind: 'list' | 'board' | 'table' | 'cards' | 'calendar'
  listIds: string[]
  columns: Array<{ field: string; label?: string }>
  /** Filters persist with a view; completedAt supports absolute and relative day comparisons. */
  filters: Array<{ field: string; operator: string; values: string[] }>
  /** How completed filters are combined; absent legacy values mean all conditions (AND). */
  filterLogic?: 'and' | 'or'
  /** Nested boolean expression; when present it replaces the legacy flat filters/filterLogic. */
  filterExpression?: ViewFilterExpression
  sorts: Array<{ field: string; direction: 'asc' | 'desc' }>
  groupBy?: string
  density: 'comfortable' | 'compact'
  /** Display of the children; absent = separate rows. */
  children?: 'separate' | 'grouped' | 'tree' | 'roots'
  /** Hides the items whose status is done or closed. */
  hideClosed?: boolean
  /** Statuses shown by a Board; absent or empty means all. */
  visibleStatuses?: string[]
  /** Board: also shows the empty columns; absent means hidden. */
  showEmptyColumns?: boolean
}
export type DashboardWidget = {
  id: string
  title: string
  kind: 'count' | 'sum' | 'average' | 'distribution' | 'progress' | 'deadline'
  field?: string
}
export type ProductivityDashboard = {
  id: string
  ownerId: string
  name: string
  listIds: string[]
  widgets: DashboardWidget[]
  version: number
}
export type ProductivityDashboardReadModel = {
  dashboard: ProductivityDashboard
  widgets: Array<{
    id: string
    title: string
    kind: DashboardWidget['kind']
    count?: number
    value?: number
    amount?: string
    byValue?: Record<string, number>
    dueAt?: string
    progress?: number
  }>
}
export const listProductivityDashboards = () => request<ProductivityDashboard[]>('/v1/dashboards')
export const createProductivityDashboard = (
  body: Pick<ProductivityDashboard, 'name' | 'listIds' | 'widgets'>,
) => request<ProductivityDashboard>('/v1/dashboards', json('POST', body))
export const getProductivityDashboard = (id: string) =>
  request<ProductivityDashboardReadModel>(`/v1/dashboards/${encodeURIComponent(id)}/read-model`)
export type FollowUpList = {
  id: string
  ownerId: string
  name: string
  description: string
  domain: string
  order: number
  resources: Array<{ domain: string; id: string }>
  version: number
  archivedAt?: string
}
export const listSavedViews = (domain?: string) =>
  request<SavedView[]>(`/v1/saved-views${domain ? `?domain=${encodeURIComponent(domain)}` : ''}`)
const standardViewInitializations = new Map<string, Promise<SavedView[]>>()
export const ensureStandardViews = (listId: string) => {
  const pending = standardViewInitializations.get(listId)
  if (pending) return pending

  const requestPromise = request<SavedView[]>(
    '/v1/saved-views/ensure-standard',
    json('POST', { listId }),
  )
  standardViewInitializations.set(listId, requestPromise)
  const clear = () => {
    if (standardViewInitializations.get(listId) === requestPromise)
      standardViewInitializations.delete(listId)
  }
  void requestPromise.then(clear, clear)

  return requestPromise
}
export const createSavedView = (body: SavedViewCreate) =>
  request<SavedView>('/v1/saved-views', { method: 'POST', body: JSON.stringify(body) })
export const archiveSavedView = (id: string, version: number) =>
  request<SavedView>(`/v1/saved-views/${id}/archive`, {
    method: 'POST',
    body: JSON.stringify({ version }),
  })
export const listFollowUpLists = () => request<FollowUpList[]>('/v1/follow-up-lists')
export type WorkflowValue = {
  type: 'string' | 'number' | 'boolean' | 'date'
  literal?: unknown
  reference?: string
}
export type WorkflowDefinition = {
  id: string
  ownerId: string
  workspaceId: string
  name: string
  version: number
  active: boolean
  archivedAt?: string
  triggers: Array<{
    kind: string
    source: string
    event: string
    status?: string
    days?: number
    locationId?: string
    conditions?: Array<{ field: string; equals: string }>
  }>
  variables: Array<{ name: string; type: WorkflowValue['type'] }>
  actions: Array<{ tool: string; parameters: Record<string, WorkflowValue> }>
  retry: { maxAttempts: number; initialDelay: number; maxDelay: number }
}
export type WorkflowCreate = Pick<
  WorkflowDefinition,
  'name' | 'triggers' | 'variables' | 'actions' | 'retry'
> & { workspaceId: string; version: number }
export const listWorkflows = (workspaceId: string) =>
  request<WorkflowDefinition[]>(`/v1/workflows${query({ workspaceId })}`)
export const createWorkflow = (body: WorkflowCreate) =>
  request<WorkflowDefinition>('/v1/workflows', json('POST', body))
export const setWorkflowActive = (value: WorkflowDefinition, active: boolean) =>
  request<WorkflowDefinition>(
    `/v1/workflows/${encodeURIComponent(value.id)}/${active ? 'activate' : 'pause'}${query({
      workspaceId: value.workspaceId,
    })}`,
    json('POST', { version: value.version }),
  )
export type ListStatus = {
  id: string
  name: string
  color?: string
  group: 'active' | 'done' | 'closed'
}
export type StatusSet = {
  id: string
  name: string
  statuses: ListStatus[]
}
export type OrganizationList = {
  id: string
  /** Readable segment of the address; when absent or empty, the address uses the id. */
  slug?: string
  ownerId: string
  name: string
  description: string
  domain: string
  icon: string
  color: string
  visibility: 'private' | 'shared'
  sharedWith?: string[]
  commands: OrganizationListCommand[]
  capability?: 'managed' | 'projected'
  statuses?: ListStatus[]
  statusSets?: StatusSet[]
  spaceId?: string
  folderId?: string
  order?: number
  itemOpenMode?: ItemOpenMode
  pullRequestClosingStatusId?: string
  itemPrefix?: string
  version: number
  archivedAt?: string
  /** Right of the signed-in member; `path` when only a part of the list is shared with them. */
  /** `path`: only a part is shared; `views`: only views are. */
  access?: AccessPermission | 'path' | 'views'
}
export type OrganizationSpace = {
  id: string
  slug?: string
  ownerId: string
  name: string
  description: string
  icon: string
  color: string
  order: number
  itemOpenMode?: ItemOpenMode
  version: number
  archivedAt?: string
}
export type ItemOpenMode = 'panel' | 'modal' | 'fullscreen'
export type OrganizationFolder = {
  id: string
  slug?: string
  ownerId: string
  spaceId: string
  name: string
  icon: string
  color: string
  order: number
  version: number
  archivedAt?: string
}
export type OrganizationListCommand = {
  id: string
  label: string
  kind: 'open-list' | 'create-item' | 'apply-view' | 'open-dashboard'
  targetId?: string
  itemType?: string
  shortcut?: string
  archived?: boolean
}
export type CustomValue = {
  type: string
  text?: string
  number?: number
  /** Amount in cents. */
  amount?: number
  date?: string
  checkbox?: boolean
  option?: string
  options?: string[]
  relation?: {
    domain: string
    id: string
    label?: string
    available?: boolean
    archived?: boolean
  }
}
export type RelationChoice = {
  domain: 'referentiel' | 'item'
  id: string
  label: string
  available: boolean
  archived: boolean
}
/** Line to check of a checklist; `id` empty for a new line. */
export type ChecklistEntry = { id: string; text: string; checked: boolean }
/** Named checklist, part of the item. */
export type Checklist = { id: string; name: string; entries: ChecklistEntry[] }
export type ChecklistProgress = { done: number; total: number }
export type OrganizationItem = {
  id: string
  publicId?: string
  listId: string
  type: string
  title: string
  description: string
  status: string
  order: number
  parentId?: string
  parentType?: string
  depth?: number
  isParent?: boolean
  dueAt?: string
  completedAt?: string
  owner?: string
  /** Assigned members, by id; `owner` for the owner. */
  assignees?: string[]
  fields?: Record<string, CustomValue>
  showPullRequestBadge?: boolean
  /** Checklists of the item, in display order. */
  checklists?: Checklist[]
  /** Checked lines out of the total; absent without a checklist. */
  checklistProgress?: ChecklistProgress
  sourceRef?: { domain: string; id: string }
  source?: {
    available: boolean
    archived?: boolean
    title?: string
    status?: string
    statusGroup?: 'active' | 'done' | 'closed'
    /** Amount in cents. */
    amountCents?: number
    date?: string
    completedAt?: string
    itemId?: string
    listId?: string
    readOnly?: boolean
    version?: number
    fields?: Record<string, CustomValue>
  }
  version: number
  createdAt?: string
  updatedAt?: string
  archivedAt?: string
  /** Right of the signed-in member on the item; absent for an administrator. */
  access?: AccessPermission
  /** Parent row shown only as a path to a shared item, without its content. */
  accessPath?: boolean
  /** Local marker: the change is waiting in the offline queue. */
  offlinePending?: boolean
  /** Local marker: a visible optimistic write is waiting for the confirmation of the server. */
  localWritePending?: boolean
  /** Local marker: the sync snapshot leaves out the description already read through REST. */
  syncSnapshotPartial?: boolean
}
export type AssigneeCandidate = { memberId: string; access: boolean }
export type GlobalSearchResult = { item: OrganizationItem; excerpt: string; highlight: string }
export type ViewAmountTotal = { sumCents: number; averageCents: number; count: number }
export type ViewTotals = {
  total: Record<string, ViewAmountTotal>
  groups: Record<string, Record<string, ViewAmountTotal>>
}
export type ItemComment = {
  id: string
  itemId: string
  body: string
  author: string
  /** The thread: a comment with no visibility is internal. */
  visibility?: 'internal' | 'public'
  parentId?: string
  /** The portal identity of a public comment written by a visitor. */
  visitor?: { id: string; login: string; avatarUrl: string }
  version: number
  createdAt: string
  updatedAt: string
  archivedAt?: string
}
export type ItemCommentPage = { items: ItemComment[]; nextCursor?: string }
export type ItemLinkKind = 'related' | 'blocks' | 'duplicate' | 'web'
export type ItemLink = {
  id: string
  ownerId: string
  itemId: string
  targetItemId?: string
  kind: ItemLinkKind
  url?: string
  title?: string
  target?: {
    id: string
    publicId?: string
    title: string
    status: string
    archived: boolean
  }
  inverse?: boolean
  createsCycle?: boolean
  version: number
  archivedAt?: string
  createdAt: string
  updatedAt: string
  history?: ItemLinkHistory[]
  application?: 'github'
  applicationKind?: 'pull-request' | 'issue' | 'commit'
  applicationState?: string
}
/** Active relations of an item, projected for the list views. */
export type ItemLinkBadge = { related: number; blockedBy: number; blocking: number }
export type ItemLinkHistory = {
  linkId: string
  kind: ItemLinkKind
  action: 'created' | 'updated' | 'removed'
  actor: string
  at: string
}
export type OrganizationField = {
  id: string
  listId: string
  name: string
  type: string
  order?: number
  default?: CustomValue
  validation?: Record<string, string>
  options?: string[]
  provenance?: string
  version: number
  archivedAt?: string
}
export type FieldInput = {
  name: string
  type: string
  default?: CustomValue
  validation?: Record<string, string>
  options?: string[]
  order?: number
}
export const listOrganizationLists = async (archived = false) => {
  try {
    const lists = await request<OrganizationList[]>(`/v1/lists${query({ archived })}`)
    if (!archived) await cacheLists(lists).catch(() => undefined)
    return lists
  } catch (cause) {
    if (archived || !(cause instanceof ApiError) || cause.status !== 0) throw cause
    const cached = await cachedLists().catch(() => [])
    if (cached.length) return cached
    throw cause
  }
}
export const completeOrganizationItem = (
  id: string,
  body: { version: number; occurredAt: string },
) => request<OrganizationItem>(`/v1/items/${encodeURIComponent(id)}/complete`, json('POST', body))
export const updateOrganizationList = (
  list: OrganizationList,
  commands: OrganizationListCommand[],
  changes?: { pullRequestClosingStatusId?: string; itemPrefix?: string },
) =>
  request<OrganizationList>(
    `/v1/lists/${encodeURIComponent(list.id)}`,
    json('PUT', {
      name: list.name,
      description: list.description,
      domain: list.domain,
      icon: list.icon,
      color: list.color,
      visibility: list.visibility,
      sharedWith: list.sharedWith ?? [],
      commands,
      statusSets: list.statusSets ?? [],
      itemOpenMode: list.itemOpenMode,
      ...(changes?.pullRequestClosingStatusId !== undefined
        ? { pullRequestClosingStatusId: changes.pullRequestClosingStatusId }
        : {}),
      ...(changes?.itemPrefix !== undefined ? { itemPrefix: changes.itemPrefix } : {}),
      version: list.version,
    }),
  )
export type ListDetails = Pick<OrganizationList, 'name' | 'description' | 'icon' | 'color'> &
  Partial<Pick<OrganizationList, 'itemOpenMode' | 'slug'>>
export const createOrganizationList = (
  body: ListDetails & { spaceId?: string; folderId?: string; order?: number; itemPrefix?: string },
) => request<OrganizationList>('/v1/lists', json('POST', body))
export const listItemPrefixes = () => request<string[]>('/v1/item-prefixes')
export const createItemPrefix = (prefix: string) =>
  request<string[]>('/v1/item-prefixes', json('POST', { prefix }))
export const saveOrganizationList = (list: OrganizationList, details: ListDetails) =>
  request<OrganizationList>(
    `/v1/lists/${encodeURIComponent(list.id)}`,
    json('PUT', {
      ...details,
      domain: list.domain,
      visibility: list.visibility,
      sharedWith: list.sharedWith ?? [],
      itemOpenMode: details.itemOpenMode ?? list.itemOpenMode,
      version: list.version,
    }),
  )
export const moveOrganizationList = (
  list: OrganizationList,
  place: { spaceId?: string; folderId?: string; order: number },
) =>
  request<OrganizationList>(
    `/v1/lists/${encodeURIComponent(list.id)}/move`,
    json('POST', { ...place, version: list.version }),
  )
export const archiveOrganizationList = (list: OrganizationList) =>
  request<OrganizationList>(
    `/v1/lists/${encodeURIComponent(list.id)}/archive`,
    json('POST', { version: list.version }),
  )
export const restoreOrganizationList = (list: OrganizationList) =>
  request<OrganizationList>(
    `/v1/lists/${encodeURIComponent(list.id)}/restore`,
    json('POST', { version: list.version }),
  )
export type SpaceDetails = Pick<OrganizationSpace, 'name' | 'description' | 'icon' | 'color'> &
  Partial<Pick<OrganizationSpace, 'itemOpenMode' | 'slug'>>
export type FolderDetails = Pick<OrganizationFolder, 'name' | 'icon' | 'color'> &
  Partial<Pick<OrganizationFolder, 'slug'>>
export const listOrganizationSpaces = (archived: boolean | 'all' = false) =>
  request<OrganizationSpace[]>(
    `/v1/spaces${query({ archived: archived === 'all' ? undefined : archived })}`,
  )
export const createOrganizationSpace = (body: SpaceDetails & { order?: number }) =>
  request<OrganizationSpace>('/v1/spaces', json('POST', body))
export const saveOrganizationSpace = (
  space: OrganizationSpace,
  changes: Partial<SpaceDetails & { order: number }>,
) =>
  request<OrganizationSpace>(
    `/v1/spaces/${encodeURIComponent(space.id)}`,
    json('PUT', {
      name: space.name,
      description: space.description,
      icon: space.icon,
      color: space.color,
      order: space.order,
      itemOpenMode: space.itemOpenMode,
      ...changes,
      version: space.version,
    }),
  )
export const archiveOrganizationSpace = (space: OrganizationSpace) =>
  request<OrganizationSpace>(
    `/v1/spaces/${encodeURIComponent(space.id)}/archive`,
    json('POST', { version: space.version }),
  )
export const restoreOrganizationSpace = (space: OrganizationSpace) =>
  request<OrganizationSpace>(
    `/v1/spaces/${encodeURIComponent(space.id)}/restore`,
    json('POST', { version: space.version }),
  )
export const listOrganizationFolders = (archived: boolean | 'all' = false) =>
  request<OrganizationFolder[]>(
    `/v1/folders${query({ archived: archived === 'all' ? undefined : archived })}`,
  )
export const createOrganizationFolder = (
  body: FolderDetails & { spaceId: string; order?: number },
) => request<OrganizationFolder>('/v1/folders', json('POST', body))
export const saveOrganizationFolder = (
  folder: OrganizationFolder,
  changes: Partial<FolderDetails & { order: number }>,
) =>
  request<OrganizationFolder>(
    `/v1/folders/${encodeURIComponent(folder.id)}`,
    json('PUT', {
      name: folder.name,
      icon: folder.icon,
      color: folder.color,
      order: folder.order,
      ...changes,
      version: folder.version,
    }),
  )
export const moveOrganizationFolder = (
  folder: OrganizationFolder,
  destination: { spaceId: string; order: number },
) =>
  request<OrganizationFolder>(
    `/v1/folders/${encodeURIComponent(folder.id)}/move`,
    json('POST', { ...destination, version: folder.version }),
  )
export const archiveOrganizationFolder = (folder: OrganizationFolder) =>
  request<OrganizationFolder>(
    `/v1/folders/${encodeURIComponent(folder.id)}/archive`,
    json('POST', { version: folder.version }),
  )
export const restoreOrganizationFolder = (folder: OrganizationFolder) =>
  request<OrganizationFolder>(
    `/v1/folders/${encodeURIComponent(folder.id)}/restore`,
    json('POST', { version: folder.version }),
  )
export type OrganizationHierarchyOrderKind = 'space' | 'folder' | 'list'
export type OrganizationHierarchyOrderTarget = {
  id: string
  version: number
  order: number
}
export const reorderOrganizationHierarchy = (
  kind: OrganizationHierarchyOrderKind,
  targets: OrganizationHierarchyOrderTarget[],
) =>
  request<{ id: string; version: number; order: number }[]>(
    '/v1/hierarchy/reorder',
    json('POST', { kind, targets }),
  )
export type ItemChanges = Partial<
  Pick<
    OrganizationItem,
    | 'title'
    | 'description'
    | 'status'
    | 'order'
    | 'type'
    | 'fields'
    | 'owner'
    | 'assignees'
    | 'showPullRequestBadge'
    | 'checklists'
  >
> & { listId?: string; dueAt?: string | null; completedAt?: string | null }
export type ItemBulkChanges = Partial<
  Pick<OrganizationItem, 'title' | 'description' | 'status' | 'type' | 'owner'>
> & {
  dueAt?: string | null
  fields?: Record<string, CustomValue | null>
}
export type ItemBulkResult = {
  items: Array<{ id: string; version: number; order: number; completedAt: string | null }>
  reload?: boolean
}
export const saveOrganizationItem = async (item: OrganizationItem, changes: ItemChanges) => {
  if (item.offlinePending && (await hasPendingOrCompletedCreate(item.id)))
    return enqueueUpdate(item, changes)

  const body = {
    listId: item.listId,
    type: item.type,
    title: item.title,
    // Absent from an item of a light list: the server then keeps the saved description.
    ...(item.syncSnapshotPartial ? {} : { description: item.description ?? '' }),
    status: item.status ?? '',
    order: item.order ?? 0,
    dueAt: item.dueAt ?? null,
    completedAt: item.completedAt ?? null,
    owner: item.owner ?? '',
    // When absent, the assigned people are kept by the server.
    ...(item.assignees ? { assignees: item.assignees } : {}),
    fields: item.fields ?? {},
    showPullRequestBadge: item.showPullRequestBadge ?? true,
    ...(item.sourceRef ? { sourceRef: item.sourceRef } : {}),
    ...changes,
    version: item.version,
  }
  try {
    const saved = await request<OrganizationItem>(
      `/v1/items/${encodeURIComponent(item.id)}`,
      json('PUT', body),
    )
    await upsertCachedItem(saved).catch(() => undefined)
    return saved
  } catch (cause) {
    if (!(cause instanceof ApiError) || cause.status !== 0) throw cause
    const list = (await cachedLists()).find((entry) => entry.id === item.listId)
    if (!offlineWritableList(list) || item.sourceRef) throw cause
    return enqueueUpdate(item, changes, true)
  }
}
export const bulkUpdateOrganizationItems = (
  listId: string,
  items: Array<{ id: string; version: number; order?: number }>,
  changes: ItemBulkChanges,
) => {
  const { dueAt, ...rest } = changes
  return request<ItemBulkResult>(
    '/v1/items/bulk-update',
    json('POST', {
      listId,
      items,
      changes: {
        ...rest,
        ...(dueAt !== undefined ? (dueAt === null ? { clearDueAt: true } : { dueAt }) : {}),
      },
    }),
  )
}
export const saveOrganizationListStatuses = (
  list: OrganizationList,
  statuses: Array<Omit<ListStatus, 'id'> & { id?: string }>,
  statusSets: StatusSet[] = list.statusSets ?? [],
  statusMapping: Record<string, string> = {},
) =>
  request<OrganizationList>(
    `/v1/lists/${encodeURIComponent(list.id)}`,
    json('PUT', {
      name: list.name,
      description: list.description,
      icon: list.icon,
      color: list.color,
      domain: list.domain,
      visibility: list.visibility,
      sharedWith: list.sharedWith ?? [],
      statuses,
      statusSets,
      statusMapping,
      version: list.version,
    }),
  )
export const listOrganizationItems = async (
  listId: string,
  archived = false,
  options: { summary?: boolean } = {},
) => {
  if (archived) return request<OrganizationItem[]>(`/v1/items${query({ listId, archived })}`)
  const summary = options.summary === true
  try {
    // The cache read starts with the request: it does not add to the network wait.
    const [loaded, known] = await Promise.all([
      request<OrganizationItem[]>(
        `/v1/items${query({ listId, archived: false, ...(summary ? { summary: true } : {}) })}`,
      ),
      summary ? cachedListItems(listId).catch(() => undefined) : undefined,
    ])
    // Descriptions already read stay available, also offline.
    const items = summary ? markSummaryItems(loaded, known) : loaded
    return await cacheListItems(listId, items).catch(() => items)
  } catch (cause) {
    if (!(cause instanceof ApiError) || cause.status !== 0) throw cause
    const cached = await cachedListItems(listId).catch(() => undefined)
    if (cached) return cached
    throw cause
  }
}
export const globalSearchItems = (filters: {
  q: string
  listId?: string
  type?: string
  status?: string
  includeArchived?: boolean
}) =>
  request<GlobalSearchResult[]>(
    `/v1/search${query({
      q: filters.q,
      listId: filters.listId,
      type: filters.type,
      status: filters.status,
      includeArchived: filters.includeArchived ? 'true' : undefined,
    })}`,
  )
export type SyncCacheKey = {
  key: string
  keyId: string
  algorithm: string
}
export const getSyncCacheKey = () => request<SyncCacheKey>('/v1/sync/cache-key')

export const organizationViewTotals = (
  listId: string,
  itemIds: string[],
  columns: string[],
  groupBy = '',
) =>
  request<ViewTotals>('/v1/items/view-totals', json('POST', { listId, itemIds, columns, groupBy }))
const offlineWritableList = (list?: OrganizationList) =>
  Boolean(list && list.capability !== 'projected')
export const createOrganizationItem = async (
  listId: string,
  type: string,
  title: string,
  parentId?: string,
  options?: {
    dueAt?: string
    fields?: Record<string, CustomValue>
    description?: string
    idempotencyKey?: string
    itemPrefix?: string
  },
) => {
  const idempotencyKey = options?.idempotencyKey ?? crypto.randomUUID()
  const body = {
    type,
    title,
    ...(parentId ? { parentId } : {}),
    ...(options?.dueAt ? { dueAt: options.dueAt } : {}),
    ...(options?.fields ? { fields: options.fields } : {}),
    ...(options?.description ? { description: options.description } : {}),
    ...(options?.itemPrefix ? { itemPrefix: options.itemPrefix } : {}),
    idempotencyKey,
  }
  try {
    const created = await request<OrganizationItem>(
      `/v1/items${query({ listId })}`,
      json('POST', body),
    )
    await upsertCachedItem(created).catch(() => undefined)
    return created
  } catch (cause) {
    if (!(cause instanceof ApiError) || cause.status !== 0) throw cause
    const list = (await cachedLists()).find((entry) => entry.id === listId)
    if (!offlineWritableList(list)) throw cause
    const items = (await cachedListItems(listId)) ?? []
    const now = new Date().toISOString()
    return enqueueCreate({
      id: idempotencyKey,
      listId,
      type,
      title,
      description: options?.description ?? '',
      status: '',
      order: items.length,
      ...(parentId ? { parentId } : {}),
      ...(options?.dueAt ? { dueAt: options.dueAt } : {}),
      ...(options?.fields ? { fields: options.fields } : {}),
      version: 0,
      createdAt: now,
      updatedAt: now,
    })
  }
}
export const getOrganizationItem = (id: string) =>
  request<OrganizationItem>(`/v1/items/${encodeURIComponent(id)}`)
/** Item named by its public number (TASK-12), whatever its list. */
export const getOrganizationItemByPublicId = (publicId: string) =>
  request<OrganizationItem>(`/v1/items/by-public-id/${encodeURIComponent(publicId)}`)
export const listItemComments = (
  itemId: string,
  q = '',
  archived = false,
  cursor = '',
  limit = 50,
) =>
  request<ItemCommentPage>(
    `/v1/items/${encodeURIComponent(itemId)}/comments${query({ q, archived, cursor, limit })}`,
  )
export const createItemComment = (
  itemId: string,
  body: string,
  visibility: 'internal' | 'public' = 'internal',
) =>
  request<ItemComment>(
    `/v1/items/${encodeURIComponent(itemId)}/comments`,
    json('POST', { body, visibility }),
  )
export const updateItemComment = (comment: ItemComment, body: string) =>
  request<ItemComment>(
    `/v1/items/${encodeURIComponent(comment.itemId)}/comments/${encodeURIComponent(comment.id)}`,
    json('PUT', { body, version: comment.version }),
  )
export const archiveItemComment = (comment: ItemComment) =>
  request<ItemComment>(
    `/v1/items/${encodeURIComponent(comment.itemId)}/comments/${encodeURIComponent(comment.id)}/archive`,
    json('POST', { version: comment.version }),
  )
export const listItemLinks = (itemId: string) =>
  request<ItemLink[]>(`/v1/items/${encodeURIComponent(itemId)}/links`)
export const listItemLinkBadges = (listId: string, itemIds: string[]) =>
  request<Record<string, ItemLinkBadge>>(
    `/v1/item-link-badges${query({ listId, itemIds: itemIds.join(',') })}`,
  )
export const listItemLinkHistory = (itemId: string) =>
  request<ItemLinkHistory[]>(`/v1/items/${encodeURIComponent(itemId)}/links/history`)
export const createItemLink = (
  itemId: string,
  link: Pick<ItemLink, 'kind' | 'targetItemId' | 'url' | 'title' | 'inverse'>,
) => request<ItemLink>(`/v1/items/${encodeURIComponent(itemId)}/links`, json('POST', link))
export const updateItemLink = (itemId: string, link: ItemLink) =>
  request<ItemLink>(
    `/v1/items/${encodeURIComponent(itemId)}/links/${encodeURIComponent(link.id)}`,
    json('PUT', {
      kind: link.kind,
      targetItemId: link.targetItemId,
      url: link.url,
      title: link.title,
      inverse: link.inverse,
      version: link.version,
    }),
  )
export const archiveItemLink = (itemId: string, link: ItemLink) =>
  request<ItemLink>(
    `/v1/items/${encodeURIComponent(itemId)}/links/${encodeURIComponent(link.id)}/archive`,
    json('POST', { version: link.version }),
  )

/** GitHub pull request that mentions an item by its number. */
export type ItemPullRequest = {
  repository: string
  number: number
  title: string
  url: string
  state: string
  draft: boolean
  merged: boolean
  /**
   * True for the first number introduced by `Closes`, the fallback trigger if no Actions rule
   * covers the repository/list.
   */
  closing: boolean
  reviewState: string
  checksState: string
  updatedAt: string
  mergedAt?: string
}
export type ItemPullRequestsByPublicID = {
  publicId: string
  pullRequests: ItemPullRequest[]
}
export const listItemPullRequests = (id: string) =>
  request<ItemPullRequest[]>(`/v1/items/${encodeURIComponent(id)}/pull-requests`)
export type GitHubIssueLink = {
  id: string
  workspaceId: string
  itemId: string
  repository: string
  issueNumber: number
  issueTitle: string
  issueUrl: string
  state: string
  stateReason?: string
}
export const listGitHubIssueLinks = (workspaceId: string) =>
  request<GitHubIssueLink[]>(`/v1/github/issue-links${query({ workspaceId })}`)
export const listItemPullRequestsByPublicIDs = (listId: string, publicIds: string[]) =>
  request<ItemPullRequestsByPublicID[]>(
    '/v1/items/pull-requests/batch',
    json('POST', { listId, publicIds }),
  )
export const archiveOrganizationItem = (item: OrganizationItem) =>
  request<OrganizationItem>(
    `/v1/items/${encodeURIComponent(item.id)}/archive`,
    json('POST', { version: item.version }),
  )
export const restoreOrganizationItem = (item: OrganizationItem) =>
  request<OrganizationItem>(
    `/v1/items/${encodeURIComponent(item.id)}/restore`,
    json('POST', { version: item.version }),
  )
export const setOrganizationItemParent = (item: OrganizationItem, parentId?: string) =>
  request<OrganizationItem>(
    `/v1/items/${encodeURIComponent(item.id)}/parent`,
    json('PUT', { parentId: parentId ?? '', version: item.version }),
  )
export const createOrganizationField = (listId: string, field: FieldInput) =>
  request<OrganizationField>(
    `/v1/fields${query({ listId })}`,
    json('POST', {
      name: field.name,
      type: field.type,
      order: field.order ?? 0,
      ...(field.default ? { default: field.default } : {}),
      ...(field.validation ? { validation: field.validation } : {}),
      ...(field.options?.length ? { options: field.options } : {}),
    }),
  )
export const saveOrganizationField = (field: OrganizationField, changes: Partial<FieldInput>) =>
  request<OrganizationField>(
    `/v1/fields/${encodeURIComponent(field.id)}`,
    json('PUT', {
      listId: field.listId,
      name: changes.name ?? field.name,
      type: field.type,
      order: changes.order ?? field.order ?? 0,
      default: changes.default ?? field.default,
      validation: changes.validation ?? field.validation,
      options: changes.options ?? field.options ?? [],
      version: field.version,
    }),
  )
export const archiveOrganizationField = (field: OrganizationField) =>
  request<OrganizationField>(
    `/v1/fields/${encodeURIComponent(field.id)}/archive`,
    json('POST', { version: field.version }),
  )
export const listOrganizationFields = (listId: string) =>
  request<OrganizationField[]>(`/v1/fields${query({ listId })}`)

import type {
  Attachment,
  AttachmentOwner,
  AuthSession,
  AccessGrant,
  AccessLevel,
  AccessPermission,
  HouseholdInviteInput,
  HouseholdInviteResult,
  HouseholdMember,
  Dashboard,
  Connector,
  GirdraNotification,
  Option,
  OptionCreateInput,
  OptionUpdateInput,
  PortalHost,
  PortalSession,
  PortalVisitorAdmin,
  PortalPublication,
  PublicComment,
  PortalReactions,
  PortalVoteState,
  PortalVoteTotals,
  PublicItemPage,
  MyPortalRequest,
  PortalRequestInput,
  PortalRequestQueueItem,
  PublicItem,
  PublicList,
  RuntimeSettings,
  RuntimeSettingsUpdate,
  UpdateStatus,
  SetupInput,
  SignInMethods,
  LoginResult,
  PasswordLink,
  NotificationSubscription,
  WebPushConfiguration,
  WebPushSubscriptionInput,
} from '@/types/api'

export type AccountSession = {
  id: string
  device: string
  application?: string
  approxIp?: string
  issuedAt: string
  lastUsedAt: string
}

export type AccountPasskey = {
  id: string
  displayName: string
  createdAt: string
  lastUsedAt?: string
}

export type PasskeyRegistrationOptions = {
  challengeId: string
  challenge: string
  user: PublicKeyCredentialUserEntityJSON
  [key: string]: unknown
}

export type PublicKeyCredentialJSON = {
  id: string
  rawId: string
  type: string
  authenticatorAttachment: string | null
  response: {
    clientDataJSON: string
    attestationObject: string
    transports?: AuthenticatorTransport[]
  }
  clientExtensionResults: AuthenticationExtensionsClientOutputs
}

export type PasskeyLoginOptions = {
  challengeId: string
  challenge: string
  allowCredentials?: Array<{
    id: string
    type: PublicKeyCredentialType
    transports?: AuthenticatorTransport[]
  }>
  [key: string]: unknown
}

export type PublicKeyCredentialAssertionJSON = {
  id: string
  rawId: string
  type: string
  authenticatorAttachment: string | null
  response: {
    clientDataJSON: string
    authenticatorData: string
    signature: string
    userHandle: string | null
  }
  clientExtensionResults: AuthenticationExtensionsClientOutputs
}

export { itemHasOfflineUpdateIntent, syncOfflineOperations } from '@/lib/api/offline'

export type AuthorizedMcpClient = {
  id: string
  name: string
  scopes: string[]
}
export type OIDCApplication = {
  clientId: string
  key: string
  name: string
  redirectUris: string[]
  applicationRoles: string[]
  roleMappings: Record<string, string>
  credentialGrantPolicy?: {
    maxTtlSeconds?: number
    revocationVersion?: number
    allowedRpIds?: string[]
    allowedClaims?: string[]
    allowedScopes?: string[]
    allowedActions?: string[]
  }
  version: number
  createdAt: string
  archivedAt?: string
}
export type HouseholdOIDCApplication = Pick<
  OIDCApplication,
  'key' | 'name' | 'applicationRoles' | 'roleMappings'
>
export type SecurityAuditEvent = {
  id: string
  actor: string
  action: string
  resource: string
  outcome: string
  createdAt: string
}

export const api = {
  listOIDCApplications: () => request<{ applications: OIDCApplication[] }>('/auth/oidc-apps'),
  createOIDCApplication: (input: Pick<OIDCApplication, 'key' | 'name' | 'redirectUris'>) =>
    request<OIDCApplication>('/auth/oidc-apps', json('POST', input)),
  updateOIDCApplication: (
    key: string,
    input: Pick<OIDCApplication, 'name' | 'redirectUris' | 'version'>,
  ) => request<OIDCApplication>(`/auth/oidc-apps/${encodeURIComponent(key)}`, json('PUT', input)),
  configureOIDCApplicationRoles: (
    key: string,
    input: Pick<OIDCApplication, 'applicationRoles' | 'roleMappings' | 'version'>,
  ) =>
    request<OIDCApplication>(
      `/auth/oidc-apps/${encodeURIComponent(key)}/roles`,
      json('PUT', input),
    ),
  configureOIDCCredentialGrantPolicy: (
    key: string,
    input: {
      maxTtlSeconds: number
      allowedRpIds: string[]
      allowedClaims: string[]
      allowedScopes: string[]
      allowedActions: string[]
      version: number
    },
  ) =>
    request<OIDCApplication>(
      `/auth/oidc-apps/${encodeURIComponent(key)}/credential-grant-policy`,
      json('PUT', input),
    ),
  disableOIDCApplication: (key: string, version: number) =>
    request<void>(`/auth/oidc-apps/${encodeURIComponent(key)}`, {
      method: 'DELETE',
      body: JSON.stringify({ version }),
    }),
  listAccountSessions: () => request<{ sessions: AccountSession[] }>('/auth/sessions'),
  revokeAccountSession: (id: string) =>
    request<void>(`/auth/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  signInMethods: () => request<SignInMethods>('/auth/methods'),
  setupStatus: () => request<{ required?: boolean }>('/setup'),
  completeSetup: (input: SetupInput) => request<void>('/setup', json('POST', input)),
  passwordLogin: (input: { email: string; password: string; returnTo?: string }) =>
    request<LoginResult>('/auth/password/login', json('POST', input)),
  requestPasswordRecovery: (email: string) =>
    request<void>('/auth/password/forgot', json('POST', { email })),
  inspectPasswordLink: (token: string) =>
    request<PasswordLink>('/auth/password/link', json('POST', { token })),
  redeemPasswordLink: (token: string, password: string) =>
    request<void>('/auth/password/redeem', json('POST', { token, password })),
  sampleData: () => request<{ items: number }>('/v1/sample-data'),
  removeSampleData: () =>
    request<{ removed: number; kept: number }>('/v1/sample-data', { method: 'DELETE' }),
  passwordStatus: () => request<{ configured: boolean }>('/auth/password'),
  changePassword: (input: { currentPassword?: string; newPassword: string }) =>
    request<void>('/auth/password', json('POST', input)),
  listAccountPasskeys: () => request<{ credentials: AccountPasskey[] }>('/auth/passkeys'),
  getPasskeyRegistrationOptions: () =>
    request<PasskeyRegistrationOptions>('/auth/passkeys/registration/options', {
      method: 'POST',
    }),
  verifyPasskeyRegistration: (input: {
    challengeId: string
    credential: PublicKeyCredentialJSON
    displayName: string
  }) =>
    request<{ credential: AccountPasskey }>(
      '/auth/passkeys/registration/verify',
      json('POST', input),
    ),
  getPasskeyLoginOptions: (returnTo?: string) =>
    request<PasskeyLoginOptions>(
      '/auth/passkeys/login/options',
      json('POST', returnTo ? { returnTo } : {}),
    ),
  verifyPasskeyLogin: (input: {
    challengeId: string
    credential: PublicKeyCredentialAssertionJSON
  }) => request<LoginResult>('/auth/passkeys/login/verify', json('POST', input)),
  renameAccountPasskey: (id: string, displayName: string) =>
    request<void>(`/auth/passkeys/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ displayName }),
    }),
  deleteAccountPasskey: (id: string) =>
    request<void>(`/auth/passkeys/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  deleteMemberPasskeys: (email: string) =>
    request<{ removed: number }>(`/auth/passkeys/members/${encodeURIComponent(email)}`, {
      method: 'DELETE',
    }),
  listAuthorizedMcpClients: () => request<{ clients: AuthorizedMcpClient[] }>('/auth/mcp-clients'),
  revokeAuthorizedMcpClient: (id: string) =>
    request<void>(`/auth/mcp-clients/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  listSecurityAudit: (action = '') => {
    const query = action ? `?action=${encodeURIComponent(action)}` : ''
    return request<{ events: SecurityAuditEvent[] }>(`/auth/audit${query}`)
  },
  listWorkflows,
  createWorkflow,
  setWorkflowActive,
  completeOrganizationItem: (id: string, body: Parameters<typeof completeOrganizationItem>[1]) =>
    completeOrganizationItem(id, body),
  listSavedViews: (domain?: string) => listSavedViews(domain),
  ensureStandardViews: (listId: string) => ensureStandardViews(listId),
  createSavedView: (body: SavedViewCreate) => createSavedView(body),
  updateSavedView: (id: string, body: Omit<SavedView, 'id' | 'ownerId' | 'archivedAt'>) =>
    request<SavedView>(`/v1/saved-views/${encodeURIComponent(id)}`, json('PUT', body)),
  archiveSavedView: (id: string, version: number) => archiveSavedView(id, version),
  listProductivityDashboards: () => listProductivityDashboards(),
  createProductivityDashboard: (
    body: Pick<ProductivityDashboard, 'name' | 'listIds' | 'widgets'>,
  ) => createProductivityDashboard(body),
  getProductivityDashboard: (id: string) => getProductivityDashboard(id),
  listFollowUpLists: () => listFollowUpLists(),
  listOrganizationLists: () => listOrganizationLists(),
  organizationViewTotals,
  listArchivedOrganizationLists: () => listOrganizationLists(true),
  restoreOrganizationList,
  createOrganizationList,
  saveOrganizationList,
  moveOrganizationList,
  archiveOrganizationList,
  saveOrganizationItem,
  bulkUpdateOrganizationItems,
  listTaskTypes,
  listItemPrefixes,
  createTaskType,
  saveTaskType,
  archiveTaskType,
  retireTaskType,
  replaceBaseTaskType,
  restoreTaskType,
  listItemTemplates,
  createItemTemplate,
  saveItemTemplate,
  archiveItemTemplate,
  restoreItemTemplate,
  listRecurrenceRules,
  saveRecurrenceRule,
  changeRecurrenceRule,
  previewRecurrence,
  getOrganizationItem,
  getOrganizationItemByPublicId,
  listItemPullRequests,
  listGitHubIssueLinks,
  listItemPullRequestsByPublicIDs,
  archiveOrganizationItem,
  restoreOrganizationItem,
  setOrganizationItemParent,
  saveOrganizationListStatuses,
  createOrganizationField,
  saveOrganizationField,
  archiveOrganizationField,
  createOrganizationItem: (
    listId: string,
    type: string,
    title: string,
    parentId?: string,
    options?: { itemPrefix?: string },
  ) => createOrganizationItem(listId, type, title, parentId, options),
  listOrganizationSpaces,
  createOrganizationSpace,
  saveOrganizationSpace,
  archiveOrganizationSpace,
  restoreOrganizationSpace,
  listOrganizationFolders,
  createOrganizationFolder,
  saveOrganizationFolder,
  moveOrganizationFolder,
  archiveOrganizationFolder,
  restoreOrganizationFolder,
  reorderOrganizationHierarchy,
  updateOrganizationList: (
    list: OrganizationList,
    commands: OrganizationListCommand[],
    changes?: { pullRequestClosingStatusId?: string },
  ) => updateOrganizationList(list, commands, changes),
  getSyncCacheKey,
  listOrganizationItems: (listId: string, archived = false, options?: { summary?: boolean }) =>
    archived
      ? request<OrganizationItem[]>(`/v1/items${query({ listId, archived })}`)
      : listOrganizationItems(listId, false, options),
  globalSearchItems,
  listItemComments,
  createItemComment,
  updateItemComment,
  archiveItemComment,
  listItemLinks,
  listItemLinkBadges,
  listItemLinkHistory,
  createItemLink,
  updateItemLink,
  archiveItemLink,
  listOrganizationFields: (listId: string) => listOrganizationFields(listId),
  listRelationChoices: (domain: RelationChoice['domain'], search: string) =>
    request<RelationChoice[]>(`/v1/relation-choices${query({ domain, q: search })}`),
  refresh: () => refreshAccessToken(),
  session: () => request<AuthSession>('/auth/session'),
  /** Members who can be assigned to the item, and whether they can already see it. */
  assigneeCandidates: (itemId: string) =>
    request<{ candidates?: AssigneeCandidate[] }>(
      `/v1/items/${encodeURIComponent(itemId)}/assignees`,
    ).then((body) => (Array.isArray(body?.candidates) ? body.candidates : [])),
  householdMembers: () =>
    request<{ members?: HouseholdMember[] }>('/v1/household/members').then((body) =>
      Array.isArray(body?.members) ? body.members : [],
    ),
  inviteHouseholdMember: (body: HouseholdInviteInput) =>
    request<HouseholdInviteResult>('/v1/household/members', json('POST', body)),
  householdPasswordLink: (id: string) =>
    request<HouseholdInviteResult>(
      `/v1/household/members/${encodeURIComponent(id)}/password-link`,
      json('POST'),
    ),
  updateHouseholdMember: (
    id: string,
    body: {
      role: HouseholdInviteInput['role']
      apps?: string[]
      applicationRoleOverrides?: Record<string, string>
      version: number
    },
  ) =>
    request<HouseholdMember>(`/v1/household/members/${encodeURIComponent(id)}`, json('PUT', body)),
  householdOIDCApplications: () =>
    request<{ applications: HouseholdOIDCApplication[] }>('/v1/household/applications').then(
      (body) => (Array.isArray(body?.applications) ? body.applications : []),
    ),
  revokeHouseholdMember: (id: string, version: number) =>
    request<HouseholdMember>(
      `/v1/household/members/${encodeURIComponent(id)}/revoke`,
      json('POST', { version }),
    ),
  accessGrants: (target: { level: AccessLevel; resourceId: string } | { memberId: string }) =>
    request<{ grants?: AccessGrant[] }>(`/v1/access/grants${query(target)}`).then((body) =>
      Array.isArray(body?.grants) ? body.grants : [],
    ),
  shareAccess: (body: {
    memberId: string
    level: AccessLevel
    resourceId: string
    permission: AccessPermission
  }) => request<AccessGrant>('/v1/access/grants', json('POST', body)),
  updateAccessGrant: (id: string, permission: AccessPermission, version: number) =>
    request<AccessGrant>(
      `/v1/access/grants/${encodeURIComponent(id)}`,
      json('PUT', { permission, version }),
    ),
  revokeAccessGrant: (id: string, version: number) =>
    request<AccessGrant>(
      `/v1/access/grants/${encodeURIComponent(id)}/revoke`,
      json('POST', { version }),
    ),
  /** Public health of the API; `version` is the short SHA of the deployed commit. */
  health: () => request<{ status: string; service: string; version?: string }>('/health'),
  logout: async () => {
    try {
      await request<void>('/auth/logout', json('POST'))
    } finally {
      await clearOfflineData()
    }
  },
  notifications: () => request<GirdraNotification[]>('/v1/notifications'),
  inboxNotifications: (tab: import('@/types/api').InboxTab) =>
    request<GirdraNotification[]>(`/v1/notifications${query({ tab })}`),
  markNotificationRead: (id: string) => request<void>(`/v1/notifications/${id}/read`, json('POST')),
  markNotificationUnread: (id: string) =>
    request<void>(`/v1/notifications/${id}/unread`, json('POST')),
  snoozeNotification: (id: string, until: string) =>
    request<void>(`/v1/notifications/${id}/snooze`, json('POST', { until })),
  restoreNotification: (id: string) =>
    request<void>(`/v1/notifications/${id}/restore`, json('POST')),
  testNotification: () => request<GirdraNotification>('/v1/notifications/test', json('POST')),
  markAllNotificationsRead: () =>
    request<GirdraNotification[] | void>('/v1/notifications/read-all', json('POST')),
  archiveNotification: (id: string) =>
    request<GirdraNotification>(`/v1/notifications/${id}/archive`, json('POST')),
  notificationSubscriptions: () =>
    request<NotificationSubscription[]>('/v1/notification-subscriptions'),
  webPushConfiguration: () =>
    request<WebPushConfiguration>('/v1/notification-subscriptions/config'),
  createNotificationSubscription: (body: WebPushSubscriptionInput) =>
    request<NotificationSubscription>('/v1/notification-subscriptions', json('POST', body)),
  revokeNotificationSubscription: (id: string) =>
    request<NotificationSubscription>(`/v1/notification-subscriptions/${id}/revoke`, json('POST')),
  dashboard: () => request<Dashboard>('/v1/dashboard'),
  runtimeSettings: () => request<RuntimeSettings>('/v1/settings/runtime'),
  portalPublications: () => request<PortalPublication[]>('/v1/settings/portal/publications'),
  savePortalPublication: (body: Omit<PortalPublication, 'updatedAt'>) =>
    request<PortalPublication>('/v1/settings/portal/publications', json('PUT', body)),
  deletePortalPublication: (kind: PortalPublication['kind'], id: string) =>
    request<void>(`/v1/settings/portal/publications/${kind}/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  portalHosts: () => request<PortalHost[]>('/v1/settings/portal/hosts'),
  addPortalHost: (name: string) =>
    request<PortalHost>('/v1/settings/portal/hosts', json('POST', { name })),
  deletePortalHost: (name: string) =>
    request<void>(`/v1/settings/portal/hosts/${encodeURIComponent(name)}`, { method: 'DELETE' }),
  portalVisitors: () => request<PortalVisitorAdmin[]>('/v1/settings/portal/visitors'),
  blockPortalVisitor: (id: string, blocked: boolean) =>
    request<PortalVisitorAdmin>(
      `/v1/settings/portal/visitors/${encodeURIComponent(id)}`,
      json('PUT', { blocked }),
    ),
  portalSession: () => request<PortalSession>('/public/v1/me'),
  publicComments: (itemId: string) =>
    request<PublicComment[]>(`/public/v1/items/${encodeURIComponent(itemId)}/comments`),
  postPortalComment: (itemId: string, body: string, parentId = '') =>
    request<PublicComment>(
      `/public/v1/items/${encodeURIComponent(itemId)}/comments`,
      json('POST', { body, parentId }),
    ),
  editPortalComment: (itemId: string, commentId: string, body: string) =>
    request<PublicComment>(
      `/public/v1/items/${encodeURIComponent(itemId)}/comments/${encodeURIComponent(commentId)}`,
      { method: 'PATCH', body: JSON.stringify({ body }) },
    ),
  deletePortalComment: (itemId: string, commentId: string) =>
    request<void>(
      `/public/v1/items/${encodeURIComponent(itemId)}/comments/${encodeURIComponent(commentId)}`,
      { method: 'DELETE' },
    ),
  submitPortalRequest: (listId: string, body: PortalRequestInput) =>
    request<MyPortalRequest>(
      `/public/v1/lists/${encodeURIComponent(listId)}/requests`,
      json('POST', body),
    ),
  myPortalRequests: () => request<MyPortalRequest[]>('/public/v1/requests/mine'),
  portalRequestQueue: () => request<PortalRequestQueueItem[]>('/v1/settings/portal/requests'),
  acceptPortalRequest: (id: string) =>
    request<{ id: string; state: string }>(
      `/v1/settings/portal/requests/${encodeURIComponent(id)}/accept`,
      json('POST', {}),
    ),
  rejectPortalRequest: (id: string, reason: string) =>
    request<{ id: string; state: string }>(
      `/v1/settings/portal/requests/${encodeURIComponent(id)}/reject`,
      json('POST', { reason }),
    ),
  mergePortalRequest: (id: string, item: string) =>
    request<{ id: string; state: string }>(
      `/v1/settings/portal/requests/${encodeURIComponent(id)}/merge`,
      json('POST', { item }),
    ),
  portalSignOut: () => request<void>('/public/v1/auth/signout', { method: 'POST' }),
  publicHost: () => request<{ portal: boolean }>('/public/v1/host'),
  publicLists: () => request<PublicList[]>('/public/v1/lists'),
  publicItems: (listId: string, statusId = '', cursor = '', sort = '', view = '') =>
    request<PublicItemPage>(
      `/public/v1/lists/${encodeURIComponent(listId)}/items${query({ status: statusId || undefined, cursor: cursor || undefined, sort: sort || undefined, view: view || undefined })}`,
    ),
  votePortalItem: (itemId: string, on: boolean) =>
    request<PortalVoteState>(`/public/v1/items/${encodeURIComponent(itemId)}/vote`, {
      method: on ? 'PUT' : 'DELETE',
    }),
  portalReactions: (itemId: string) =>
    request<PortalReactions>(`/public/v1/items/${encodeURIComponent(itemId)}/reactions`),
  reactOnPortal: (itemId: string, target: string, emoji: string, active: boolean) =>
    request<PortalReactions>(
      `/public/v1/items/${encodeURIComponent(itemId)}/reactions`,
      json('POST', { target, emoji, active }),
    ),
  portalVoteTotals: () => request<PortalVoteTotals>('/v1/settings/portal/votes'),
  publicItem: (id: string) => request<PublicItem>(`/public/v1/items/${encodeURIComponent(id)}`),
  updateStatus: () => request<UpdateStatus>('/v1/settings/updates'),
  requestUpdate: () => request<UpdateStatus>('/v1/settings/updates/deploy', json('POST', {})),
  appPreferences: () => request<AppPreferences>('/v1/apps/preferences'),
  updateAppPreferences: (body: AppPreferencesUpdate) =>
    request<AppPreferences>('/v1/apps/preferences', json('PUT', body)),
  calendarFeed: () => request<CalendarFeed>('/v1/apps/calendar'),
  updateCalendarFeed: (body: CalendarFeedUpdate) =>
    request<CalendarFeed>('/v1/apps/calendar', json('PUT', body)),
  rotateCalendarToken: (currentVersion: number) =>
    request<CalendarToken>('/v1/apps/calendar/token', json('POST', version(currentVersion))),
  revokeCalendarToken: (currentVersion: number) =>
    request<CalendarFeed>('/v1/apps/calendar/token/revoke', json('POST', version(currentVersion))),
  authorizeGitHubConnector: (connectorId: string, returnTo = '/apps/github/connector') =>
    request<{ url: string }>(`/v1/connectors/github/authorize${query({ connectorId, returnTo })}`),
  createGitHubAppManifest: (returnTo = '/apps/github/connector', organization = '') =>
    request<{
      action: string
      manifest: Record<string, unknown>
    }>('/v1/connectors/github/manifest', json('POST', { returnTo, organization })),
  githubConnectorInstallations: (connectorId: string) =>
    request<import('@/types/api').GitHubConnectorInstallation[]>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/installations`,
    ),
  githubConnectorRepositories: (connectorId: string, installationId: number) =>
    request<import('@/types/api').GitHubConnectorRepository[]>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/installations/${installationId}/repositories`,
    ),
  configureGitHubConnector: (
    connectorId: string,
    body: {
      version: number
      installations: { installationId: number; repositories: string[] }[]
    },
  ) =>
    request<Connector>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/configure`,
      json('POST', body),
    ),
  githubConnectorListMappings: (connectorId: string) =>
    request<import('@/types/api').GitHubListMappings>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/list-mappings`,
    ),
  saveGitHubConnectorListMappings: (
    connectorId: string,
    body: {
      version: number
      /** The only repository to change: the settings of the others are kept as they are. */
      repository?: string
      mappings: Record<string, string>
      statusMappings: Record<string, { open: string; closed: string }>
      workflowRules: Record<string, import('@/types/api').GitHubWorkflowStatusRule[]>
    },
  ) =>
    request<import('@/types/api').GitHubListMappings>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/list-mappings`,
      json('PUT', body),
    ),
  createGitHubMappedList: (
    connectorId: string,
    body: { version: number; repository: string; name: string },
  ) =>
    request<{
      connector: Connector
      list: import('@/lib/api').OrganizationList
    }>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/list-mappings/lists`,
      json('POST', body),
    ),
  syncGitHubIssues: (connectorId: string, repository?: string) =>
    request<import('@/types/api').GitHubSyncRun>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/sync-issues`,
      json('POST', repository ? { repository } : {}),
    ),
  githubPullRequests: (
    workspaceId: string,
    filters: {
      repository?: string
      state?: string
      author?: string
      review?: string
      checks?: string
    } = {},
  ) =>
    request<import('@/types/api').GitHubPullRequest[]>(
      `/v1/github/pull-requests${query({ workspaceId, ...filters })}`,
    ),
  syncGitHubPullRequests: (connectorId: string, repository?: string) =>
    request<{ synced: number; skipped: number }>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/sync-pull-requests`,
      json('POST', repository ? { repository } : {}),
    ),
  reconcileGitHub: (connectorId: string, repository?: string) =>
    request<import('@/types/api').GitHubSyncRun>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/reconcile`,
      json('POST', repository ? { repository } : {}),
    ),
  githubSyncStatus: (connectorId: string) =>
    request<import('@/types/api').GitHubSyncRun>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/sync-status`,
    ),
  githubWebhookEvents: (connectorId: string, status?: string) =>
    request<import('@/types/api').GitHubWebhookEvent[]>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/webhook-events${query({ status })}`,
    ),
  githubActions: (connectorId: string, repository: string, listId: string) =>
    request<import('@/types/api').GitHubActionRun[]>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/actions${query({ repository, listId })}`,
    ),
  githubAppGrant: (connectorId: string) =>
    request<import('@/types/api').GitHubAppGrant>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/app-grant`,
    ),
  githubActionsOverview: (
    connectorId: string,
    repository: string,
    listId: string,
    workflowId?: number,
  ) =>
    request<import('@/types/api').GitHubActionsOverview>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/actions/overview${query({ repository, listId, workflowId })}`,
    ),
  githubSyncErrors: (connectorId: string) =>
    request<import('@/types/api').GitHubSyncError[]>(
      `/v1/connectors/${encodeURIComponent(connectorId)}/github/sync-errors`,
    ),
  connectors: (workspaceId?: string, archived = false) =>
    request<Connector[]>(`/v1/connectors${query({ workspaceId, archived })}`),
  createConnector: (body: {
    workspaceId?: string
    type: string
    provider: string
    scope: 'user' | 'workspace'
    config?: Record<string, string>
    secrets?: Record<string, string>
  }) => request<Connector>('/v1/connectors', json('POST', body)),
  updateConnector: (
    id: string,
    body: {
      workspaceId?: string
      type: string
      provider: string
      scope: 'user' | 'workspace'
      status?: Connector['status']
      config?: Record<string, string>
      secrets?: Record<string, string>
      version: number
    },
  ) => request<Connector>(`/v1/connectors/${encodeURIComponent(id)}`, json('PUT', body)),
  archiveConnector: (id: string, version: number) =>
    request<Connector>(
      `/v1/connectors/${encodeURIComponent(id)}/archive`,
      json('POST', { version }),
    ),
  restoreConnector: (id: string, version: number) =>
    request<Connector>(
      `/v1/connectors/${encodeURIComponent(id)}/restore`,
      json('POST', { version }),
    ),
  verifyConnector: (id: string) =>
    request<Connector>(`/v1/connectors/${encodeURIComponent(id)}/verify`, json('POST', {})),
  reencryptConnectors: () =>
    request<{ count: number }>('/v1/connectors/re-encrypt', json('POST', {})),
  updateRuntimeSettings: (body: RuntimeSettingsUpdate) =>
    request<RuntimeSettings>('/v1/settings/runtime', json('PUT', body)),

  attachments: (owner: AttachmentOwner) => request<Attachment[]>(`/v1/attachments${query(owner)}`),
  attachmentCounts: (listId: string, itemIds: string[]) =>
    request<Record<string, number>>(
      `/v1/attachments/counts${query({ listId, itemIds: itemIds.join(',') })}`,
    ),
  uploadAttachment: (owner: AttachmentOwner, parentVersion: number, file: File) => {
    const body = new FormData()
    body.set('file', file)
    body.set('ownerType', owner.ownerType)
    if (owner.itemId) body.set('itemId', owner.itemId)
    body.set('parentVersion', String(parentVersion))
    return upload('/v1/attachments', body)
  },
  archiveAttachment: (id: string, currentVersion: number) =>
    request<Attachment>(`/v1/attachments/${id}/archive`, json('POST', version(currentVersion))),
  restoreAttachment: (id: string, currentVersion: number) =>
    request<Attachment>(`/v1/attachments/${id}/restore`, json('POST', version(currentVersion))),
  renameAttachment: (id: string, filename: string, currentVersion: number) =>
    request<Attachment>(
      `/v1/attachments/${id}/rename`,
      json('POST', { filename, version: currentVersion }),
    ),
  attachmentContent: (id: string) =>
    downloadBlob(`/v1/attachments/${encodeURIComponent(id)}/preview`),

  options: (type?: string, active?: boolean) =>
    request<Option[]>(`/v1/options${query({ type, active })}`),
  createOption: (body: OptionCreateInput) => request<Option>('/v1/options', json('POST', body)),
  updateOption: (id: string, body: OptionUpdateInput) =>
    request<Option>(`/v1/options/${id}`, json('PUT', body)),
  archiveOption: (id: string, currentVersion: number) =>
    request<Option>(`/v1/options/${id}/archive`, json('POST', version(currentVersion))),
  restoreOption: (id: string, currentVersion: number) =>
    request<Option>(`/v1/options/${id}/restore`, json('POST', version(currentVersion))),
}
