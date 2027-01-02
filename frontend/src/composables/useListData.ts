import { computed, getCurrentScope, onScopeDispose, ref, watch, type Ref } from 'vue'
import type { OrganizationField, OrganizationItem, OrganizationList } from '@/lib/api'
import { boardColumns } from '@/lib/board'
import { fieldIdOf, fieldLabel, isFieldColumn, liveFields } from '@/lib/customFields'
import {
  COLUMN_LABELS,
  applyViewState,
  distinctValues,
  groupItems,
  statusFilterChoices,
  type ViewState,
} from '@/lib/listViews'
import { emptyListMessage } from '@/lib/sourceLinks'
import { useAuth } from '@/composables/useAuth'
import { usePortalVotes } from '@/composables/usePortalVotes'
import { useTaskTypes } from '@/composables/useTaskTypes'

/** What the screen of a list computes from its items, its fields and the active view. */
export function useListData(deps: {
  list: () => OrganizationList
  items: Ref<Record<string, OrganizationItem[]>>
  fields: Ref<OrganizationField[]>
  selectedListId: Ref<string>
  selectedItemId: Ref<string>
  viewState: Ref<ViewState>
  search: Ref<string>
}) {
  const { items, fields, selectedListId, selectedItemId, viewState, search } = deps
  const activeList = computed(() => deps.list())
  const clock = ref(new Date())
  if (getCurrentScope()) {
    const clockTimer = setInterval(() => {
      clock.value = new Date()
    }, 60_000)
    onScopeDispose(() => clearInterval(clockTimer))
  }
  const emptyMessage = computed(() => emptyListMessage())
  const listItems = computed(() => items.value[selectedListId.value] ?? [])
  const { assigneeId } = useAuth()
  const { votes: portalVotes, load: loadPortalVotes } = usePortalVotes()
  // The votes are only read when the view sorts or filters by them.
  const usesVotes = computed(() => JSON.stringify(viewState.value).includes('"portalVotes"'))
  watch(usesVotes, (used) => used && void loadPortalVotes(), { immediate: true })
  const { labelOf } = useTaskTypes()
  const closedStatuses = computed(() =>
    (activeList.value.statuses ?? [])
      .filter((status) => status.group === 'done' || status.group === 'closed')
      .map((status) => status.name),
  )
  const activeItems = computed(() =>
    applyViewState(
      listItems.value,
      viewState.value,
      search.value,
      {
        closedStatuses: closedStatuses.value,
        fields: liveFieldList.value,
        me: assigneeId.value,
        votes: portalVotes.value,
      },
      clock.value,
    ),
  )
  // The selection is an identity, not a result of the view: filters and search hide rows without
  // closing the item panel.
  const selectedItem = computed(() =>
    listItems.value.find((item) => item.id === selectedItemId.value),
  )
  const liveFieldList = computed(() => liveFields(fields.value))
  const fieldById = computed(() => new Map(liveFieldList.value.map((field) => [field.id, field])))
  /** Columns still meaningful: a field archived since the view was saved is skipped. */
  const visibleColumns = computed(() =>
    viewState.value.columns.filter(
      (column) => !isFieldColumn(column) || fieldById.value.has(fieldIdOf(column)),
    ),
  )
  const fieldColumns = computed(() =>
    visibleColumns.value
      .filter(isFieldColumn)
      .map((column) => fieldById.value.get(fieldIdOf(column))!),
  )
  const columnLabel = (column: string) =>
    isFieldColumn(column)
      ? fieldById.value.has(fieldIdOf(column))
        ? fieldLabel(fieldById.value.get(fieldIdOf(column))!)
        : ''
      : (COLUMN_LABELS[column] ?? column)
  const listStatuses = computed(() => activeList.value.statuses ?? [])
  const statusNames = computed(() => listStatuses.value.map((status) => status.name))
  // A list shared as read only with a member cannot be changed.
  const readonlyList = computed(
    () => activeList.value.capability === 'projected' || activeList.value.access === 'read',
  )
  /** A custom sort makes the manual position ineffective. */
  const manualOrder = computed(() => viewState.value.sorts.length === 0)
  const groupedItems = computed(() =>
    groupItems(activeItems.value, viewState.value.groupBy, {
      statusOrder: statusNames.value,
      includeStatuses: readonlyList.value ? [] : statusNames.value,
      fields: liveFieldList.value,
      typeLabel: labelOf,
    }),
  )
  const boardColumnList = computed(() => boardColumns(listStatuses.value, activeItems.value))
  /** Statuses offered by the filters: those of the list in workflow order, then the others. */
  const statusChoices = computed(() =>
    statusFilterChoices(statusNames.value, distinctValues(listItems.value, 'status')),
  )
  const typeChoices = computed(() => distinctValues(listItems.value, 'type'))

  return {
    emptyMessage,
    listItems,
    activeItems,
    selectedItem,
    liveFieldList,
    fieldById,
    visibleColumns,
    fieldColumns,
    columnLabel,
    listStatuses,
    readonlyList,
    manualOrder,
    groupedItems,
    boardColumnList,
    statusChoices,
    typeChoices,
  }
}
