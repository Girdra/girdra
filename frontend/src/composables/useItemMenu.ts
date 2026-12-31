import type { RouteLocationRaw, Router } from 'vue-router'
import type { ItemOpenMode, OrganizationField, OrganizationItem, OrganizationList } from '@/lib/api'
import { itemMenu, type MenuEntry } from '@/lib/itemMenu'
import { siblingPosition } from '@/lib/hierarchy'
import type { useItemActions } from '@/composables/useItemActions'
import { locateList } from '@/composables/useListLocation'
import { itemParam } from '@/lib/locations'
import { priorityField } from '@/lib/priority'
import { useAuth } from '@/composables/useAuth'
import { useShareDialog } from '@/composables/useShareDialog'
import { t } from '@/i18n'

type Actions = ReturnType<typeof useItemActions>

/** Menu actions that need an interface (input, dialog): the host screen handles them. */
export type ItemMenuUi = {
  open: (item: OrganizationItem, mode?: ItemOpenMode) => void
  rename: (item: OrganizationItem) => void
  pickDueDate: (item: OrganizationItem) => void
  createSubitem: (item: OrganizationItem) => void
  chooseParent: (item: OrganizationItem) => void
  saveAsTemplate: (item: OrganizationItem) => void
  notify: (message: string) => void
  /** After archiving: the screen confirms and can offer to undo. */
  archived: (item: OrganizationItem, archived: OrganizationItem) => void
}

export type ItemMenuContext = {
  actions: Actions
  ui: ItemMenuUi
  router: Router
  list: () => OrganizationList | undefined
  lists: () => OrganizationList[]
  fields: () => OrganizationField[]
  /** Items of the list, to find the parent and the place among the siblings. */
  items: () => OrganizationItem[]
  openMode: () => ItemOpenMode
  readonlyList: () => boolean
  /** Types offered in the list (id and name). */
  types: () => Array<{ id: string; name: string }>
  isFavorite: (path: string) => boolean
  toggleFavorite: (path: string) => void
}

/** Stable path of an item: key of its favorites (unchanged, to keep the existing favorites). */
export const itemPath = (item: Pick<OrganizationItem, 'id' | 'listId'>): RouteLocationRaw => ({
  path: '/lists',
  query: { listId: item.listId, item: item.id },
})

/**
 * Connects the actions menu of an item to the services: each choice runs with an optimistic
 * version, logical archiving and a reload after a conflict (see `useItemActions`).
 */
export function useItemMenu(context: ItemMenuContext) {
  const auth = useAuth()
  const shareDialog = useShareDialog()
  const pathOf = (item: OrganizationItem) => context.router.resolve(itemPath(item)).fullPath
  /** Readable address that is copied: `/spaces/<space>/<folder>/<list>?item=TASK-12`. */
  const linkOf = (item: OrganizationItem) =>
    context.router.resolve(locateList(item.listId, { item: itemParam(item) })).fullPath

  function priorityOf(item: OrganizationItem) {
    const field = priorityField(context.fields())
    if (!field?.options?.length) return undefined
    return {
      fieldId: field.id,
      options: field.options,
      ...(item.fields?.[field.id]?.option ? { current: item.fields[field.id]!.option! } : {}),
    }
  }

  function entriesFor(item: OrganizationItem): MenuEntry[] {
    const list = context.list()
    return itemMenu({
      item,
      readonlyList: context.readonlyList(),
      statuses: list?.statuses ?? [],
      lists: context
        .lists()
        .filter((entry) => !entry.archivedAt && !entry.id.startsWith('system:'))
        .map((entry) => ({ id: entry.id, name: entry.name })),
      openMode: context.openMode(),
      types: context.types(),
      ...(priorityOf(item) ? { priority: priorityOf(item)! } : {}),
      position: siblingPosition(context.items(), item),
      templates: true,
      favorite: context.isFavorite(pathOf(item)),
      canShare: auth.isAdmin.value && !item.id.startsWith('system:'),
    })
  }

  async function copyLink(item: OrganizationItem) {
    const link = new URL(linkOf(item), window.location.origin).toString()
    try {
      await navigator.clipboard.writeText(link)
      context.ui.notify(t('common.linkCopied'))
    } catch {
      context.ui.notify(link)
    }
  }

  /** Runs the choice `id` of the menu of `item`. */
  async function run(item: OrganizationItem, id: string) {
    const { actions, ui } = context
    const [name, ...rest] = id.split(':')
    const value = rest.join(':')
    switch (name) {
      case 'open':
        return ui.open(item)
      case 'open-in':
        return ui.open(item, value as ItemOpenMode)
      case 'rename':
        return ui.rename(item)
      case 'duplicate':
        return void (await actions.duplicate(item))
      case 'copy-link':
        return copyLink(item)
      case 'copy-public-id':
        if (!item.publicId) return ui.notify(t('itemActions.noReference'))
        try {
          await navigator.clipboard.writeText(item.publicId)
          ui.notify(t('publicId.copied', { id: item.publicId }))
        } catch {
          ui.notify(item.publicId)
        }
        return
      case 'type':
        return void (await actions.setType(item, value))
      case 'assign':
        // The panel reads the effective access of this item before it suggests members.
        return ui.open(item)
      case 'due': {
        if (value === 'pick') return ui.pickDueDate(item)
        if (value === 'none') return void (await actions.setDueDay(item, ''))
        const days = { today: 0, tomorrow: 1, 'next-week': 7 }[value]
        return days === undefined ? undefined : void (await actions.setDueIn(item, days))
      }
      case 'priority': {
        const priority = priorityOf(item)
        if (!priority) return undefined
        return void (await actions.setField(item, priority.fieldId, {
          type: 'select',
          option: value,
        }))
      }
      case 'subitem':
        return ui.createSubitem(item)
      case 'parent-set':
        return ui.chooseParent(item)
      case 'parent-detach':
        return void (await actions.setParent(item))
      case 'parent-open': {
        const parent = context.items().find((entry) => entry.id === item.parentId)
        return parent ? ui.open(parent) : ui.notify(t('itemActions.parentMissing'))
      }
      case 'sibling-up':
        return void (await actions.moveAmongSiblings(item, -1))
      case 'sibling-down':
        return void (await actions.moveAmongSiblings(item, 1))
      case 'move-list':
        return void (await actions.moveToList(item, value))
      case 'move-column':
        return void (await actions.setStatus(item, value))
      case 'favorite':
        return context.toggleFavorite(pathOf(item))
      case 'save-template':
        return ui.saveAsTemplate(item)
      case 'share':
        return shareDialog.open({ level: 'item', id: item.id, name: item.title })
      case 'archive': {
        const archived = await actions.archive(item)
        return archived ? ui.archived(item, archived) : undefined
      }
      default:
        return undefined
    }
  }

  return { entriesFor, run, linkOf }
}
