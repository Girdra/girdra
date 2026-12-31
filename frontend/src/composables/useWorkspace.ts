import { computed, ref } from 'vue'
import {
  api,
  ApiError,
  type FolderDetails,
  type ListDetails,
  type OrganizationFolder,
  type OrganizationList,
  type OrganizationSpace,
  type SpaceDetails,
} from '@/lib/api'
import { buildWorkspaceTree, nextOrder, reorder, type MoveDestination } from '@/lib/workspace'

export const WORKSPACE_CHANGED = 'girdra:workspace-changed'
const COMMANDS_CHANGED = 'girdra:productivity-commands-changed'

const spaces = ref<OrganizationSpace[]>([])
const folders = ref<OrganizationFolder[]>([])
const lists = ref<OrganizationList[]>([])
const loaded = ref(false)
const busy = ref(false)
const notice = ref('')

const upsert = <T extends { id: string }>(items: T[], value: T) =>
  items.some((item) => item.id === value.id)
    ? items.map((item) => (item.id === value.id ? value : item))
    : [...items, value]
const isActive = <T extends { archivedAt?: string }>(item: T) => !item.archivedAt

let inflight: Promise<void> | null = null

/**
 * Loads spaces, folders and lists independently: a failing part keeps its previous
 * value, so the command palette still gets the lists when the hierarchy is unavailable.
 * Concurrent calls share one request.
 */
function load(): Promise<void> {
  inflight ??= (async () => {
    // `attempt` turns a synchronous throw into a rejection so allSettled can absorb it.
    const attempt = async <T>(call: () => Promise<T>) => call()
    const [loadedSpaces, loadedFolders, loadedLists] = await Promise.allSettled([
      // Keep archived ancestors in memory so their active descendants can be
      // hidden from normal navigation without being mistaken for orphans.
      attempt(() => api.listOrganizationSpaces('all')),
      attempt(() => api.listOrganizationFolders('all')),
      attempt(() => api.listOrganizationLists()),
    ])
    let failed = false
    if (loadedSpaces.status === 'fulfilled' && Array.isArray(loadedSpaces.value))
      spaces.value = loadedSpaces.value
    else failed = true
    if (loadedFolders.status === 'fulfilled' && Array.isArray(loadedFolders.value))
      folders.value = loadedFolders.value
    else failed = true
    if (loadedLists.status === 'fulfilled' && Array.isArray(loadedLists.value))
      lists.value = loadedLists.value.filter((list) => !list.archivedAt)
    else failed = true
    loaded.value = true
    if (failed) notice.value = 'Impossible de charger l’arborescence.'
  })().finally(() => {
    inflight = null
  })
  return inflight
}

function announce() {
  window.dispatchEvent(new Event(WORKSPACE_CHANGED))
}

/** Runs a write; a version conflict reloads the tree instead of overwriting it. */
async function run<T>(action: () => Promise<T>, failure: string): Promise<T | undefined> {
  busy.value = true
  notice.value = ''
  try {
    const result = await action()
    announce()
    return result
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      await load()
      notice.value = 'Ces éléments ont été modifiés ailleurs. L’arborescence a été rechargée.'
    } else notice.value = failure
    return undefined
  } finally {
    busy.value = false
  }
}

const tree = computed(() => buildWorkspaceTree(spaces.value, folders.value, lists.value))

if (typeof window !== 'undefined') {
  window.addEventListener(COMMANDS_CHANGED, () => {
    load().catch(() => {
      notice.value = 'Impossible de charger l’arborescence.'
    })
  })
}

type Ranked = { id: string; order?: number; name: string }

function siblingsOf(kind: 'space' | 'folder' | 'list', entity: { id: string }): Ranked[] {
  if (kind === 'space') return spaces.value.filter((space) => !space.archivedAt)
  if (kind === 'folder') {
    const folder = folders.value.find((item) => item.id === entity.id)
    return folder
      ? folders.value.filter((item) => !item.archivedAt && item.spaceId === folder.spaceId)
      : []
  }
  const list = lists.value.find((item) => item.id === entity.id)
  return list
    ? lists.value.filter(
        (item) =>
          !item.archivedAt &&
          (item.spaceId ?? '') === (list.spaceId ?? '') &&
          (item.folderId ?? '') === (list.folderId ?? ''),
      )
    : []
}

export function useWorkspace() {
  const createSpace = (details: SpaceDetails) =>
    run(async () => {
      const created = await api.createOrganizationSpace({
        ...details,
        order: nextOrder(spaces.value.filter(isActive)),
      })
      spaces.value = upsert(spaces.value, created)
      return created
    }, 'Impossible de créer cet espace.')

  const createFolder = (spaceId: string, details: FolderDetails) =>
    run(async () => {
      const created = await api.createOrganizationFolder({
        ...details,
        spaceId,
        order: nextOrder(
          folders.value.filter((folder) => isActive(folder) && folder.spaceId === spaceId),
        ),
      })
      folders.value = upsert(folders.value, created)
      return created
    }, 'Impossible de créer ce dossier.')

  const createList = (place: { spaceId: string; folderId?: string }, details: ListDetails) =>
    run(async () => {
      const created = await api.createOrganizationList({
        ...details,
        spaceId: place.spaceId,
        ...(place.folderId ? { folderId: place.folderId } : {}),
        order: nextOrder(
          lists.value.filter(
            (list) =>
              list.spaceId === place.spaceId && (list.folderId ?? '') === (place.folderId ?? ''),
          ),
        ),
      })
      lists.value = upsert(lists.value, created)
      return created
    }, 'Impossible de créer cette liste.')

  const saveSpace = (space: OrganizationSpace, details: SpaceDetails) =>
    run(async () => {
      const saved = await api.saveOrganizationSpace(space, details)
      spaces.value = upsert(spaces.value, saved)
      return saved
    }, 'Impossible de modifier cet espace.')

  const saveFolder = (folder: OrganizationFolder, details: FolderDetails) =>
    run(async () => {
      const saved = await api.saveOrganizationFolder(folder, details)
      folders.value = upsert(folders.value, saved)
      return saved
    }, 'Impossible de modifier ce dossier.')

  const saveList = (list: OrganizationList, details: ListDetails) =>
    run(async () => {
      const saved = await api.saveOrganizationList(list, details)
      lists.value = upsert(lists.value, saved)
      return saved
    }, 'Impossible de modifier cette liste.')

  /** Moves a node up or down among its siblings; ranks are renumbered 1..n. */
  const shift = (kind: 'space' | 'folder' | 'list', entity: { id: string }, direction: -1 | 1) =>
    run(async () => {
      const changes = reorder(siblingsOf(kind, entity), entity.id, direction)
      const byId = new Map(changes.map((change) => [change.id, change]))
      const originals =
        kind === 'space' ? spaces.value : kind === 'folder' ? folders.value : lists.value
      const targets = changes.flatMap((change) => {
        const original = originals.find((item) => item.id === change.id)
        return original ? [{ id: original.id, version: original.version, order: change.order }] : []
      })
      if (kind === 'space')
        spaces.value = spaces.value.map((space) => {
          const change = byId.get(space.id)
          return change ? { ...space, order: change.order } : space
        })
      else if (kind === 'folder')
        folders.value = folders.value.map((folder) => {
          const change = byId.get(folder.id)
          return change ? { ...folder, order: change.order } : folder
        })
      else
        lists.value = lists.value.map((list) => {
          const change = byId.get(list.id)
          return change ? { ...list, order: change.order } : list
        })

      try {
        const saved = await api.reorderOrganizationHierarchy(kind, targets)
        const savedById = new Map(saved.map((target) => [target.id, target]))
        if (kind === 'space')
          spaces.value = spaces.value.map((space) => {
            const update = savedById.get(space.id)
            return update ? { ...space, order: update.order, version: update.version } : space
          })
        else if (kind === 'folder')
          folders.value = folders.value.map((folder) => {
            const update = savedById.get(folder.id)
            return update ? { ...folder, order: update.order, version: update.version } : folder
          })
        else
          lists.value = lists.value.map((list) => {
            const update = savedById.get(list.id)
            return update ? { ...list, order: update.order, version: update.version } : list
          })
      } catch (cause) {
        await load()
        throw cause
      }
    }, 'Impossible de réordonner ces éléments.')

  const moveList = (list: OrganizationList, destination: MoveDestination) =>
    run(async () => {
      const moved = await api.moveOrganizationList(list, {
        spaceId: destination.spaceId,
        ...(destination.folderId ? { folderId: destination.folderId } : {}),
        order: nextOrder(
          lists.value.filter(
            (item) =>
              item.spaceId === destination.spaceId &&
              (item.folderId ?? '') === destination.folderId,
          ),
        ),
      })
      lists.value = upsert(lists.value, moved)
      return moved
    }, 'Impossible de déplacer cette liste.')

  const moveFolder = (folder: OrganizationFolder, spaceId: string) =>
    run(async () => {
      const moved = await api.moveOrganizationFolder(folder, {
        spaceId,
        order: nextOrder(folders.value.filter((item) => item.spaceId === spaceId)),
      })
      await load()
      return moved
    }, 'Impossible de déplacer ce dossier.')

  const archive = (kind: 'space' | 'folder' | 'list', entity: { id: string }) =>
    run(async () => {
      if (kind === 'space') {
        const space = spaces.value.find((item) => item.id === entity.id)
        if (space) spaces.value = upsert(spaces.value, await api.archiveOrganizationSpace(space))
      } else if (kind === 'folder') {
        const folder = folders.value.find((item) => item.id === entity.id)
        if (folder)
          folders.value = upsert(folders.value, await api.archiveOrganizationFolder(folder))
      } else {
        const list = lists.value.find((item) => item.id === entity.id)
        if (list) await api.archiveOrganizationList(list)
        lists.value = lists.value.filter((item) => item.id !== entity.id)
      }
      return true
    }, 'Impossible d’archiver cet élément.')

  /** Whether the node has a neighbour to swap with, to enable "Monter" / "Descendre". */
  const canShift = (kind: 'space' | 'folder' | 'list', entity: { id: string }, direction: -1 | 1) =>
    reorder(siblingsOf(kind, entity), entity.id, direction).length > 0

  return {
    spaces,
    folders,
    lists,
    tree,
    loaded,
    busy,
    notice,
    load,
    createSpace,
    createFolder,
    createList,
    saveSpace,
    saveFolder,
    saveList,
    shift,
    canShift,
    moveList,
    moveFolder,
    archive,
  }
}
