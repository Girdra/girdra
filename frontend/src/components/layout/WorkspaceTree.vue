<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  ChevronDown,
  ChevronRight,
  FolderInput,
  FolderPlus,
  ListPlus,
  Plus,
  Star,
} from '@lucide/vue'
import Collapse from '@/components/ui/Collapse.vue'
import { Skeleton } from '@/components/ui/skeleton'
import CountBadge from '@/components/ds/CountBadge.vue'
import ItemActionsMenu from '@/components/menu/ItemActionsMenu.vue'
import ItemContextMenu from '@/components/menu/ItemContextMenu.vue'
import ActionMenu, { type ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import HierarchyDialog, { type HierarchyDetails } from './HierarchyDialog.vue'
import MoveListDialog from './MoveListDialog.vue'
import { useProductivityPreferences } from '@/composables/useProductivityPreferences'
import { useWorkspace } from '@/composables/useWorkspace'
import { locateList, useListLocation } from '@/composables/useListLocation'
import { segmentOf } from '@/lib/slug'
import { finalIndex, treeDropIntent, type TreeDrop } from '@/lib/treeDrop'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'
import { hierarchyColor, hierarchyIcon, type HierarchyKind } from '@/lib/hierarchyStyle'
import { containerMenu, memberContainerMenu, type MenuEntry } from '@/lib/itemMenu'
import { useAuth } from '@/composables/useAuth'
import { useShareDialog } from '@/composables/useShareDialog'
import {
  ancestorsOfList,
  moveDestinations,
  type FolderNode,
  type SpaceNode,
  type MoveDestination,
} from '@/lib/workspace'

type Dialog =
  | {
      type: 'form'
      mode: 'create' | 'edit'
      kind: HierarchyKind
      space?: OrganizationSpace
      folder?: OrganizationFolder
      list?: OrganizationList
      context?: string
      initial?: Partial<HierarchyDetails>
    }
  | { type: 'move'; list: OrganizationList }
  | { type: 'move-folder'; folder: OrganizationFolder }
  | { type: 'archive'; kind: HierarchyKind; id: string; name: string }

const emit = defineEmits<{ navigate: [] }>()
const router = useRouter()
const { preferences, isFavorite, toggleFavorite, remember } = useProductivityPreferences()
const workspace = useWorkspace()
const { tree, lists, busy, notice, loaded } = workspace

const storageKey = 'girdra-navigation-tree'
const expanded = ref<string[]>(loadExpanded())
const dialog = ref<Dialog | null>(null)
const folderDestination = ref('')

function loadExpanded(): string[] {
  try {
    const raw = localStorage.getItem(storageKey)
    if (raw === null) return []
    const value: unknown = JSON.parse(raw)
    return Array.isArray(value)
      ? value.filter((item): item is string => typeof item === 'string')
      : []
  } catch {
    return []
  }
}
const hadStoredState = (() => {
  try {
    return localStorage.getItem(storageKey) !== null
  } catch {
    return false
  }
})()
function persistExpanded() {
  try {
    localStorage.setItem(storageKey, JSON.stringify(expanded.value))
  } catch {
    // The tree still works without storage; it simply forgets what was open.
  }
}
const isOpen = (id: string) => expanded.value.includes(id)
function setOpen(id: string, open: boolean) {
  if (isOpen(id) === open) return
  expanded.value = open ? [...expanded.value, id] : expanded.value.filter((item) => item !== id)
  persistExpanded()
}
const toggle = (id: string) => setOpen(id, !isOpen(id))

const { currentListId } = useListLocation()
/** Clé des favoris et des récents d'une liste (adresse historique, conservée telle quelle). */
const listPath = (list: OrganizationList) => `/listes?listId=${list.id}`
const favoriteLists = computed(() => lists.value.filter((list) => isFavorite(listPath(list))))
const recentLists = computed(() =>
  preferences.value.recent
    .map((path) => lists.value.find((list) => path === listPath(list)))
    .filter((list): list is OrganizationList => Boolean(list)),
)
const destinations = computed(() => moveDestinations(tree.value))
type DragNode = { kind: 'space' | 'folder' | 'list'; id: string }
/** Annonce du dépôt pour les lecteurs d'écran (zone `aria-live`). */
const dropAnnouncement = ref('')
const dragNode = ref<DragNode | null>(null)
const treeEl = ref<HTMLElement | null>(null)
let sourceRow: HTMLElement | null = null
let overRow: HTMLElement | null = null
/** Image portée par le curseur : la ligne sur une carte qui penche, au lieu d'un texte à plat. */
function tiltedDragImage(event: DragEvent, row: HTMLElement) {
  if (
    !event.dataTransfer?.setDragImage ||
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  )
    return
  const rect = row.getBoundingClientRect()
  const margin = 12
  const frame = document.createElement('div')
  Object.assign(frame.style, {
    position: 'fixed',
    top: '-1000px',
    left: '-1000px',
    padding: `${margin}px`,
    pointerEvents: 'none',
  })
  const ghost = row.cloneNode(true) as HTMLElement
  Object.assign(ghost.style, {
    width: `${rect.width}px`,
    background: 'var(--color-bg-surface)',
    boxShadow: 'var(--shadow-lg)',
    color: 'var(--color-text-primary)',
    rotate: '-2deg',
  })
  frame.append(ghost)
  document.body.append(frame)
  event.dataTransfer.setDragImage(
    frame,
    event.clientX - rect.left + margin,
    event.clientY - rect.top + margin,
  )
  setTimeout(() => frame.remove(), 0)
}
function startDrag(event: DragEvent, node: DragNode) {
  dragNode.value = node
  const row = event.currentTarget as HTMLElement
  sourceRow = row
  // Attribut posé après le début du glissement : le navigateur a déjà pris l'image du curseur.
  setTimeout(() => row.setAttribute('data-dragging', 'true'), 0)
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', `${node.kind}:${node.id}`)
    tiltedDragImage(event, row)
  }
}
/** Zone de la ligne survolée : avant, après ou dedans (voir `treeDropIntent`), `null` si refusée. */
function dropPosition(event: DragEvent, row: HTMLElement | null): TreeDrop | null {
  const source = dragNode.value
  const kind = row?.dataset.treeKind as DragNode['kind'] | undefined
  if (!source || !row || !kind) return null
  const rect = row.getBoundingClientRect()
  return treeDropIntent(source.kind, kind, event.clientY - rect.top, rect.height)
}
/**
 * La ligne survolée s'éclaire et dit où l'élément tombera : trait de 2 px au bord pour « avant » et
 * « après », cadre pour « dedans » (`data-drop-over`).
 */
function markOver(event: DragEvent) {
  const row = (event.target as HTMLElement).closest<HTMLElement>('[role="treeitem"]')
  const position = row && row !== sourceRow ? dropPosition(event, row) : null
  const target = position ? row : null
  if (target !== overRow) {
    overRow?.removeAttribute('data-drop-over')
    overRow = target
  }
  if (overRow && position && overRow.getAttribute('data-drop-over') !== position)
    overRow.setAttribute('data-drop-over', position)
}
function leaveTree(event: DragEvent) {
  if (treeEl.value?.contains(event.relatedTarget as Node | null)) return
  overRow?.removeAttribute('data-drop-over')
  overRow = null
}
function endDrag() {
  dragNode.value = null
  overRow?.removeAttribute('data-drop-over')
  sourceRow?.removeAttribute('data-dragging')
  overRow = null
  sourceRow = null
}
/** Autorise le dépôt seulement là où la hiérarchie l'accepte (le curseur le montre). */
function allowDrop(event: DragEvent) {
  if (!dropPosition(event, event.currentTarget as HTMLElement)) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
}
const dropLabel = {
  space: (name: string) => `l’espace « ${name} »`,
  folder: (name: string) => `le dossier « ${name} »`,
  list: (name: string) => `la liste « ${name} »`,
}
const kindNoun = { space: 'Espace', folder: 'Dossier', list: 'Liste' }
/** Dépôt sur une ligne : zone visée, puis la source à ranger (la source est oubliée ensuite). */
function takeDrop(event: DragEvent) {
  event.preventDefault()
  const position = dropPosition(event, event.currentTarget as HTMLElement)
  const source = dragNode.value
  dragNode.value = null
  return position && source ? { position, source } : null
}
async function dropOnSpace(event: DragEvent, target: SpaceNode) {
  const drop = takeDrop(event)
  if (!drop || !target.space) return
  const { source, position } = drop
  if (position !== 'inside') {
    await dropAt('space', source, target.id, position)
    return
  }
  if (source.kind === 'list') {
    const list = lists.value.find((item) => item.id === source.id)
    if (list) {
      await workspace.moveList(list, {
        key: target.id,
        label: target.name,
        spaceId: target.id,
        folderId: '',
      })
      dropAnnouncement.value = `Liste « ${list.name} » déplacée dans ${dropLabel.space(target.name)}.`
    }
  } else if (source.kind === 'folder') {
    const folder = workspace.folders.value.find((item) => item.id === source.id)
    if (folder && folder.spaceId !== target.id) {
      await workspace.moveFolder(folder, target.id)
      dropAnnouncement.value = `Dossier « ${folder.name} » déplacé dans ${dropLabel.space(target.name)}.`
    }
  }
}
async function dropOnFolder(event: DragEvent, folder: OrganizationFolder) {
  const drop = takeDrop(event)
  if (!drop) return
  const { source, position } = drop
  if (position !== 'inside') {
    await dropAt('folder', source, folder.id, position)
    return
  }
  if (source.kind !== 'list') return
  const list = lists.value.find((item) => item.id === source.id)
  if (!list) return
  await workspace.moveList(list, {
    key: folder.id,
    label: folder.name,
    spaceId: folder.spaceId,
    folderId: folder.id,
  })
  dropAnnouncement.value = `Liste « ${list.name} » déplacée dans ${dropLabel.folder(folder.name)}.`
}
async function dropOnList(event: DragEvent, list: OrganizationList) {
  const drop = takeDrop(event)
  if (drop && drop.position !== 'inside') await dropAt('list', drop.source, list.id, drop.position)
}
/** Place la source avant ou après la cible parmi ses frères, par décalages successifs. */
async function dropAt(
  kind: DragNode['kind'],
  source: DragNode,
  targetId: string,
  position: 'before' | 'after',
) {
  if (source.kind !== kind || source.id === targetId) return
  const siblings =
    kind === 'space'
      ? workspace.spaces.value
      : kind === 'folder'
        ? workspace.folders.value.filter(
            (item) =>
              item.spaceId ===
              workspace.folders.value.find((entry) => entry.id === targetId)?.spaceId,
          )
        : workspace.lists.value.filter(
            (item) =>
              item.spaceId ===
                workspace.lists.value.find((entry) => entry.id === targetId)?.spaceId &&
              (item.folderId ?? '') ===
                (workspace.lists.value.find((entry) => entry.id === targetId)?.folderId ?? ''),
          )
  const ordered = [...siblings].sort((a, b) => (a.order ?? 0) - (b.order ?? 0))
  const from = ordered.findIndex((item) => item.id === source.id)
  const to = ordered.findIndex((item) => item.id === targetId)
  const final = finalIndex(from, to, position)
  if (final === null) return
  const direction = final > from ? 1 : -1
  const entity = ordered[from]!
  for (let step = from; step !== final; step += direction)
    await workspace.shift(kind, entity, direction)
  dropAnnouncement.value = `${kindNoun[kind]} « ${entity.name} » placé${kind === 'list' ? 'e' : ''} ${
    position === 'before' ? 'avant' : 'après'
  } « ${ordered[to]!.name} ».`
}

// First visit: show every space open; afterwards the user's own open/closed state wins.
const seeded = ref(hadStoredState)
watch(
  tree,
  (nodes) => {
    if (!seeded.value && nodes.some((node) => node.space)) {
      seeded.value = true
      expanded.value = nodes.map((node) => node.id)
      persistExpanded()
    }
    revealCurrentList()
  },
  { immediate: true },
)
watch(currentListId, revealCurrentList)
function revealCurrentList() {
  if (!currentListId.value) return
  for (const id of ancestorsOfList(tree.value, currentListId.value)) setOpen(id, true)
}

function goToList(list: OrganizationList) {
  emit('navigate')
  remember(listPath(list))
  void router.push(locateList(list.id))
}

const listCount = (node: SpaceNode) =>
  node.lists.length + node.folders.reduce((total, entry) => total + entry.lists.length, 0)
// Un utilisateur non administrateur ne gère pas l'organisation : ni création, ni déplacement, ni partage.
const { isAdmin } = useAuth()
const shareDialog = useShareDialog()
const spaceMenu = (node: SpaceNode): MenuEntry[] =>
  isAdmin.value
    ? containerMenu({
        kind: 'space',
        canMoveUp: workspace.canShift('space', node.space!, -1),
        canMoveDown: workspace.canShift('space', node.space!, 1),
        canShare: true,
      })
    : []
const spaceAddMenu: ActionMenuItem[] = [
  { id: 'folder', label: 'Nouveau dossier', icon: FolderPlus },
  { id: 'list', label: 'Nouvelle liste', icon: ListPlus },
]
const folderMenu = (folder: OrganizationFolder): MenuEntry[] =>
  isAdmin.value
    ? [
        ...containerMenu({
          kind: 'folder',
          canMoveUp: workspace.canShift('folder', folder, -1),
          canMoveDown: workspace.canShift('folder', folder, 1),
          canShare: true,
        }),
        { kind: 'action', id: 'move-folder', label: 'Déplacer vers…', icon: FolderInput },
      ]
    : []
const listMenu = (list: OrganizationList): MenuEntry[] =>
  isAdmin.value
    ? containerMenu({
        kind: 'list',
        favorite: isFavorite(listPath(list)),
        canMoveUp: workspace.canShift('list', list, -1),
        canMoveDown: workspace.canShift('list', list, 1),
        canShare: !list.id.startsWith('system:'),
      })
    : memberContainerMenu({
        kind: 'list',
        favorite: isFavorite(listPath(list)),
        canAdd: list.access === 'edit',
      })

/**
 * Adresse du nœud du formulaire : début affiché devant le slug et slugs (ou identifiants) déjà
 * pris par ses frères, pour proposer un slug libre et signaler un doublon avant l'envoi.
 */
const dialogAddress = computed(() => {
  const current = dialog.value
  if (current?.type !== 'form') return { taken: [], prefix: '' }
  const self = current.mode === 'edit' ? (current[current.kind]?.id ?? '') : ''
  const space =
    current.space ??
    workspace.spaces.value.find(
      (entry) => entry.id === (current.folder?.spaceId ?? current.list?.spaceId),
    )
  const folder =
    current.folder ??
    (current.list?.folderId
      ? workspace.folders.value.find((entry) => entry.id === current.list!.folderId)
      : undefined)
  const active = <T extends { archivedAt?: string }>(entry: T) => !entry.archivedAt
  const siblings: Array<{ id: string; slug?: string }> =
    current.kind === 'space'
      ? workspace.spaces.value.filter(active)
      : current.kind === 'folder'
        ? workspace.folders.value.filter((entry) => active(entry) && entry.spaceId === space?.id)
        : lists.value.filter(
            (entry) =>
              active(entry) &&
              entry.spaceId === space?.id &&
              (entry.folderId ?? '') === (folder?.id ?? ''),
          )
  const taken = siblings
    .filter((entry) => entry.id !== self)
    .flatMap((entry) => (entry.slug ? [entry.slug, entry.id] : [entry.id]))
  const parents =
    current.kind === 'space' ? [] : current.kind === 'folder' || !folder ? [space] : [space, folder]
  const prefix = `/espaces/${parents.map((entry) => (entry ? `${segmentOf(entry)}/` : '')).join('')}`
  return { taken, prefix }
})

function openCreate(kind: HierarchyKind, space?: OrganizationSpace, folder?: OrganizationFolder) {
  const parent = folder ? `${space?.name} / ${folder.name}` : space?.name
  dialog.value = {
    type: 'form',
    mode: 'create',
    kind,
    ...(space ? { space } : {}),
    ...(folder ? { folder } : {}),
    ...(parent ? { context: `Dans ${parent}` } : {}),
  }
}

function onSpaceAdd(node: SpaceNode, id: string) {
  openCreate(id === 'folder' ? 'folder' : 'list', node.space!)
}

function onSpaceMenu(node: SpaceNode, id: string) {
  const space = node.space!
  if (id === 'share') shareDialog.open({ level: 'space', id: space.id, name: space.name })
  else if (id === 'new-item') openCreate('list', space)
  else if (id === 'new-folder') openCreate('folder', space)
  else if (id === 'rename')
    dialog.value = {
      type: 'form',
      mode: 'edit',
      kind: 'space',
      space,
      initial: {
        name: space.name,
        description: space.description,
        icon: space.icon,
        color: space.color,
        itemOpenMode: space.itemOpenMode,
        slug: space.slug ?? '',
      },
    }
  else if (id === 'up' || id === 'down') void workspace.shift('space', space, id === 'up' ? -1 : 1)
  else if (id === 'archive')
    dialog.value = {
      type: 'archive',
      kind: 'space',
      id: space.id,
      name: space.name,
    }
}

function onFolderMenu(space: SpaceNode, entry: FolderNode, id: string) {
  const folder = entry.folder
  if (id === 'share') shareDialog.open({ level: 'folder', id: folder.id, name: folder.name })
  else if (id === 'new-item') openCreate('list', space.space!, folder)
  else if (id === 'rename')
    dialog.value = {
      type: 'form',
      mode: 'edit',
      kind: 'folder',
      folder,
      initial: {
        name: folder.name,
        icon: folder.icon,
        color: folder.color,
        slug: folder.slug ?? '',
      },
    }
  else if (id === 'up' || id === 'down')
    void workspace.shift('folder', folder, id === 'up' ? -1 : 1)
  else if (id === 'move-folder') {
    folderDestination.value = folder.spaceId
    dialog.value = { type: 'move-folder', folder }
  } else if (id === 'archive')
    dialog.value = {
      type: 'archive',
      kind: 'folder',
      id: folder.id,
      name: folder.name,
    }
  void space
}

function onListMenu(list: OrganizationList, id: string) {
  if (id === 'share') shareDialog.open({ level: 'list', id: list.id, name: list.name })
  else if (id === 'new-item') {
    emit('navigate')
    void router.push(locateList(list.id, { add: '1' }))
  } else if (id.startsWith('configure:')) {
    emit('navigate')
    void router.push(locateList(list.id, { configure: id.slice(10) }))
  } else if (id === 'favorite') toggleFavorite(listPath(list))
  else if (id === 'rename')
    dialog.value = {
      type: 'form',
      mode: 'edit',
      kind: 'list',
      list,
      initial: {
        name: list.name,
        description: list.description,
        icon: list.icon,
        color: list.color,
        slug: list.slug ?? '',
      },
    }
  else if (id === 'move') dialog.value = { type: 'move', list }
  else if (id === 'up' || id === 'down') void workspace.shift('list', list, id === 'up' ? -1 : 1)
  else if (id === 'archive')
    dialog.value = { type: 'archive', kind: 'list', id: list.id, name: list.name }
}

async function submitForm(details: HierarchyDetails) {
  const current = dialog.value
  if (current?.type !== 'form') return
  if (current.mode === 'create') {
    if (current.kind === 'space') {
      const created = await workspace.createSpace(details)
      if (created) setOpen(created.id, true)
      else return
    } else if (current.kind === 'folder' && current.space) {
      const created = await workspace.createFolder(current.space.id, {
        name: details.name,
        icon: details.icon,
        color: details.color,
        slug: details.slug,
      })
      if (created) {
        setOpen(current.space.id, true)
        setOpen(created.id, true)
      } else return
    } else if (current.kind === 'list' && current.space) {
      const created = await workspace.createList(
        { spaceId: current.space.id, ...(current.folder ? { folderId: current.folder.id } : {}) },
        details,
      )
      if (created) {
        setOpen(current.space.id, true)
        if (current.folder) setOpen(current.folder.id, true)
        goToList(created)
      } else return
    }
  } else if (current.kind === 'space' && current.space) {
    if (!(await workspace.saveSpace(current.space, details))) return
  } else if (current.kind === 'folder' && current.folder) {
    if (
      !(await workspace.saveFolder(current.folder, {
        name: details.name,
        icon: details.icon,
        color: details.color,
        slug: details.slug,
      }))
    )
      return
  } else if (current.kind === 'list' && current.list) {
    if (!(await workspace.saveList(current.list, details))) return
  }
  dialog.value = null
}

async function submitMove(destination: MoveDestination) {
  if (dialog.value?.type !== 'move') return
  const moved = await workspace.moveList(dialog.value.list, destination)
  if (!moved) return
  setOpen(destination.spaceId, true)
  if (destination.folderId) setOpen(destination.folderId, true)
  dialog.value = null
}

async function submitFolderMove() {
  if (dialog.value?.type !== 'move-folder' || !folderDestination.value) return
  if (await workspace.moveFolder(dialog.value.folder, folderDestination.value)) {
    setOpen(folderDestination.value, true)
    dialog.value = null
  }
}

async function confirmArchive() {
  const current = dialog.value
  if (current?.type !== 'archive') return
  const wasCurrent = current.kind === 'list' && current.id === currentListId.value
  if (!(await workspace.archive(current.kind, { id: current.id }))) return
  dialog.value = null
  if (wasCurrent) void router.push({ path: '/listes' })
}

const archiveNoun = (kind: HierarchyKind) =>
  ({ space: 'cet espace', folder: 'ce dossier', list: 'cette liste' })[kind]
const archiveDescription = (kind: HierarchyKind) =>
  kind === 'list'
    ? 'Rien n’est supprimé : les données restent conservées.'
    : 'Les éléments descendants restent actifs, mais leur contenu sera masqué de l’arborescence normale. La recherche permet de le retrouver ; restaurer le conteneur rétablit sa visibilité.'

function onTreeKeydown(event: KeyboardEvent) {
  const keys = ['ArrowDown', 'ArrowUp', 'ArrowRight', 'ArrowLeft', 'Home', 'End']
  if (!keys.includes(event.key)) return
  const target = event.target as HTMLElement
  if (target.getAttribute('role') !== 'treeitem') return
  const items = [
    ...(event.currentTarget as HTMLElement).querySelectorAll<HTMLElement>('[role="treeitem"]'),
  ]
  const index = items.indexOf(target)
  const nodeId = target.dataset.node
  if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
    if (target.getAttribute('aria-expanded') === null) {
      // A leaf has nothing to open: "left" climbs back to its parent, as in a file tree.
      if (event.key === 'ArrowLeft' && target.dataset.parent) {
        event.preventDefault()
        items.find((item) => item.dataset.node === target.dataset.parent)?.focus()
      }
      return
    }
    if (!nodeId) return
    event.preventDefault()
    const open = event.key === 'ArrowRight'
    if (isOpen(nodeId) !== open) setOpen(nodeId, open)
    else if (!open && target.dataset.parent)
      items.find((item) => item.dataset.node === target.dataset.parent)?.focus()
    else if (open) items[index + 1]?.focus()
    return
  }
  const next =
    event.key === 'Home'
      ? 0
      : event.key === 'End'
        ? items.length - 1
        : (index + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length
  event.preventDefault()
  items[next]?.focus()
}
</script>

<template>
  <nav class="workspace-tree" aria-label="Espaces et listes" @keydown="onTreeKeydown">
    <div class="flex items-center justify-between px-3 pb-2">
      <p class="ds-overline text-fg-tertiary">Espaces</p>
      <button
        v-if="isAdmin"
        type="button"
        aria-label="Nouvel espace"
        class="grid size-6 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
        @click="openCreate('space')"
      >
        <Plus class="size-4" aria-hidden="true" />
      </button>
    </div>
    <p v-if="notice" role="status" class="ds-caption px-3 pb-2 text-fg-tertiary">{{ notice }}</p>

    <div
      v-if="!loaded"
      role="status"
      aria-label="Chargement de l’arborescence"
      class="space-y-2 px-3"
    >
      <Skeleton
        v-for="width in ['w-3/4', 'w-1/2', 'w-2/3', 'w-1/2']"
        :key="width"
        :class="['h-4', width]"
      />
    </div>
    <div
      v-else
      ref="treeEl"
      role="tree"
      aria-label="Espaces, dossiers et listes"
      @dragover="markOver"
      @dragleave="leaveTree"
      @dragend="endDrag"
      @drop="endDrag"
    >
      <p
        v-if="!isAdmin && !tree.length"
        class="ds-caption px-3 py-1 text-fg-tertiary"
        data-testid="member-nothing-shared"
      >
        Rien ne vous a encore été partagé. Un administrateur peut vous ouvrir un espace, une liste
        ou un élément.
      </p>
      <section v-for="node in tree" :key="node.id" class="mb-1">
        <div class="tree-line group">
          <ItemContextMenu
            :label="`Actions de l’espace ${node.name}`"
            :entries="node.space ? spaceMenu(node) : []"
            @select="onSpaceMenu(node, $event)"
          >
            <button
              type="button"
              role="treeitem"
              :draggable="isAdmin"
              aria-level="1"
              :aria-expanded="isOpen(node.id)"
              :data-node="node.id"
              data-tree-kind="space"
              class="workspace-tree-row min-w-0 flex-1"
              @dragstart="startDrag($event, { kind: 'space', id: node.id })"
              @dragover="allowDrop"
              @drop="dropOnSpace($event, node)"
              @click="toggle(node.id)"
            >
              <component
                :is="isOpen(node.id) ? ChevronDown : ChevronRight"
                class="size-4 shrink-0"
              />
              <component
                :is="hierarchyIcon('space', node.space?.icon)"
                class="size-4 shrink-0"
                :style="{ color: hierarchyColor(node.space?.color) }"
              />
              <span class="truncate" :title="node.name">{{ node.name }}</span>
            </button>
          </ItemContextMenu>
          <CountBadge
            v-if="node.space"
            :count="listCount(node)"
            :aria-label="`${listCount(node)} liste(s)`"
            class="tree-count"
          />
          <div v-if="node.space && isAdmin" class="tree-actions">
            <ActionMenu
              :label="`Ajouter dans ${node.name}`"
              :items="spaceAddMenu"
              :trigger="Plus"
              @select="onSpaceAdd(node, $event)"
            />
            <ItemActionsMenu
              :label="`Actions de l’espace ${node.name}`"
              :entries="spaceMenu(node)"
              @select="onSpaceMenu(node, $event)"
            />
          </div>
        </div>
        <Collapse>
          <div v-if="isOpen(node.id)" role="group" class="tree-children">
            <div v-for="entry in node.folders" :key="entry.folder.id">
              <div class="tree-line group">
                <ItemContextMenu
                  :label="`Actions du dossier ${entry.folder.name}`"
                  :entries="folderMenu(entry.folder)"
                  @select="onFolderMenu(node, entry, $event)"
                >
                  <button
                    type="button"
                    role="treeitem"
                    :draggable="isAdmin"
                    aria-level="2"
                    :aria-expanded="isOpen(entry.folder.id)"
                    :data-node="entry.folder.id"
                    data-tree-kind="folder"
                    :data-parent="node.id"
                    class="workspace-tree-row min-w-0 flex-1"
                    @dragstart="startDrag($event, { kind: 'folder', id: entry.folder.id })"
                    @dragover="allowDrop"
                    @drop="dropOnFolder($event, entry.folder)"
                    @click="toggle(entry.folder.id)"
                  >
                    <component
                      :is="isOpen(entry.folder.id) ? ChevronDown : ChevronRight"
                      class="size-4 shrink-0"
                    />
                    <component
                      :is="hierarchyIcon('folder', entry.folder.icon)"
                      class="size-4 shrink-0"
                      :style="{ color: hierarchyColor(entry.folder.color) }"
                    />
                    <span class="truncate" :title="entry.folder.name">{{ entry.folder.name }}</span>
                  </button>
                </ItemContextMenu>
                <CountBadge
                  :count="entry.lists.length"
                  :aria-label="`${entry.lists.length} liste(s)`"
                  class="tree-count"
                />
                <div v-if="isAdmin" class="tree-actions">
                  <button
                    type="button"
                    :aria-label="`Nouvelle liste dans ${entry.folder.name}`"
                    class="grid size-6 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
                    @click="openCreate('list', node.space!, entry.folder)"
                  >
                    <Plus class="size-4" aria-hidden="true" />
                  </button>
                  <ItemActionsMenu
                    :label="`Actions du dossier ${entry.folder.name}`"
                    :entries="folderMenu(entry.folder)"
                    @select="onFolderMenu(node, entry, $event)"
                  />
                </div>
              </div>
              <Collapse>
                <div v-if="isOpen(entry.folder.id)" role="group" class="tree-children">
                  <div v-for="list in entry.lists" :key="list.id" class="tree-line group">
                    <ItemContextMenu
                      :label="`Actions de la liste ${list.name}`"
                      :entries="listMenu(list)"
                      @select="onListMenu(list, $event)"
                    >
                      <button
                        type="button"
                        role="treeitem"
                        :draggable="isAdmin"
                        aria-level="3"
                        data-tree-kind="list"
                        :data-parent="entry.folder.id"
                        :aria-current="currentListId === list.id ? 'page' : undefined"
                        :class="[
                          'workspace-tree-row min-w-0 flex-1',
                          currentListId === list.id ? 'workspace-tree-active' : '',
                        ]"
                        @dragstart="startDrag($event, { kind: 'list', id: list.id })"
                        @dragover="allowDrop"
                        @drop="dropOnList($event, list)"
                        @click="goToList(list)"
                      >
                        <component
                          :is="hierarchyIcon('list', list.icon)"
                          class="size-4 shrink-0"
                          :style="{ color: hierarchyColor(list.color) }"
                        />
                        <span class="min-w-0 flex-1 truncate" :title="list.name">{{
                          list.name
                        }}</span>
                      </button>
                    </ItemContextMenu>
                    <div class="tree-actions">
                      <button
                        type="button"
                        class="grid size-6 place-items-center rounded-md text-ic-secondary hover:text-fg-brand focus-visible:shadow-focus focus-visible:outline-none"
                        :aria-label="
                          isFavorite(listPath(list))
                            ? `Retirer ${list.name} des favoris`
                            : `Ajouter ${list.name} aux favoris`
                        "
                        @click="toggleFavorite(listPath(list))"
                      >
                        <Star
                          class="size-3.5"
                          :fill="isFavorite(listPath(list)) ? 'currentColor' : 'none'"
                        />
                      </button>
                      <ItemActionsMenu
                        :label="`Actions de la liste ${list.name}`"
                        :entries="listMenu(list)"
                        @select="onListMenu(list, $event)"
                      />
                    </div>
                  </div>
                  <p v-if="!entry.lists.length" class="ds-caption px-2 py-1 text-fg-tertiary">
                    Dossier vide
                  </p>
                </div>
              </Collapse>
            </div>
            <div v-for="list in node.lists" :key="list.id" class="tree-line group">
              <ItemContextMenu
                :label="`Actions de la liste ${list.name}`"
                :entries="listMenu(list)"
                @select="onListMenu(list, $event)"
              >
                <button
                  type="button"
                  role="treeitem"
                  :draggable="isAdmin"
                  aria-level="2"
                  data-tree-kind="list"
                  :data-parent="node.id"
                  :aria-current="currentListId === list.id ? 'page' : undefined"
                  :class="[
                    'workspace-tree-row min-w-0 flex-1',
                    currentListId === list.id ? 'workspace-tree-active' : '',
                  ]"
                  @dragstart="startDrag($event, { kind: 'list', id: list.id })"
                  @dragover="allowDrop"
                  @drop="dropOnList($event, list)"
                  @click="goToList(list)"
                >
                  <component
                    :is="hierarchyIcon('list', list.icon)"
                    class="size-4 shrink-0"
                    :style="{ color: hierarchyColor(list.color) }"
                  />
                  <span class="min-w-0 flex-1 truncate" :title="list.name">{{ list.name }}</span>
                </button>
              </ItemContextMenu>
              <div class="tree-actions">
                <button
                  type="button"
                  class="grid size-6 place-items-center rounded-md text-ic-secondary hover:text-fg-brand focus-visible:shadow-focus focus-visible:outline-none"
                  :aria-label="
                    isFavorite(listPath(list))
                      ? `Retirer ${list.name} des favoris`
                      : `Ajouter ${list.name} aux favoris`
                  "
                  @click="toggleFavorite(listPath(list))"
                >
                  <Star
                    class="size-3.5"
                    :fill="isFavorite(listPath(list)) ? 'currentColor' : 'none'"
                  />
                </button>
                <ItemActionsMenu
                  :label="`Actions de la liste ${list.name}`"
                  :entries="listMenu(list)"
                  @select="onListMenu(list, $event)"
                />
              </div>
            </div>
            <p
              v-if="node.space && !node.folders.length && !node.lists.length"
              class="ds-caption px-2 py-1 text-fg-tertiary"
            >
              Espace vide
            </p>
          </div>
        </Collapse>
      </section>
    </div>

    <template v-if="favoriteLists.length || recentLists.length">
      <p v-if="favoriteLists.length" class="ds-overline px-2 pb-1 pt-4 text-fg-tertiary">Favoris</p>
      <button
        v-for="list in favoriteLists"
        :key="`favorite-${list.id}`"
        type="button"
        class="workspace-tree-row w-full"
        @click="goToList(list)"
      >
        <Star class="size-4" />{{ list.name }}
      </button>
      <p v-if="recentLists.length" class="ds-overline px-2 pb-1 pt-4 text-fg-tertiary">Récents</p>
      <button
        v-for="list in recentLists"
        :key="`recent-${list.id}`"
        type="button"
        class="workspace-tree-row w-full"
        @click="goToList(list)"
      >
        {{ list.name }}
      </button>
    </template>

    <HierarchyDialog
      v-if="dialog?.type === 'form'"
      :open="true"
      :mode="dialog.mode"
      :kind="dialog.kind"
      :initial="dialog.initial ?? {}"
      :context="dialog.context ?? ''"
      :taken-slugs="dialogAddress.taken"
      :address-prefix="dialogAddress.prefix"
      :busy="busy"
      @close="dialog = null"
      @submit="submitForm"
    />
    <MoveListDialog
      :open="dialog?.type === 'move'"
      :list="dialog?.type === 'move' ? dialog.list : null"
      :destinations="destinations"
      :busy="busy"
      @close="dialog = null"
      @move="submitMove"
    />
    <Modal
      :open="dialog?.type === 'move-folder'"
      :title="`Déplacer ${dialog?.type === 'move-folder' ? dialog.folder.name : 'le dossier'}`"
      description="Choisissez l’espace de destination."
      @close="dialog = null"
    >
      <form class="space-y-4" @submit.prevent="submitFolderMove">
        <div role="radiogroup" aria-label="Espace de destination" class="grid gap-1.5">
          <label
            v-for="space in tree.filter((node) => node.space)"
            :key="space.id"
            class="flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm has-[:checked]:border-primary has-[:checked]:bg-accent"
          >
            <input
              v-model="folderDestination"
              type="radio"
              name="folder-destination"
              :value="space.id"
              :disabled="
                busy || (dialog?.type === 'move-folder' && space.id === dialog.folder.spaceId)
              "
            />
            <span>{{ space.name }}</span>
            <span v-if="dialog?.type === 'move-folder' && space.id === dialog.folder.spaceId"
              >Actuel</span
            >
          </label>
        </div>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="dialog = null">Annuler</Button>
          <Button
            type="submit"
            :disabled="
              busy ||
              !folderDestination ||
              (dialog?.type === 'move-folder' && folderDestination === dialog.folder.spaceId)
            "
          >
            {{ busy ? 'Déplacement…' : 'Déplacer' }}
          </Button>
        </div>
      </form>
    </Modal>
    <Modal
      :open="dialog?.type === 'archive'"
      :title="dialog?.type === 'archive' ? `Archiver ${archiveNoun(dialog.kind)}` : ''"
      @close="dialog = null"
    >
      <div v-if="dialog?.type === 'archive'" class="space-y-4">
        <p class="text-sm">« {{ dialog.name }} » disparaîtra de l’arborescence.</p>
        <p class="text-sm text-muted-foreground">{{ archiveDescription(dialog.kind) }}</p>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="dialog = null">Annuler</Button>
          <Button variant="danger" :disabled="busy" @click="confirmArchive">Archiver</Button>
        </div>
      </div>
    </Modal>
    <p class="sr-only" role="status" data-testid="tree-drop-announcement">
      {{ dropAnnouncement }}
    </p>
  </nav>
</template>
