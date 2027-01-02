import type { Component } from 'vue'
import {
  Archive,
  ArrowUp,
  CalendarClock,
  Copy,
  CornerLeftUp,
  ArrowDown,
  ExternalLink,
  Eye,
  FileStack,
  FolderInput,
  Flag,
  Link,
  ListPlus,
  PanelRight,
  Pencil,
  Settings2,
  Star,
  Tag,
  Unlink,
  UserPlus,
  UserRound,
  ArchiveRestore,
  Columns3,
  ListTree,
} from '@/components/icons'
import type { ItemOpenMode, ListStatus, OrganizationItem } from '@/lib/api'
import { shortcutText, type ShortcutId } from '@/lib/shortcuts'
import { t } from '@/i18n'

/** Entry of an actions menu: action, submenu with the current value checked, or separator. */
export type MenuEntry =
  | {
      kind: 'action'
      id: string
      label: string
      icon?: Component
      danger?: boolean
      /** Keyboard shortcut shown on the right (see `lib/shortcuts`). */
      shortcut?: string
      /** An unavailable action stays visible, disabled, with its reason. */
      disabled?: boolean
      reason?: string
    }
  | {
      kind: 'sub'
      id: string
      label: string
      icon?: Component
      disabled?: boolean
      reason?: string
      options: MenuOption[]
    }
  | { kind: 'separator'; id: string }

export type MenuOption = { id: string; label: string; checked?: boolean; disabled?: boolean }

const action = (
  id: string,
  label: string,
  icon: Component,
  extra: { danger?: boolean; reason?: string | undefined; shortcut?: ShortcutId } = {},
): MenuEntry => ({
  kind: 'action',
  id,
  label,
  icon,
  ...(extra.shortcut ? { shortcut: shortcutText(extra.shortcut) } : {}),
  ...(extra.danger ? { danger: true } : {}),
  ...(extra.reason ? { disabled: true, reason: extra.reason } : {}),
})

const sub = (
  id: string,
  label: string,
  icon: Component,
  options: MenuOption[],
  reason?: string,
): MenuEntry => ({
  kind: 'sub',
  id,
  label,
  icon,
  options,
  ...(reason ? { disabled: true, reason } : {}),
})

const separator = (id: string): MenuEntry => ({ kind: 'separator', id })

export const OPEN_MODE_LABEL: Record<ItemOpenMode, string> = {
  panel: t('hierarchy.openMode.panel'),
  modal: t('hierarchy.openMode.modal'),
  fullscreen: t('hierarchy.openMode.fullscreen'),
}

export type ItemMenuInput = {
  item: OrganizationItem
  /** Projection list (without statuses): nothing can be changed there. */
  readonlyList: boolean
  statuses: ListStatus[]
  /** Lists to which the item can be moved. */
  lists: Array<{ id: string; name: string }>
  openMode: ItemOpenMode
  /** Types offered for “Change type”. */
  types: Array<{ id: string; name: string }>
  /** “Priority” select field of the list, when it exists. */
  priority?: { fieldId: string; options: string[]; current?: string }
  favorite: boolean
  /** Place of the item among its siblings: decides on “Move up” and “Move down”. */
  position?: { canUp: boolean; canDown: boolean }
  /** Are item templates available? Otherwise “Save as template” stays disabled. */
  templates?: boolean
  /** Administrator: can share the item (and its sub-items) with a member. */
  canShare?: boolean
}

/**
 * Choices that open an input or a dialog: the host screen places the focus itself, so the menu does
 * not give it back to its trigger when it closes.
 */
export const handsFocusOff = (id: string) =>
  id === 'open' ||
  id === 'rename' ||
  id === 'icon' ||
  id === 'remove' ||
  id === 'subitem' ||
  id === 'parent-set' ||
  id === 'parent-open' ||
  id === 'save-template' ||
  id === 'due:pick' ||
  id === 'open-readonly' ||
  id.startsWith('open-in:') ||
  id.startsWith('configure:') ||
  id === 'new-item' ||
  id === 'new-folder' ||
  id === 'share' ||
  id === 'assign'

/** Reason why the item cannot be changed here, or `undefined` when it can. */
export function lockReason(item: OrganizationItem, readonlyList: boolean): string | undefined {
  if (item.sourceRef) return t('itemMenu.sourceReadOnly')
  if (item.accessPath) return t('itemMenu.parentReadOnly')
  if (item.access === 'read') return t('itemMenu.sharedReadOnly')
  if (readonlyList) return t('itemMenu.listReadOnly')
  return undefined
}

function dueOptions(item: OrganizationItem): MenuOption[] {
  const options: MenuOption[] = [
    { id: 'due:today', label: t('date.today') },
    { id: 'due:tomorrow', label: t('date.tomorrow') },
    { id: 'due:next-week', label: t('itemMenu.inOneWeek') },
    { id: 'due:pick', label: t('itemMenu.chooseDate') },
  ]
  if (item.dueAt) options.push({ id: 'due:none', label: t('itemMenu.removeDueDate') })
  return options
}

/** Menu of an active item: list row, board card, search result. */
export function itemMenu(input: ItemMenuInput): MenuEntry[] {
  const { item } = input
  const lock = lockReason(item, input.readonlyList)
  const hasChildren = Boolean(item.isParent)
  const moveLock =
    lock ?? (item.parentId || hasChildren ? t('itemMenu.detachBeforeMove') : undefined)

  return [
    action('open', t('common.open'), ExternalLink, { shortcut: 'item.open' }),
    sub(
      'open-in',
      t('itemMenu.openIn'),
      PanelRight,
      (Object.keys(OPEN_MODE_LABEL) as ItemOpenMode[]).map((mode) => ({
        id: `open-in:${mode}`,
        label: OPEN_MODE_LABEL[mode],
        checked: mode === input.openMode,
      })),
    ),
    separator('s1'),
    action('rename', t('common.rename'), Pencil, { reason: lock, shortcut: 'item.rename' }),
    action('duplicate', t('common.duplicate'), Copy, { reason: lock, shortcut: 'item.duplicate' }),
    action('copy-link', t('topbar.copyLink'), Link, { shortcut: 'item.copy-link' }),
    action('copy-public-id', t('itemMenu.copyReference'), Copy),
    ...(input.canShare ? [action('share', t('itemMenu.share'), UserPlus)] : []),
    separator('s2'),
    sub(
      'type',
      t('itemMenu.changeType'),
      Tag,
      input.types.map((type) => ({
        id: `type:${type.id}`,
        label: type.name,
        checked: type.id === item.type,
      })),
      lock ?? (input.types.length ? undefined : t('itemMenu.noType')),
    ),
    action('assign', t('itemMenu.assign'), UserRound, { reason: lock }),
    sub('due', t('item.dueDate'), CalendarClock, dueOptions(item), lock),
    sub(
      'priority',
      t('priority.title'),
      Flag,
      (input.priority?.options ?? []).map((option) => ({
        id: `priority:${option}`,
        label: option,
        checked: option === input.priority?.current,
      })),
      lock ?? (input.priority ? undefined : t('itemMenu.noPriority')),
    ),
    separator('s3'),
    action('subitem', t('itemMenu.createSubitem'), ListPlus, { reason: lock }),
    action(
      'parent-set',
      item.parentId ? t('itemMenu.changeParent') : t('itemMenu.setParent'),
      ListTree,
      {
        reason: lock,
      },
    ),
    action('parent-detach', t('bulk.detach'), Unlink, {
      reason: lock ?? (item.parentId ? undefined : t('itemMenu.hasNoParent')),
    }),
    action('parent-open', t('itemMenu.goToParent'), CornerLeftUp, {
      reason: item.parentId ? undefined : t('itemMenu.hasNoParent'),
    }),
    action('sibling-up', t('common.moveUp'), ArrowUp, {
      reason: lock ?? (input.position?.canUp ? undefined : t('itemMenu.alreadyFirst')),
    }),
    action('sibling-down', t('common.moveDown'), ArrowDown, {
      reason: lock ?? (input.position?.canDown ? undefined : t('itemMenu.alreadyLast')),
    }),
    sub(
      'move-list',
      t('itemMenu.moveToList'),
      FolderInput,
      input.lists.map((list) => ({
        id: `move-list:${list.id}`,
        label: list.name,
        checked: list.id === item.listId,
      })),
      moveLock ?? (input.lists.length > 1 ? undefined : t('itemMenu.noOtherList')),
    ),
    sub(
      'move-column',
      t('itemMenu.moveToColumn'),
      Columns3,
      input.statuses.map((status) => ({
        id: `move-column:${status.name}`,
        label: status.name,
        checked: status.name === item.status,
      })),
      lock ?? (input.statuses.length ? undefined : t('itemMenu.noStatuses')),
    ),
    separator('s4'),
    action(
      'favorite',
      input.favorite ? t('itemMenu.removeFavorite') : t('itemMenu.addFavorite'),
      Star,
    ),
    action('save-template', t('itemMenu.saveAsTemplate'), FileStack, {
      reason: lock ?? (input.templates ? undefined : t('itemMenu.templatesUnavailable')),
    }),
    separator('s5'),
    action('archive', t('common.archive'), Archive, {
      danger: true,
      reason: lock,
      shortcut: 'item.archive',
    }),
  ]
}

/** Menu of an archived item: reading and restoring, no change. */
export function archivedItemMenu(): MenuEntry[] {
  return [
    action('restore', t('common.restore'), ArchiveRestore),
    action('open-readonly', t('itemMenu.openReadOnly'), Eye),
    action('copy-link', t('topbar.copyLink'), Link),
  ]
}

export type ContainerKind = 'space' | 'folder' | 'list'

const CONTAINER_TEXT: Record<
  ContainerKind,
  { rename: string; duplicate: string; archive: string }
> = {
  space: {
    rename: t('tree.renameSpace'),
    duplicate: t('tree.duplicateSpace'),
    archive: t('tree.archiveSpace'),
  },
  folder: {
    rename: t('tree.renameFolder'),
    duplicate: t('tree.duplicateFolder'),
    archive: t('tree.archiveFolder'),
  },
  list: {
    rename: t('tree.renameList'),
    duplicate: t('tree.duplicateList'),
    archive: t('tree.archiveList'),
  },
}

export type ContainerMenuInput = {
  kind: ContainerKind
  favorite?: boolean
  canMoveUp: boolean
  canMoveDown: boolean
  /** Administrator: can share the space, the folder or the list with a member. */
  canShare?: boolean
}

/**
 * Menu of a list for a member who is not an administrator: they do not organize the workspace, they
 * add items where they can edit and keep their favorites. Nothing for a space or a folder.
 */
export function memberContainerMenu(input: {
  kind: ContainerKind
  favorite?: boolean
  canAdd: boolean
}): MenuEntry[] {
  if (input.kind !== 'list') return []
  const entries: MenuEntry[] = []
  if (input.canAdd)
    entries.push(action('new-item', t('nav.newItem.title'), ListPlus, { shortcut: 'new-item' }))
  entries.push(
    action(
      'favorite',
      input.favorite ? t('itemMenu.removeFavorite') : t('itemMenu.addFavorite'),
      Star,
    ),
  )
  return entries
}

/** Menu of a space, a folder or a list of the tree. */
export function containerMenu(input: ContainerMenuInput): MenuEntry[] {
  const text = CONTAINER_TEXT[input.kind]
  const entries: MenuEntry[] = [
    action(
      'new-item',
      input.kind === 'list' ? t('nav.newItem.title') : t('hierarchy.list.new'),
      ListPlus,
      {
        ...(input.kind === 'list' ? { shortcut: 'new-item' as const } : {}),
      },
    ),
  ]
  if (input.kind === 'space')
    entries.push(action('new-folder', t('hierarchy.folder.new'), FolderInput))
  entries.push(separator('s1'), action('rename', text.rename, Pencil))
  if (input.canShare) entries.push(action('share', t('itemMenu.share'), UserPlus))
  if (input.kind === 'list')
    entries.push(
      sub('configure', t('common.configure'), Settings2, [
        { id: 'configure:statuses', label: t('common.statuses') },
        { id: 'configure:fields', label: t('common.fields') },
        { id: 'configure:views', label: t('common.views') },
        { id: 'configure:templates', label: t('common.templates') },
      ]),
    )
  entries.push(
    action('duplicate', text.duplicate, Copy, {
      reason: t('itemMenu.duplicateUnavailable'),
    }),
  )
  if (input.kind === 'list') entries.push(action('move', t('tree.moveTo'), FolderInput))
  entries.push(
    action(
      'up',
      t('common.moveUp'),
      ArrowUp,
      input.canMoveUp ? {} : { reason: t('itemMenu.firstPosition') },
    ),
    action(
      'down',
      t('common.moveDown'),
      ArrowDown,
      input.canMoveDown ? {} : { reason: t('itemMenu.lastPosition') },
    ),
  )
  if (input.kind === 'list')
    entries.push(
      action(
        'favorite',
        input.favorite ? t('itemMenu.removeFavorite') : t('itemMenu.addFavorite'),
        Star,
      ),
    )
  entries.push(separator('s2'), action('archive', text.archive, Archive, { danger: true }))
  return entries
}
