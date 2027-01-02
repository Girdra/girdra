import type {
  CustomValue,
  OrganizationField,
  OrganizationItem,
  SavedView,
  ViewConfiguration,
  ViewFilterExpression as SavedFilterExpression,
} from '@/lib/api'
import { matchesAssignees } from '@/lib/assignees'
import { fieldIdOf, fieldSortValue, isFieldColumn } from '@/lib/customFields'
import { t } from '@/i18n'
import { compareText, formatDay } from '@/i18n/format'

export type ViewKind = ViewConfiguration['kind']
export type ViewFilter = ViewConfiguration['filters'][number]
export type FilterLogic = NonNullable<ViewConfiguration['filterLogic']>
export type FilterExpression = {
  kind: 'group'
  logic: FilterLogic
  children: ViewFilterNode[]
}
export type ViewFilterNode = (ViewFilter & { kind: 'filter' }) | FilterExpression
export type ViewSort = ViewConfiguration['sorts'][number]
export type ViewDensity = ViewConfiguration['density']
export type ChildrenMode = NonNullable<ViewConfiguration['children']>

export const CHILDREN_MODES: Array<{ mode: ChildrenMode; label: string; hint: string }> = [
  { mode: 'separate', label: t('view.children.separate'), hint: t('view.children.separateHint') },
  { mode: 'grouped', label: t('view.children.grouped'), hint: t('view.children.groupedHint') },
  { mode: 'tree', label: t('view.children.tree'), hint: t('view.children.treeHint') },
  { mode: 'roots', label: t('view.children.roots'), hint: t('view.children.rootsHint') },
]

/** Everything a view saves; the search box is deliberately transient. */
export type ViewState = {
  kind: ViewKind
  columns: string[]
  filters: ViewFilter[]
  filterLogic: FilterLogic
  filterExpression: FilterExpression
  sorts: ViewSort[]
  groupBy: string
  density: ViewDensity
  children: ChildrenMode
  hideClosed: boolean
  visibleStatuses: string[]
  /** Board: also show the empty columns. */
  showEmptyColumns: boolean
}

export type ViewTab = {
  id: string
  name: string
  kind: ViewKind
  icon: string
  pinned: boolean
  protected: boolean
  isDefault: boolean
  builtin: boolean
  standard?: boolean
  view?: SavedView
}

export type ItemGroup = { key: string; label: string; items: OrganizationItem[] }

export const MAX_FILTERS = 8
export const MAX_FILTER_GROUP_DEPTH = 3
export const MAX_FILTER_EXPRESSION_NODES = 32

const cloneFilterNode = (node: ViewFilterNode): ViewFilterNode =>
  node.kind === 'group'
    ? { kind: 'group', logic: node.logic, children: (node.children ?? []).map(cloneFilterNode) }
    : { ...node, values: [...(node.values ?? [])] }

export const isFilterGroup = (node: ViewFilterNode): node is FilterExpression =>
  node.kind === 'group'

export const filterLeaves = (expression: FilterExpression): ViewFilter[] => {
  const filters: ViewFilter[] = []
  for (const node of expression.children ?? []) {
    if (isFilterGroup(node)) filters.push(...filterLeaves(node))
    else
      filters.push({
        field: node.field,
        operator: node.operator,
        values: [...(node.values ?? [])],
      })
  }
  return filters
}

export const filterExpressionFromState = (
  state: Pick<ViewState, 'filters' | 'filterLogic'> & Partial<Pick<ViewState, 'filterExpression'>>,
): FilterExpression =>
  state.filterExpression?.children?.some(isFilterGroup)
    ? state.filterExpression
    : {
        kind: 'group',
        logic: state.filterLogic,
        children: state.filters.map((filter): ViewFilterNode => ({
          kind: 'filter',
          ...filter,
          values: [...filter.values],
        })),
      }

export const withFilterExpression = (state: ViewState, expression: FilterExpression): ViewState => {
  const copy = cloneFilterNode(expression) as FilterExpression
  return {
    ...state,
    filterExpression: copy,
    filterLogic: copy.logic,
    filters: filterLeaves(copy),
  }
}

function normalizeFilterExpressionNode(node: ViewFilterNode): ViewFilterNode | undefined {
  if (!isFilterGroup(node)) return isCompleteFilter(node) ? cloneFilterNode(node) : undefined
  const children = (node.children ?? [])
    .map(normalizeFilterExpressionNode)
    .filter((child): child is ViewFilterNode => child !== undefined)
  if (!children.length) return undefined
  if (children.length === 1) return children[0]
  return { kind: 'group', logic: node.logic, children }
}

export const savedFilterExpression = (expression: FilterExpression): FilterExpression => {
  const normalized = expression.children
    .map(normalizeFilterExpressionNode)
    .filter((child): child is ViewFilterNode => child !== undefined)
  return {
    kind: 'group',
    logic: normalized.length > 1 ? expression.logic : 'and',
    children: normalized,
  }
}

export const hasNestedFilterGroups = (expression: FilterExpression) =>
  (expression.children ?? []).some(isFilterGroup)

export const serializeFilterExpression = (expression: FilterExpression): SavedFilterExpression => {
  const groups: SavedFilterExpression['groups'] = []
  const filters: SavedFilterExpression['filters'] = []
  let nextID = 1
  const visit = (group: FilterExpression, parentId = '') => {
    group.children.forEach((node, order) => {
      if (isFilterGroup(node)) {
        const id = `group-${nextID++}`
        groups.push({ id, ...(parentId ? { parentId } : {}), logic: node.logic, order })
        visit(node, id)
      } else {
        filters.push({
          ...(parentId ? { parentId } : {}),
          order,
          field: node.field,
          operator: node.operator,
          values: [...node.values],
        })
      }
    })
  }
  visit(expression)
  return { logic: expression.logic, groups, filters }
}

export const deserializeFilterExpression = (saved: SavedFilterExpression): FilterExpression => {
  const root: FilterExpression = { kind: 'group', logic: saved.logic, children: [] }
  const groups = new Map<string, FilterExpression>()
  const groupIDs = new Map<FilterExpression, string>()
  const children = new Map<string, Array<{ order: number; node: ViewFilterNode }>>()
  const addChild = (parentId: string, order: number, node: ViewFilterNode) => {
    const siblings = children.get(parentId) ?? []
    siblings.push({ order, node })
    children.set(parentId, siblings)
  }

  for (const savedGroup of saved.groups ?? []) {
    const group: FilterExpression = { kind: 'group', logic: savedGroup.logic, children: [] }
    groups.set(savedGroup.id, group)
    groupIDs.set(group, savedGroup.id)
  }
  for (const savedGroup of saved.groups ?? []) {
    const group = groups.get(savedGroup.id)!
    addChild(savedGroup.parentId ?? '', savedGroup.order, group)
  }
  for (const savedFilter of saved.filters ?? []) {
    addChild(savedFilter.parentId ?? '', savedFilter.order, {
      kind: 'filter',
      field: savedFilter.field,
      operator: savedFilter.operator,
      values: [...(savedFilter.values ?? [])],
    })
  }

  const populate = (group: FilterExpression, parentId: string) => {
    const ordered = (children.get(parentId) ?? []).sort((a, b) => a.order - b.order)
    group.children = ordered.map(({ node }) => node)
    for (const node of group.children) {
      if (isFilterGroup(node)) populate(node, groupIDs.get(node) ?? '')
    }
  }
  populate(root, '')
  return root
}

const isAssignedToMeFilter = (node: ViewFilterNode) =>
  !isFilterGroup(node) &&
  node.field === 'assignees' &&
  node.operator === 'in' &&
  node.values.length === 1 &&
  node.values[0] === 'me'

/** Does the view only show the items assigned to the signed-in person? */
export const isAssignedToMe = (state: ViewState) =>
  filterExpressionFromState(state).children.some(isAssignedToMeFilter)

/** “Assigned to me” shortcut: adds or removes the filter, without touching the others. */
export function toggleAssignedToMe(state: ViewState): ViewState {
  const expression = filterExpressionFromState(state)
  if (expression.children.some(isAssignedToMeFilter))
    return withFilterExpression(state, {
      ...expression,
      children: expression.children.filter((node) => !isAssignedToMeFilter(node)),
    })
  const leaf: ViewFilterNode = {
    kind: 'filter',
    field: 'assignees',
    operator: 'in',
    values: ['me'],
  }
  // With OR conditions, the shortcut is added to the whole, it does not replace it.
  const next: FilterExpression =
    expression.logic === 'or' && expression.children.length > 1
      ? { kind: 'group', logic: 'and', children: [expression, leaf] }
      : { ...expression, children: [...expression.children, leaf] }
  return withFilterExpression(state, next)
}

export const removeFilterAt = (state: ViewState, index: number): ViewState => {
  let offset = 0
  const remove = (group: FilterExpression): FilterExpression => {
    const children: ViewFilterNode[] = []
    for (const node of group.children ?? []) {
      if (isFilterGroup(node)) children.push(remove(node))
      else {
        const current = offset++
        if (current !== index) children.push(node)
      }
    }
    return { ...group, children }
  }
  return withFilterExpression(state, remove(filterExpressionFromState(state)))
}
export const MAX_SORTS = 3

export const VIEW_KINDS: Array<{ kind: ViewKind; label: string; description: string }> = [
  { kind: 'list', label: t('common.list'), description: t('view.kind.listHint') },
  {
    kind: 'board',
    label: t('view.kind.board'),
    description: t('view.kind.boardHint'),
  },
  { kind: 'table', label: t('view.kind.table'), description: t('view.kind.tableHint') },
  {
    kind: 'cards',
    label: t('view.kind.cards'),
    description: t('view.kind.cardsHint'),
  },
  { kind: 'calendar', label: t('apps.calendar.title'), description: t('view.kind.calendarHint') },
]

export const COLUMN_LABELS: Record<string, string> = {
  title: t('common.title'),
  status: t('common.status'),
  dueAt: t('item.dueDate'),
  type: t('common.type'),
  assignees: t('item.assignees'),
}

export const GROUP_LABELS: Record<string, string> = {
  '': t('view.noGrouping'),
  status: t('common.status'),
  type: t('common.type'),
  dueAt: t('item.dueDate'),
}

export const SORT_LABELS: Record<string, string> = {
  order: t('view.order'),
  title: t('common.title'),
  status: t('common.status'),
  type: t('common.type'),
  dueAt: t('item.dueDate'),
  publicId: t('view.girdraId'),
  portalVotes: t('view.portalVotes'),
}

export const FILTER_FIELDS: Array<{ field: string; label: string }> = [
  { field: 'title', label: t('common.title') },
  { field: 'status', label: t('common.status') },
  { field: 'type', label: t('common.type') },
  { field: 'dueAt', label: t('item.dueDate') },
  { field: 'assignees', label: t('item.assignees') },
  { field: 'completedAt', label: t('item.completedAt') },
  { field: 'portalVotes', label: t('view.portalVotes') },
  { field: 'hasParent', label: t('view.filter.hasParent') },
  { field: 'isParent', label: t('view.filter.isParent') },
  { field: 'parentId', label: t('view.filter.parentId') },
  { field: 'parentType', label: t('view.filter.parentType') },
  { field: 'depth', label: t('view.filter.depth') },
  { field: 'descendants', label: t('view.filter.descendantsOf') },
]

export const FILTER_OPERATORS: Record<string, Array<{ operator: string; label: string }>> = {
  title: [{ operator: 'contains', label: t('view.operator.contains') }],
  status: [{ operator: 'in', label: t('view.operator.in') }],
  type: [{ operator: 'in', label: t('view.operator.in') }],
  dueAt: [
    { operator: 'before', label: t('view.operator.before') },
    { operator: 'on', label: t('view.operator.on') },
    { operator: 'after', label: t('view.operator.after') },
    { operator: 'empty', label: t('view.operator.empty') },
    { operator: 'not-empty', label: t('view.operator.notEmpty') },
  ],
  completedAt: [
    { operator: 'before', label: t('view.operator.before') },
    { operator: 'after', label: t('view.operator.after') },
    { operator: 'older-than-days', label: t('view.operator.olderThan') },
    { operator: 'newer-than-days', label: t('view.operator.newerThan') },
  ],
  portalVotes: [{ operator: 'at-least', label: t('view.operator.atLeast') }],
  hasParent: [{ operator: 'eq', label: t('view.operator.is') }],
  isParent: [{ operator: 'eq', label: t('view.operator.is') }],
  parentId: [{ operator: 'eq', label: t('view.operator.is') }],
  parentType: [{ operator: 'eq', label: t('view.operator.is') }],
  depth: [{ operator: 'eq', label: t('view.operator.is') }],
  descendants: [{ operator: 'of', label: t('view.operator.ofItem') }],
  assignees: [
    { operator: 'in', label: t('view.operator.in') },
    { operator: 'empty', label: t('view.operator.nobody') },
    { operator: 'not-empty', label: t('view.operator.somebody') },
  ],
}

const text = (value: unknown) => (typeof value === 'string' ? value : '')

export const itemTitle = (item: OrganizationItem) => text(item.source?.title) || text(item.title)
export const itemStatus = (item: OrganizationItem) => text(item.source?.status) || text(item.status)
export const itemDueAt = (item: OrganizationItem) => text(item.source?.date) || text(item.dueAt)
export const itemType = (item: OrganizationItem) => text(item.type)

/** Dates are compared as UTC calendar days (AAAA-MM-JJ). */
export const utcDay = (value: string) => {
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? '' : parsed.toISOString().slice(0, 10)
}

export function defaultViewState(kind: ViewKind): ViewState {
  return {
    kind,
    columns: ['title', 'status', 'dueAt'],
    filters: [],
    filterLogic: 'and',
    filterExpression: { kind: 'group', logic: 'and', children: [] },
    sorts: [],
    groupBy: kind === 'list' || kind === 'board' ? 'status' : '',
    density: 'comfortable',
    children: 'separate',
    hideClosed: false,
    visibleStatuses: [],
    showEmptyColumns: false,
  }
}

export const cloneState = (state: ViewState): ViewState => ({
  kind: state.kind,
  columns: [...state.columns],
  filters: state.filters.map((filter) => ({ ...filter, values: [...filter.values] })),
  filterLogic: state.filterLogic,
  filterExpression: cloneFilterNode(state.filterExpression) as FilterExpression,
  sorts: state.sorts.map((sort) => ({ ...sort })),
  groupBy: state.groupBy,
  density: state.density,
  children: state.children,
  hideClosed: state.hideClosed,
  visibleStatuses: [...state.visibleStatuses],
  showEmptyColumns: state.showEmptyColumns,
})

export const stateKey = (state: ViewState) => JSON.stringify(cloneState(state))

/**
 * Key of what saving a view writes: a filter still being edited (no value yet) is never saved, so
 * it does not mark the view as changed either.
 */
export const savedStateKey = (state: ViewState) => {
  const expression = savedFilterExpression(filterExpressionFromState(state))
  const filters = filterLeaves(expression)
  return stateKey({
    ...state,
    filters,
    filterLogic: expression.logic,
    filterExpression: expression,
  })
}

export function stateFromConfiguration(config?: ViewConfiguration): ViewState | undefined {
  if (!config) return undefined
  const kind = VIEW_KINDS.some((entry) => entry.kind === config.kind) ? config.kind : 'list'
  const columns = (Array.isArray(config.columns) ? config.columns : [])
    .map((column) => column?.field)
    .filter(
      (field): field is string =>
        typeof field === 'string' && (field in COLUMN_LABELS || isFieldColumn(field)),
    )
  const filters = (Array.isArray(config.filters) ? config.filters : [])
    .filter((filter) => filter && typeof filter.field === 'string')
    .map((filter) => ({
      field: filter.field,
      operator: filter.operator,
      values: Array.isArray(filter.values) ? [...filter.values] : [],
    }))
  const filterExpression: FilterExpression = config.filterExpression
    ? deserializeFilterExpression(config.filterExpression)
    : {
        kind: 'group',
        logic: config.filterLogic === 'or' ? 'or' : 'and',
        children: filters.map((filter): ViewFilterNode => ({ kind: 'filter', ...filter })),
      }
  return {
    kind,
    columns: columns.length ? columns : defaultViewState(kind).columns,
    filters: filterLeaves(filterExpression),
    filterLogic: filterExpression.logic,
    filterExpression,
    sorts: (Array.isArray(config.sorts) ? config.sorts : [])
      .filter((sort) => sort && typeof sort.field === 'string')
      .map((sort) => ({
        field: sort.field,
        direction: sort.direction === 'desc' ? 'desc' : 'asc',
      })),
    groupBy: typeof config.groupBy === 'string' ? config.groupBy : '',
    density: config.density === 'compact' ? 'compact' : 'comfortable',
    children: CHILDREN_MODES.some((entry) => entry.mode === config.children)
      ? (config.children as ChildrenMode)
      : 'separate',
    hideClosed: config.hideClosed === true,
    visibleStatuses: Array.isArray(config.visibleStatuses)
      ? config.visibleStatuses.filter((status): status is string => typeof status === 'string')
      : [],
    showEmptyColumns: config.showEmptyColumns === true,
  }
}

export function configurationFromState(listId: string, state: ViewState): ViewConfiguration {
  const expression = savedFilterExpression(filterExpressionFromState(state))
  const filters = filterLeaves(expression)
  const nested = hasNestedFilterGroups(expression)
  return {
    kind: state.kind,
    listIds: [listId],
    columns: state.columns.map((field) => ({ field })),
    filters: nested ? [] : filters.map((filter) => ({ ...filter, values: [...filter.values] })),
    ...(nested
      ? { filterExpression: serializeFilterExpression(expression) }
      : expression.logic === 'or' && filters.length > 1
        ? { filterLogic: 'or' as const }
        : {}),
    sorts: state.sorts.map((sort) => ({ ...sort })),
    ...(state.groupBy ? { groupBy: state.groupBy } : {}),
    density: state.density,
    ...(state.children !== 'separate' ? { children: state.children } : {}),
    ...(state.hideClosed ? { hideClosed: true } : {}),
    ...(state.visibleStatuses.length ? { visibleStatuses: [...state.visibleStatuses] } : {}),
    ...(state.showEmptyColumns ? { showEmptyColumns: true } : {}),
  }
}

export const builtinViewId = (kind: ViewKind, listId: string) => `builtin:${kind}:${listId}`
export const standardViewId = (kind: ViewKind, listId: string) => `house:install:${listId}:${kind}`

export function isStandardViewId(id: string): boolean {
  return /^house:install:.+:(list|board|table)$/.test(id)
}

export function isBuiltinViewId(id: string) {
  return id.startsWith('builtin:')
}

const builtinKinds: Array<{ kind: ViewKind; name: string }> = [
  { kind: 'list', name: t('common.list') },
  { kind: 'board', name: t('view.kind.board') },
  { kind: 'table', name: t('view.kind.table') },
]

/** The view of a list: explicit location, else the single list of its configuration. */
export function viewListId(view: SavedView): string {
  if (view.location?.level === 'list') return view.location.id
  // A view template keeps the original list in its configuration without belonging to it.
  if (view.location) return ''
  return view.configuration?.listIds?.length === 1 ? (view.configuration.listIds[0] ?? '') : ''
}

export function isStandardView(view: SavedView, kind: ViewKind, listId: string): boolean {
  return (
    !view.archivedAt &&
    viewListId(view) === listId &&
    view.configuration?.kind === kind &&
    view.id === standardViewId(kind, listId)
  )
}

/**
 * Tabs of a list. `builtin: false` removes the built-in views: a member with whom only views are
 * shared sees nothing else.
 */
export function listViewTabs(
  listId: string,
  views: SavedView[],
  { builtin: withBuiltin = true }: { builtin?: boolean } = {},
): ViewTab[] {
  const installedKinds = new Set(
    builtinKinds
      .filter(({ kind }) => views.some((view) => isStandardView(view, kind, listId)))
      .map(({ kind }) => kind),
  )
  const builtin = builtinKinds
    .filter(({ kind }) => withBuiltin && !installedKinds.has(kind))
    .map<ViewTab>(({ kind, name }) => ({
      id: builtinViewId(kind, listId),
      name,
      kind,
      icon: '',
      pinned: true,
      protected: false,
      isDefault: false,
      builtin: true,
      standard: false,
    }))
  const own = views
    .filter((view) => !view.archivedAt && viewListId(view) === listId && view.configuration)
    .sort(
      (a, b) =>
        Number(Boolean(b.pinned)) - Number(Boolean(a.pinned)) ||
        (a.order ?? 0) - (b.order ?? 0) ||
        (a.createdAt ?? '').localeCompare(b.createdAt ?? '') ||
        a.id.localeCompare(b.id),
    )
    .map<ViewTab>((view) => ({
      id: view.id,
      name: view.name,
      kind: view.configuration?.kind ?? 'list',
      icon: view.icon ?? '',
      pinned: Boolean(view.pinned),
      protected: Boolean(view.protected),
      isDefault: Boolean(view.default),
      builtin: false,
      standard: isStandardViewId(view.id) && isStandardView(view, view.configuration!.kind, listId),
      view,
    }))
  const pinned = own.filter((tab) => tab.pinned)
  const unpinned = own.filter((tab) => !tab.pinned)
  return [...pinned, ...builtin, ...unpinned]
}

/** Oldest default wins when a failed write left two defaults for one list. */
export function defaultTabId(tabs: ViewTab[]): string {
  return (
    tabs.find((tab) => tab.isDefault && !tab.builtin)?.id ??
    tabs.find((tab) => tab.isDefault)?.id ??
    tabs.find((tab) => tab.builtin && tab.kind === 'list')?.id ??
    tabs[0]?.id ??
    ''
  )
}

function publicIDParts(item: OrganizationItem): { prefix: string; digits: string } | undefined {
  const match = /^([A-Z][A-Z0-9]{1,9})-([1-9]\d*)$/i.exec(item.publicId?.trim() ?? '')
  return match ? { prefix: match[1]!.toUpperCase(), digits: match[2]! } : undefined
}

function comparePublicID(a: OrganizationItem, b: OrganizationItem, direction: number) {
  const left = publicIDParts(a)
  const right = publicIDParts(b)
  // Missing or malformed IDs stay last in both directions.
  if (left === undefined) return right === undefined ? 0 : 1
  if (right === undefined) return -1

  const comparison =
    left.prefix !== right.prefix
      ? compareText(left.prefix, right.prefix)
      : left.digits.length !== right.digits.length
        ? left.digits.length - right.digits.length
        : left.digits < right.digits
          ? -1
          : left.digits > right.digits
            ? 1
            : 0
  return comparison * direction
}

function sortValue(
  item: OrganizationItem,
  field: string,
  votes: Record<string, number> = {},
): string | number {
  switch (field) {
    case 'portalVotes':
      return votes[item.id] ?? 0
    case 'title':
      return itemTitle(item)
    case 'status':
      return itemStatus(item)
    case 'type':
      return itemType(item)
    case 'dueAt':
      return utcDay(itemDueAt(item))
    case 'publicId':
      return item.publicId ?? ''
    default: {
      if (!isFieldColumn(field)) return item.order ?? 0
      const id = fieldIdOf(field)
      return fieldSortValue(item, id)
    }
  }
}

function compareBy(
  a: OrganizationItem,
  b: OrganizationItem,
  sort: ViewSort,
  fields: OrganizationField[] = [],
  votes: Record<string, number> = {},
) {
  const direction = sort.direction === 'desc' ? -1 : 1
  if (sort.field === 'publicId') return comparePublicID(a, b, direction)
  if (isFieldColumn(sort.field)) {
    const field = fields.find(
      (entry) => entry.id === fieldIdOf(sort.field) && entry.provenance === 'standard:priority',
    )
    if (field) {
      const priorityRank = (item: OrganizationItem) => {
        const value = item.fields?.[field.id]
        if (value?.type !== 'select') return undefined
        const index = field.options?.indexOf(value.option ?? '') ?? -1
        return index < 0 ? undefined : index
      }
      const leftRank = priorityRank(a)
      const rightRank = priorityRank(b)
      // Missing (or stale/invalid) priorities are always after configured values, matching the
      // dedicated “No priority” group in either sort direction.
      if (leftRank === undefined) return rightRank === undefined ? 0 : 1
      if (rightRank === undefined) return -1
      return (leftRank - rightRank) * direction
    }
  }

  const left = sortValue(a, sort.field, votes)
  const right = sortValue(b, sort.field, votes)
  if (typeof left === 'number' && typeof right === 'number') return (left - right) * direction
  const leftText = String(left)
  const rightText = String(right)
  // Empty values go last whatever the direction, as in ClickUp for dates.
  if (!leftText && rightText) return 1
  if (leftText && !rightText) return -1
  return compareText(leftText, rightText) * direction
}

const DAY_PATTERN = /^\d{4}-\d{2}-\d{2}$/

/** A filter being edited has no value yet: it filters nothing and is never saved. */
export function isCompleteFilter(filter: ViewFilter): boolean {
  const values = filter.values ?? []
  switch (filter.field) {
    case 'title':
      return Boolean(values[0]?.trim())
    case 'status':
    case 'type':
      return values.length > 0
    case 'assignees':
      return filter.operator === 'empty' || filter.operator === 'not-empty' || values.length > 0
    case 'dueAt':
      return (
        filter.operator === 'empty' ||
        filter.operator === 'not-empty' ||
        DAY_PATTERN.test(values[0] ?? '')
      )
    case 'completedAt':
      return ['before', 'after'].includes(filter.operator)
        ? DAY_PATTERN.test(values[0] ?? '')
        : ['older-than-days', 'newer-than-days'].includes(filter.operator) &&
            /^(0|[1-9]\d{0,4})$/.test(values[0] ?? '') &&
            Number(values[0]) <= 36500
    case 'portalVotes':
      return /^\d{1,7}$/.test(values[0] ?? '') && Number(values[0]) <= 1_000_000
    case 'hasParent':
    case 'isParent':
      return values.length === 1 && ['true', 'false'].includes(values[0] ?? '')
    case 'parentId':
    case 'parentType':
    case 'depth':
    case 'descendants':
      return Boolean(values[0]?.trim())
    default:
      if (!isFieldColumn(filter.field)) return false
      return (
        filter.operator === 'empty' ||
        filter.operator === 'not-empty' ||
        values.some((value) => value.trim() !== '')
      )
  }
}

/** Texts a custom value can be compared with: its option(s), text, number or yes/no. */
export function customValueTexts(value: CustomValue | undefined): string[] {
  if (!value) return []
  switch (value.type) {
    case 'select':
    case 'relation':
      return value.option ? [value.option] : []
    case 'multi-select':
    case 'tags':
      return value.options ?? []
    case 'text':
      return value.text ? [value.text] : []
    case 'number':
      return value.number === undefined ? [] : [String(value.number)]
    case 'amount':
      return value.amount === undefined ? [] : [(value.amount / 100).toFixed(2)]
    case 'checkbox':
      return value.checkbox ? ['true'] : []
    case 'date':
      return value.date ? [utcDay(value.date)] : []
    default:
      return []
  }
}

function amountFilterCents(value: string): bigint | undefined {
  const match = /^(-?)(0|[1-9]\d*)(?:[.,](\d{1,2}))?$/.exec(value.replace(/\s/g, ''))
  if (!match) return undefined

  const cents = BigInt(match[2]!) * 100n + BigInt((match[3] ?? '').padEnd(2, '0') || '0')

  return match[1] === '-' ? -cents : cents
}

function matchesFieldFilter(item: OrganizationItem, filter: ViewFilter): boolean {
  const fieldValue = item.fields?.[fieldIdOf(filter.field)]
  const texts = customValueTexts(fieldValue)
  const values = filter.values ?? []
  switch (filter.operator) {
    case 'empty':
      return texts.length === 0
    case 'not-empty':
      return texts.length > 0
    case 'contains': {
      const needle = (values[0] ?? '').toLowerCase()
      return texts.some((text) => text.toLowerCase().includes(needle))
    }
    case 'eq':
    case 'in':
      // an unchecked box has no text: “No” matches it
      if (values.includes('false') && texts.length === 0) return true
      if (fieldValue?.type === 'amount') {
        if (fieldValue.amount === undefined || !Number.isSafeInteger(fieldValue.amount))
          return false
        const actualCents = BigInt(fieldValue.amount)
        return values.some((value) => amountFilterCents(value) === actualCents)
      }
      return texts.some((text) => values.includes(text))
    case 'before':
      return texts.some((text) => text < (values[0] ?? ''))
    case 'after':
      return texts.some((text) => text > (values[0] ?? ''))
    case 'on':
      return texts.some((text) => text === (values[0] ?? ''))
    default:
      return true
  }
}

/** Operators offered for a filter on `field`, given the type of a custom field. */
export function filterOperatorsFor(
  field: string,
  customField?: Pick<OrganizationField, 'type'>,
): Array<{ operator: string; label: string }> {
  if (!isFieldColumn(field)) return FILTER_OPERATORS[field] ?? []
  const empties = [
    { operator: 'empty', label: t('view.operator.empty') },
    { operator: 'not-empty', label: t('view.operator.notEmpty') },
  ]
  switch (customField?.type) {
    case 'select':
    case 'multi-select':
    case 'tags':
    case 'relation':
      return [{ operator: 'in', label: t('view.operator.in') }, ...empties]
    case 'checkbox':
      return [{ operator: 'eq', label: t('view.operator.is') }]
    case 'number':
    case 'amount':
      return [{ operator: 'eq', label: t('view.operator.equals') }, ...empties]
    case 'date':
      return [
        { operator: 'before', label: t('view.operator.before') },
        { operator: 'on', label: t('view.operator.on') },
        { operator: 'after', label: t('view.operator.after') },
        ...empties,
      ]
    default:
      return [{ operator: 'contains', label: t('view.operator.contains') }, ...empties]
  }
}

/** Label of a filter field: item property or custom field of the list. */
export function filterFieldLabel(
  field: string,
  customFields: Array<Pick<OrganizationField, 'id' | 'name'>> = [],
): string {
  if (isFieldColumn(field))
    return (
      customFields.find((entry) => entry.id === fieldIdOf(field))?.name ?? t('view.deletedField')
    )
  return FILTER_FIELDS.find((entry) => entry.field === field)?.label ?? field
}

/** Short summary of a filter for its chip: “Status: To do, In progress”. */
export function filterSummary(
  filter: ViewFilter,
  customFields: Array<Pick<OrganizationField, 'id' | 'name' | 'type'>> = [],
  /** Name of an assigned person, from their id. */
  assigneeName: (id: string) => string = (id) => (id === 'me' ? t('common.me') : id),
): string {
  const label = filterFieldLabel(filter.field, customFields)
  const custom = isFieldColumn(filter.field)
    ? customFields.find((entry) => entry.id === fieldIdOf(filter.field))
    : undefined
  const operator = filterOperatorsFor(filter.field, custom).find(
    (entry) => entry.operator === filter.operator,
  )
  const values = (filter.values ?? []).map((value) =>
    value === 'true' ? t('common.yes') : value === 'false' ? t('common.no') : value,
  )
  if (filter.operator === 'empty' || filter.operator === 'not-empty')
    return t('view.filter.state', { field: label, operator: operator?.label }).trim()
  if (filter.field === 'assignees')
    return t('common.labelValue', {
      label,
      value: (filter.values ?? []).map(assigneeName).join(', '),
    })
  if (['status', 'type', 'title'].includes(filter.field) || custom)
    return t('common.labelValue', { label, value: values.join(', ') })
  return t('view.filter.condition', {
    field: label,
    operator: operator?.label,
    value: values.join(', '),
  }).trim()
}

// The server filters a view shared on its own with a member in the same way
// (`internal/productivity/view_match.go`): any change to the filters is made on both sides.
export function matchesFilter(
  item: OrganizationItem,
  filter: ViewFilter,
  items: OrganizationItem[] = [],
  now = new Date(),
  /** Assignment id of the person who reads the view (“Assigned to me”). */
  me = '',
  /** Votes of the portal by item id, read by the team only. */
  votes: Record<string, number> = {},
): boolean {
  if (!isCompleteFilter(filter)) return true
  const values = filter.values ?? []
  switch (filter.field) {
    case 'title':
      return itemTitle(item)
        .toLowerCase()
        .includes((values[0] ?? '').toLowerCase())
    case 'status':
    case 'type': {
      const value = filter.field === 'status' ? itemStatus(item) : itemType(item)
      return values.includes(value)
    }
    case 'dueAt': {
      const day = utcDay(itemDueAt(item))
      switch (filter.operator) {
        case 'empty':
          return !day
        case 'not-empty':
          return Boolean(day)
        case 'before':
          return Boolean(day) && day < (values[0] ?? '')
        case 'after':
          return Boolean(day) && day > (values[0] ?? '')
        case 'on':
          return day === (values[0] ?? '')
        default:
          return true
      }
    }
    case 'completedAt': {
      if (!item.completedAt) return false
      const completedAt = new Date(item.completedAt)
      if (Number.isNaN(completedAt.getTime())) return false
      if (filter.operator === 'before' || filter.operator === 'after') {
        const day = utcDay(item.completedAt)
        return filter.operator === 'before'
          ? Boolean(day) && day < (values[0] ?? '')
          : Boolean(day) && day > (values[0] ?? '')
      }
      const age = now.getTime() - completedAt.getTime()
      const threshold = Number(values[0]) * 24 * 60 * 60 * 1000
      if (!Number.isFinite(threshold) || threshold < 0) return false
      return filter.operator === 'older-than-days'
        ? age > threshold
        : filter.operator === 'newer-than-days'
          ? age < threshold
          : true
    }
    case 'assignees':
      return matchesAssignees(item.assignees, filter.operator, values, me)
    case 'portalVotes':
      return (votes[item.id] ?? 0) >= Number(values[0])
    case 'hasParent':
      return Boolean(item.parentId) === (values[0] === 'true')
    case 'isParent':
      return Boolean(item.isParent) === (values[0] === 'true')
    case 'parentId':
      return item.parentId === values[0]
    case 'parentType':
      return item.parentType === values[0]
    case 'depth':
      return item.depth === Number(values[0])
    case 'descendants': {
      const byId = new Map(items.map((candidate) => [candidate.id, candidate]))
      let parentId = item.parentId
      const seen = new Set<string>()
      while (parentId && !seen.has(parentId)) {
        if (parentId === values[0]) return true
        seen.add(parentId)
        parentId = byId.get(parentId)?.parentId
      }
      return false
    }
    default:
      return isFieldColumn(filter.field) ? matchesFieldFilter(item, filter) : true
  }
}

function matchesFilterExpression(
  item: OrganizationItem,
  node: ViewFilterNode,
  items: OrganizationItem[],
  now: Date,
  me: string,
  votes: Record<string, number>,
): boolean | undefined {
  if (!isFilterGroup(node))
    return isCompleteFilter(node) ? matchesFilter(item, node, items, now, me, votes) : undefined

  const results = (node.children ?? [])
    .map((child) => matchesFilterExpression(item, child, items, now, me, votes))
    .filter((result): result is boolean => result !== undefined)
  if (!results.length) return undefined
  return node.logic === 'or' ? results.some(Boolean) : results.every(Boolean)
}

/** Options of `applyViewState` that come from the list rather than from the view. */
export type ApplyOptions = {
  /** Statuses of the `done` and `closed` groups, hidden by “Hide finished items”. */
  closedStatuses?: string[]
  /** Definitions allow standard fields to use their semantic ordering. */
  fields?: OrganizationField[]
  /** Assignment id of the signed-in person, for “Assigned to me”. */
  me?: string
  /** Votes of the portal by item id: a criterion of sort and of filter, never edited here. */
  votes?: Record<string, number>
}

/** An item is finished when its status is in a done/closed group, or, without one, once completed. */
export function isClosedItem(item: OrganizationItem, closedStatuses: string[] = []): boolean {
  const status = itemStatus(item)
  return closedStatuses.includes(status) || (!status && Boolean(item.completedAt))
}

export function applyViewState(
  items: OrganizationItem[],
  state: ViewState,
  search = '',
  options: ApplyOptions = {},
  now = new Date(),
): OrganizationItem[] {
  const needle = search.trim().toLowerCase()
  const publicIDNeedle = needle.replace(/-/g, '')
  const expression = filterExpressionFromState(state)
  const filtered = items.filter((item) => {
    const publicID = item.publicId?.toLowerCase()
    const matchesSearch =
      !needle ||
      itemTitle(item).toLowerCase().includes(needle) ||
      Boolean(
        publicID &&
        (publicID.includes(needle) ||
          (publicIDNeedle && publicID.replace(/-/g, '').includes(publicIDNeedle))),
      )
    return (
      matchesSearch &&
      (!state.hideClosed || !isClosedItem(item, options.closedStatuses)) &&
      matchesFilterExpression(
        item,
        expression,
        items,
        now,
        options.me ?? '',
        options.votes ?? {},
      ) !== false
    )
  })
  const sorts = state.sorts.length ? state.sorts : [{ field: 'order', direction: 'asc' as const }]
  return [...filtered].sort((a, b) => {
    for (const sort of sorts) {
      const result = compareBy(a, b, sort, options.fields, options.votes)
      if (result) return result
    }
    return 0
  })
}

/**
 * Sort by click on a Table header: ascending, descending, then removed, without touching the other
 * criteria of the multiple sort. A new criterion goes first.
 */
export function toggleHeaderSort(sorts: ViewSort[], field: string): ViewSort[] {
  const current = sorts.find((sort) => sort.field === field)
  if (!current) return [{ field, direction: 'asc' as const }, ...sorts].slice(0, MAX_SORTS)
  if (current.direction === 'asc')
    return sorts.map((sort) =>
      sort.field === field ? { field, direction: 'desc' as const } : sort,
    )
  return sorts.filter((sort) => sort.field !== field)
}

/** Fields offered by “Add a sort”: “Order” is already the default sort, without effect. */
export function nextSortField(sorts: ViewSort[], fields: string[]): string | undefined {
  const used = new Set(sorts.map((sort) => sort.field))
  return fields.find((field) => field !== 'order' && !used.has(field))
}

/**
 * Next operator of a filter: the value entered is kept when the new operator expects one of the
 * same kind (“before” → “after”), cleared otherwise.
 */
export function withOperator(filter: ViewFilter, operator: string): ViewFilter {
  const noValue = (op: string) => op === 'empty' || op === 'not-empty'
  const relativeDays = (op: string) => op === 'older-than-days' || op === 'newer-than-days'
  const sameValueKind =
    filter.field !== 'completedAt' || relativeDays(operator) === relativeDays(filter.operator)
  const keep = !noValue(operator) && !noValue(filter.operator) && sameValueKind
  return { ...filter, operator, values: keep ? [...filter.values] : [] }
}

/** Statuses offered by the filter: those of the list in workflow order, then the others. */
export function statusFilterChoices(listStatuses: string[], used: string[]): string[] {
  return [...new Set([...listStatuses, ...used])]
}

/** Controls of the bar that have an effect in each type of view. */
export function viewControls(kind: ViewKind) {
  return {
    group: kind === 'list',
    density: kind === 'list',
    children: kind === 'list',
    boardColumns: kind === 'board',
  }
}

export type GroupOptions = {
  /** Workflow order of statuses: status groups follow it instead of the alphabet. */
  statusOrder?: string[]
  /** Statuses shown even when empty, so an item can be dropped into them. */
  includeStatuses?: string[]
  /** Fields available for grouping by value. */
  fields?: OrganizationField[]
  /** Name to display for a stored item type. */
  typeLabel?: (type: string) => string
}

export function groupItems(
  items: OrganizationItem[],
  groupBy: string,
  options: GroupOptions = {},
): ItemGroup[] {
  if (!groupBy) return [{ key: '', label: '', items }]
  const groups = new Map<string, ItemGroup>()
  const groupFieldId = isFieldColumn(groupBy) ? fieldIdOf(groupBy) : ''
  const groupField = options.fields?.find(
    (field) =>
      field.id === groupFieldId &&
      (field.type === 'tags' || field.provenance === 'standard:priority'),
  )
  if (groupBy === 'status')
    for (const name of options.includeStatuses ?? [])
      groups.set(name, { key: name, label: name, items: [] })
  for (const item of items) {
    const tagSet =
      groupField?.type === 'tags'
        ? [...new Set(item.fields?.[groupField.id]?.options ?? [])].sort()
        : []
    const raw =
      groupField?.type === 'tags'
        ? JSON.stringify(tagSet)
        : groupField?.provenance === 'standard:priority'
          ? (item.fields?.[groupField.id]?.option ?? '')
          : groupBy === 'status'
            ? itemStatus(item)
            : groupBy === 'type'
              ? itemType(item)
              : utcDay(itemDueAt(item))
    const empty =
      { status: t('status.none'), type: t('view.noType'), dueAt: t('calendarView.undated') }[
        groupBy
      ] ?? ''
    const label =
      groupField?.type === 'tags'
        ? tagSet.join(', ') || t('view.noTags')
        : groupField?.provenance === 'standard:priority'
          ? raw || t('view.noPriority')
          : groupBy === 'dueAt' && raw
            ? formatDay(raw)
            : groupBy === 'type' && raw
              ? (options.typeLabel?.(raw) ?? raw)
              : raw || empty
    const group = groups.get(raw) ?? { key: raw, label, items: [] }
    group.items.push(item)
    groups.set(raw, group)
  }
  const order = options.statusOrder ?? []
  const rank = (key: string) => (order.includes(key) ? order.indexOf(key) : order.length)
  return [...groups.values()].sort((a, b) => {
    if (!a.key && b.key) return 1
    if (a.key && !b.key) return -1
    if (groupBy === 'status' && order.length && rank(a.key) !== rank(b.key))
      return rank(a.key) - rank(b.key)
    if (groupField?.provenance === 'standard:priority') {
      const priorityOrder = groupField.options ?? []
      const priorityRank = (key: string) => {
        const index = priorityOrder.indexOf(key)
        return index < 0 ? priorityOrder.length : index
      }
      if (priorityRank(a.key) !== priorityRank(b.key))
        return priorityRank(a.key) - priorityRank(b.key)
    }
    return groupBy === 'dueAt' ? a.key.localeCompare(b.key) : compareText(a.label, b.label)
  })
}

export const duplicateName = (name: string) => t('itemActions.copyName', { title: name })

export function distinctValues(items: OrganizationItem[], field: 'status' | 'type'): string[] {
  const read = field === 'status' ? itemStatus : itemType
  return [...new Set(items.map(read).filter(Boolean))].sort(compareText)
}

/** Number of controls that change what the view shows, for the "Filtrer" badge. */
export const activeFilterCount = (state: ViewState) => state.filters.filter(isCompleteFilter).length

export const legacyDensity = (density: ViewDensity): 'confortable' | 'compact' =>
  density === 'comfortable' ? 'confortable' : 'compact'

/**
 * Statuses shown as Board columns after checking or unchecking `name` (empty: all). At least one
 * column stays visible: unchecking everything would mean showing everything.
 */
export function toggleVisibleStatus(
  all: string[],
  visible: string[],
  name: string,
  checked: boolean,
): string[] {
  const current = visible.length ? visible : all
  const next = checked
    ? all.filter((status) => status === name || current.includes(status))
    : current.filter((status) => status !== name)
  if (!next.length) return visible
  return all.every((status) => next.includes(status)) ? [] : next
}
