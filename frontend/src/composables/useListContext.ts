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
 * Ce que l'écran d'une liste met à disposition de ses vues (tableau, lignes, cartes, calendrier) :
 * les vues affichent et émettent, l'écran garde les services (versions optimistes, menus).
 */
export type ListContext = {
  editable: (item: OrganizationItem) => boolean
  statuses: ComputedRef<ListStatus[]>
  fields: ComputedRef<OrganizationField[]>
  selectedItemId: Ref<string>
  /** Élément dont le titre passe en édition ou dont la date s'ouvre, à la demande du menu. */
  renamingId: Ref<string>
  pickingDueId: Ref<string>
  endEdit: () => void
  open: (item: OrganizationItem) => void
  rename: (item: OrganizationItem, title: string) => void
  setStatus: (item: OrganizationItem, status: string) => void
  setDueDay: (item: OrganizationItem, day: string) => void
  changeField: (item: OrganizationItem, field: OrganizationField, value: CustomValue | null) => void
  invalidField: (message: string) => void
  menuFor: (item: OrganizationItem) => MenuEntry[]
  runMenu: (item: OrganizationItem, id: string) => void
  /** Pull Requests liées provenant de la projection, préchargées en lot par l'écran de liste. */
  pullRequestsFor?: (item: OrganizationItem) => ItemPullRequest[]
  /** Compteurs de relations (lié, bloqué par, bloque), préchargés en lot par l'écran de liste. */
  linkBadgeFor?: (item: OrganizationItem) => ItemLinkBadge | undefined
  /** Une vue déclare les éléments qu'elle monte ; l'écran n'enrichit que ceux-là. */
  reportRendered?: ReportRendered
}

export const LIST_CONTEXT_KEY: InjectionKey<ListContext> = Symbol('list-context')

export const provideListContext = (context: ListContext) => provide(LIST_CONTEXT_KEY, context)

export function useListContext(): ListContext {
  const context = inject(LIST_CONTEXT_KEY)
  if (!context) throw new Error('useListContext doit être appelé sous un écran de liste.')
  return context
}
