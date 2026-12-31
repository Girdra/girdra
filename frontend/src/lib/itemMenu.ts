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
} from '@lucide/vue'
import type { ItemOpenMode, ListStatus, OrganizationItem } from '@/lib/api'
import { shortcutText, type ShortcutId } from '@/lib/shortcuts'

/** Entrée d'un menu d'actions : action, sous-menu à valeur courante cochée, ou séparateur. */
export type MenuEntry =
  | {
      kind: 'action'
      id: string
      label: string
      icon?: Component
      danger?: boolean
      /** Raccourci clavier affiché à droite (voir `lib/shortcuts`). */
      shortcut?: string
      /** Une action indisponible reste visible, désactivée, avec sa raison. */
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
  panel: 'Panneau latéral',
  modal: 'Fenêtre modale',
  fullscreen: 'Plein écran',
}

export type ItemMenuInput = {
  item: OrganizationItem
  /** Liste de projection (sans statuts) : rien ne s'y modifie. */
  readonlyList: boolean
  statuses: ListStatus[]
  /** Listes où l'item peut être déplacé. */
  lists: Array<{ id: string; name: string }>
  openMode: ItemOpenMode
  /** Types proposés pour « Changer le type ». */
  types: Array<{ id: string; name: string }>
  /** Champ de sélection « Priorité » de la liste, quand il existe. */
  priority?: { fieldId: string; options: string[]; current?: string }
  favorite: boolean
  /** Place de l'item parmi ses frères : décide de « Monter » et « Descendre ». */
  position?: { canUp: boolean; canDown: boolean }
  /** Les modèles d'items sont-ils disponibles ? Sinon « Enregistrer comme modèle » reste désactivé. */
  templates?: boolean
  /** Administrateur : peut partager l'élément (et ses sous-éléments) avec un membre. */
  canShare?: boolean
}

/**
 * Choix qui ouvrent une saisie ou une fenêtre : l'écran hôte place le focus lui-même, le menu ne
 * le rend donc pas à son déclencheur en se fermant.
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

/** Raison pour laquelle l'item ne se modifie pas ici, ou `undefined` quand il est modifiable. */
export function lockReason(item: OrganizationItem, readonlyList: boolean): string | undefined {
  if (item.sourceRef) return 'Élément lié à une donnée métier : à modifier à sa source.'
  if (item.accessPath) return 'Ligne parente : seul l’élément qui vous est partagé se modifie.'
  if (item.access === 'read') return 'Partagé avec vous en lecture seule.'
  if (readonlyList) return 'Cette liste est en lecture seule.'
  return undefined
}

function dueOptions(item: OrganizationItem): MenuOption[] {
  const options: MenuOption[] = [
    { id: 'due:today', label: 'Aujourd’hui' },
    { id: 'due:tomorrow', label: 'Demain' },
    { id: 'due:next-week', label: 'Dans une semaine' },
    { id: 'due:pick', label: 'Choisir une date…' },
  ]
  if (item.dueAt) options.push({ id: 'due:none', label: 'Retirer l’échéance' })
  return options
}

/** Menu d'un item actif : ligne de liste, carte de board, résultat de recherche. */
export function itemMenu(input: ItemMenuInput): MenuEntry[] {
  const { item } = input
  const lock = lockReason(item, input.readonlyList)
  const hasChildren = Boolean(item.isParent)
  const moveLock =
    lock ??
    (item.parentId || hasChildren
      ? 'Détachez le parent et les sous-éléments avant de changer de liste.'
      : undefined)

  return [
    action('open', 'Ouvrir', ExternalLink, { shortcut: 'item.open' }),
    sub(
      'open-in',
      'Ouvrir dans',
      PanelRight,
      (Object.keys(OPEN_MODE_LABEL) as ItemOpenMode[]).map((mode) => ({
        id: `open-in:${mode}`,
        label: OPEN_MODE_LABEL[mode],
        checked: mode === input.openMode,
      })),
    ),
    separator('s1'),
    action('rename', 'Renommer', Pencil, { reason: lock, shortcut: 'item.rename' }),
    action('duplicate', 'Dupliquer', Copy, { reason: lock, shortcut: 'item.duplicate' }),
    action('copy-link', 'Copier le lien', Link, { shortcut: 'item.copy-link' }),
    action('copy-public-id', 'Copier la référence Girdra', Copy),
    ...(input.canShare ? [action('share', 'Partager…', UserPlus)] : []),
    separator('s2'),
    sub(
      'type',
      'Changer le type',
      Tag,
      input.types.map((type) => ({
        id: `type:${type.id}`,
        label: type.name,
        checked: type.id === item.type,
      })),
      lock ?? (input.types.length ? undefined : 'Aucun type disponible dans cette liste.'),
    ),
    action('assign', 'Assigner…', UserRound, { reason: lock }),
    sub('due', 'Échéance', CalendarClock, dueOptions(item), lock),
    sub(
      'priority',
      'Priorité',
      Flag,
      (input.priority?.options ?? []).map((option) => ({
        id: `priority:${option}`,
        label: option,
        checked: option === input.priority?.current,
      })),
      lock ?? (input.priority ? undefined : 'Ajoutez un champ « Priorité » à cette liste.'),
    ),
    separator('s3'),
    action('subitem', 'Créer un sous-item', ListPlus, { reason: lock }),
    action('parent-set', item.parentId ? 'Changer le parent…' : 'Définir le parent…', ListTree, {
      reason: lock,
    }),
    action('parent-detach', 'Détacher du parent', Unlink, {
      reason: lock ?? (item.parentId ? undefined : 'Cet élément n’a pas de parent.'),
    }),
    action('parent-open', 'Aller au parent', CornerLeftUp, {
      reason: item.parentId ? undefined : 'Cet élément n’a pas de parent.',
    }),
    action('sibling-up', 'Monter', ArrowUp, {
      reason: lock ?? (input.position?.canUp ? undefined : 'Déjà en premier parmi ses frères.'),
    }),
    action('sibling-down', 'Descendre', ArrowDown, {
      reason: lock ?? (input.position?.canDown ? undefined : 'Déjà en dernier parmi ses frères.'),
    }),
    sub(
      'move-list',
      'Déplacer vers la liste',
      FolderInput,
      input.lists.map((list) => ({
        id: `move-list:${list.id}`,
        label: list.name,
        checked: list.id === item.listId,
      })),
      moveLock ?? (input.lists.length > 1 ? undefined : 'Aucune autre liste disponible.'),
    ),
    sub(
      'move-column',
      'Déplacer vers la colonne',
      Columns3,
      input.statuses.map((status) => ({
        id: `move-column:${status.name}`,
        label: status.name,
        checked: status.name === item.status,
      })),
      lock ?? (input.statuses.length ? undefined : 'Cette liste n’a pas de statuts.'),
    ),
    separator('s4'),
    action('favorite', input.favorite ? 'Retirer des favoris' : 'Ajouter aux favoris', Star),
    action('save-template', 'Enregistrer comme modèle', FileStack, {
      reason: lock ?? (input.templates ? undefined : 'Les modèles ne sont pas encore disponibles.'),
    }),
    separator('s5'),
    action('archive', 'Archiver', Archive, {
      danger: true,
      reason: lock,
      shortcut: 'item.archive',
    }),
  ]
}

/** Menu d'un item archivé : consultation et restauration, aucune modification. */
export function archivedItemMenu(): MenuEntry[] {
  return [
    action('restore', 'Restaurer', ArchiveRestore),
    action('open-readonly', 'Ouvrir en lecture seule', Eye),
    action('copy-link', 'Copier le lien', Link),
  ]
}

export type ContainerKind = 'space' | 'folder' | 'list'

const CONTAINER_NAME: Record<ContainerKind, string> = {
  space: 'l’espace',
  folder: 'le dossier',
  list: 'la liste',
}

export type ContainerMenuInput = {
  kind: ContainerKind
  favorite?: boolean
  canMoveUp: boolean
  canMoveDown: boolean
  /** Administrateur : peut partager l'espace, le dossier ou la liste avec un membre. */
  canShare?: boolean
}

/**
 * Menu d'une liste pour un utilisateur (hors administrateurs) : il n'organise pas le workspace, il
 * ajoute des éléments là où il peut modifier et garde ses favoris. Rien pour un espace ou un dossier.
 */
export function memberContainerMenu(input: {
  kind: ContainerKind
  favorite?: boolean
  canAdd: boolean
}): MenuEntry[] {
  if (input.kind !== 'list') return []
  const entries: MenuEntry[] = []
  if (input.canAdd)
    entries.push(action('new-item', 'Nouvel élément', ListPlus, { shortcut: 'new-item' }))
  entries.push(
    action('favorite', input.favorite ? 'Retirer des favoris' : 'Ajouter aux favoris', Star),
  )
  return entries
}

/** Menu d'un espace, d'un dossier ou d'une liste de l'arborescence. */
export function containerMenu(input: ContainerMenuInput): MenuEntry[] {
  const name = CONTAINER_NAME[input.kind]
  const entries: MenuEntry[] = [
    action('new-item', input.kind === 'list' ? 'Nouvel élément' : 'Nouvelle liste', ListPlus, {
      ...(input.kind === 'list' ? { shortcut: 'new-item' as const } : {}),
    }),
  ]
  if (input.kind === 'space') entries.push(action('new-folder', 'Nouveau dossier', FolderInput))
  entries.push(separator('s1'), action('rename', `Renommer ${name}`, Pencil))
  if (input.canShare) entries.push(action('share', 'Partager…', UserPlus))
  if (input.kind === 'list')
    entries.push(
      sub('configure', 'Configurer', Settings2, [
        { id: 'configure:statuses', label: 'Statuts' },
        { id: 'configure:fields', label: 'Champs' },
        { id: 'configure:views', label: 'Vues' },
        { id: 'configure:templates', label: 'Modèles' },
      ]),
    )
  entries.push(
    action('duplicate', `Dupliquer ${name}`, Copy, {
      reason: 'La duplication n’est pas encore disponible.',
    }),
  )
  if (input.kind === 'list') entries.push(action('move', 'Déplacer vers…', FolderInput))
  entries.push(
    action(
      'up',
      'Monter',
      ArrowUp,
      input.canMoveUp ? {} : { reason: 'Déjà en première position.' },
    ),
    action(
      'down',
      'Descendre',
      ArrowDown,
      input.canMoveDown ? {} : { reason: 'Déjà en dernière position.' },
    ),
  )
  if (input.kind === 'list')
    entries.push(
      action('favorite', input.favorite ? 'Retirer des favoris' : 'Ajouter aux favoris', Star),
    )
  entries.push(separator('s2'), action('archive', `Archiver ${name}`, Archive, { danger: true }))
  return entries
}
