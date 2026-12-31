import { inject, provide, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import type {
  CustomValue,
  ItemLinkBadge,
  ItemPullRequest,
  ListStatus,
  OrganizationField,
  OrganizationItem,
} from '@/lib/api'
import type { MenuEntry } from '@/lib/itemMenu'
import type { ReportRendered } from '@/composables/useRenderedItems'

/**
 * What the screen of a list makes available to its views (table, rows, cards, calendar): the views
 * display and emit, the screen keeps the services (optimistic versions, menus).
 */
export type ListContext = {
  editable: (item: OrganizationItem) => boolean
  statuses: ComputedRef<ListStatus[]>
  fields: ComputedRef<OrganizationField[]>
  selectedItemId: Ref<string>
  /** Item whose title is being edited or whose date opens, at the request of the menu. */
  renamingId: Ref<string>
  pickingDueId: Ref<string>
  endEdit: () => void
  open: (item: OrganizationItem) => void
  /** Address of the item, for its title: the browser can open it in a new tab. */
  hrefFor: (item: OrganizationItem) => string
  rename: (item: OrganizationItem, title: string) => void
  setStatus: (item: OrganizationItem, status: string) => void
  setDueDay: (item: OrganizationItem, day: string) => void
  changeField: (item: OrganizationItem, field: OrganizationField, value: CustomValue | null) => void
  invalidField: (message: string) => void
  menuFor: (item: OrganizationItem) => MenuEntry[]
  runMenu: (item: OrganizationItem, id: string) => void
  /** Linked pull requests from the projection, preloaded in batches by the list screen. */
  pullRequestsFor?: (item: OrganizationItem) => ItemPullRequest[]
  /** Relation counters (linked, blocked by, blocks), preloaded in batches by the list screen. */
  linkBadgeFor?: (item: OrganizationItem) => ItemLinkBadge | undefined
  /** A view declares the items it mounts; the screen only enriches those. */
  reportRendered?: ReportRendered
}

export const LIST_CONTEXT_KEY: InjectionKey<ListContext> = Symbol('list-context')

export const provideListContext = (context: ListContext) => provide(LIST_CONTEXT_KEY, context)

export function useListContext(): ListContext {
  const context = inject(LIST_CONTEXT_KEY)
  if (!context) throw new Error('useListContext must be called inside a list screen.')
  return context
}
