import type { LocationQueryRaw, RouteLocationRaw } from 'vue-router'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'
import { builtinViewId, standardViewId, type ViewKind } from '@/lib/listViews'
import { findBySegment, segmentOf } from '@/lib/slug'
import { buildWorkspaceTree } from '@/lib/workspace'

/**
 * Adresses lisibles d'une liste : `/espaces/<espace>/<dossier>/<liste>` (ou
 * `/espaces/<espace>/<liste>` pour une liste rangée directement dans l'espace). Chaque segment
 * est le slug du niveau, à défaut son identifiant. L'élément ouvert garde `?item=`, avec son
 * numéro public `TASK-12` ; la vue garde `?view=`, raccourcie pour les vues standard.
 */
export const LIST_ROUTE_NAME = 'liste'
export const LEGACY_LIST_PATH = '/listes'

export type Hierarchy = {
  spaces: OrganizationSpace[]
  folders: OrganizationFolder[]
  lists: OrganizationList[]
}

const isActive = (value: { archivedAt?: string }) => !value.archivedAt

/** Segments de l'adresse d'une liste, ou `null` si elle n'est rangée dans aucun espace actif. */
export function listSegments(hierarchy: Hierarchy, listId: string): string[] | null {
  const list = hierarchy.lists.find((entry) => entry.id === listId)
  if (!list?.spaceId) return null
  const space = hierarchy.spaces.find((entry) => entry.id === list.spaceId && isActive(entry))
  if (!space) return null
  const folder = list.folderId
    ? hierarchy.folders.find(
        (entry) => entry.id === list.folderId && entry.spaceId === space.id && isActive(entry),
      )
    : undefined
  return folder
    ? [segmentOf(space), segmentOf(folder), segmentOf(list)]
    : [segmentOf(space), segmentOf(list)]
}

/** Liste désignée par les segments d'une adresse ; chaîne vide si aucune ne correspond. */
export function resolveListSegments(hierarchy: Hierarchy, segments: string[]): string {
  const [spaceSegment, ...rest] = segments
  if (!spaceSegment || rest.length > 2) return ''
  const space = findBySegment(hierarchy.spaces.filter(isActive), spaceSegment)
  if (!space) return ''
  const folders = hierarchy.folders.filter(
    (folder) => folder.spaceId === space.id && isActive(folder),
  )
  const folderIds = new Set(folders.map((folder) => folder.id))
  const lists = hierarchy.lists.filter((list) => list.spaceId === space.id && isActive(list))

  if (rest.length === 0) {
    // L'adresse d'un espace ouvre sa première liste, dans l'ordre de la barre latérale.
    const node = buildWorkspaceTree(hierarchy.spaces, hierarchy.folders, hierarchy.lists).find(
      (entry) => entry.id === space.id,
    )
    return (node?.lists[0] ?? node?.folders.flatMap((entry) => entry.lists)[0])?.id ?? ''
  }
  if (rest.length === 1) {
    const direct = lists.filter((list) => !list.folderId || !folderIds.has(list.folderId))
    return findBySegment(direct, rest[0]!)?.id ?? ''
  }
  const folder = findBySegment(folders, rest[0]!)
  if (!folder) return ''
  return (
    findBySegment(
      lists.filter((list) => list.folderId === folder.id),
      rest[1]!,
    )?.id ?? ''
  )
}

const STANDARD_KINDS: ViewKind[] = ['list', 'board', 'table']

/**
 * Paramètre `view` de l'adresse : `board` plutôt que `house:install:<liste>:board` (vue standard)
 * ou `builtin:board:<liste>` (vue intégrée, quand les vues standard manquent).
 */
export function viewParam(viewId: string, listId: string): string {
  const kind = STANDARD_KINDS.find(
    (entry) => standardViewId(entry, listId) === viewId || builtinViewId(entry, listId) === viewId,
  )
  return kind ?? viewId
}

/** Identifiant de vue désigné par le paramètre `view` de l'adresse. */
export function viewIdFromParam(param: string, listId: string): string {
  return listId && (STANDARD_KINDS as string[]).includes(param)
    ? standardViewId(param as ViewKind, listId)
    : param
}

/** Paramètre `item` de l'adresse : le numéro public `TASK-12`, à défaut l'identifiant. */
export const itemParam = (item: { id: string; publicId?: string }) => item.publicId || item.id

/** Un paramètre `item` désigne un élément par son numéro public ou son identifiant. */
export const matchesItemParam = (item: { id: string; publicId?: string }, param: string) =>
  Boolean(param) &&
  (item.id === param ||
    (Boolean(item.publicId) && item.publicId!.toUpperCase() === param.toUpperCase()))

/**
 * Adresse d'une liste avec ses paramètres (`item`, `view`, …). Sans espace connu, l'adresse
 * historique `/listes?listId=` reste utilisée.
 */
export function listLocation(
  hierarchy: Hierarchy,
  listId: string,
  query: LocationQueryRaw = {},
): RouteLocationRaw {
  const rest: LocationQueryRaw = {}
  for (const [key, value] of Object.entries(query)) {
    if (key === 'listId' || value === undefined || value === null || value === '') continue
    rest[key] = key === 'view' && typeof value === 'string' ? viewParam(value, listId) : value
  }
  const segments = listSegments(hierarchy, listId)
  return segments
    ? { name: LIST_ROUTE_NAME, params: { segments }, query: rest }
    : { path: LEGACY_LIST_PATH, query: { listId, ...rest } }
}

/** Liste désignée par une route : segments lisibles, sinon `?listId=` (adresse historique). */
export function routeListId(
  hierarchy: Hierarchy,
  route: { name?: unknown; params: Record<string, unknown>; query: Record<string, unknown> },
): string {
  if (route.name === LIST_ROUTE_NAME) {
    const raw = route.params.segments
    const segments = (Array.isArray(raw) ? raw : [raw]).filter(
      (segment): segment is string => typeof segment === 'string' && segment !== '',
    )
    return resolveListSegments(hierarchy, segments)
  }
  const listId = route.query.listId
  return typeof listId === 'string' ? listId : ''
}

/**
 * Target of a former `/hs/…` address. A bare number (`/hs/12`, from a GitHub autolink) always
 * meant the `HS` prefix, whatever the default prefix of the instance is now.
 */
export function legacyItemPath(value: string): string {
  const id = value.trim()
  return `/items/${encodeURIComponent(/^\d+$/.test(id) ? `HS-${id}` : id)}`
}
