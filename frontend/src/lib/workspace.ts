import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

export type FolderNode = { folder: OrganizationFolder; lists: OrganizationList[] }
export type SpaceNode = {
  /** `null` for the synthetic group of lists that no space holds yet. */
  space: OrganizationSpace | null
  id: string
  name: string
  folders: FolderNode[]
  lists: OrganizationList[]
}
export type Crumb = { kind: 'space' | 'folder' | 'list'; id: string; label: string }
export type MoveDestination = { key: string; label: string; spaceId: string; folderId: string }

export const ORPHAN_SPACE_ID = 'space:orphans'

const byOrder = <T extends { order?: number; name: string }>(a: T, b: T) =>
  (a.order ?? 0) - (b.order ?? 0) || compareText(a.name, b.name)

const isActive = (value: { archivedAt?: string }) => !value.archivedAt

/**
 * Builds the navigation tree from persisted spaces, folders and lists. Nothing is
 * inferred from a list's business domain: a list that no active space holds goes
 * to a last group so that it never disappears from the navigation.
 */
export function buildWorkspaceTree(
  spaces: OrganizationSpace[],
  folders: OrganizationFolder[],
  lists: OrganizationList[],
): SpaceNode[] {
  const activeSpaces = spaces.filter(isActive).sort(byOrder)
  const activeFolders = folders.filter(isActive)
  const activeLists = lists.filter(isActive).sort(byOrder)
  const spaceIds = new Set(activeSpaces.map((space) => space.id))
  const allFolderIds = new Set(folders.map((folder) => folder.id))

  const nodes: SpaceNode[] = activeSpaces.map((space) => {
    const spaceFolders = activeFolders.filter((folder) => folder.spaceId === space.id).sort(byOrder)
    return {
      space,
      id: space.id,
      name: space.name,
      folders: spaceFolders.map((folder) => ({
        folder,
        lists: activeLists.filter(
          (list) => list.spaceId === space.id && list.folderId === folder.id,
        ),
      })),
      lists: activeLists.filter(
        (list) => list.spaceId === space.id && (!list.folderId || !allFolderIds.has(list.folderId)),
      ),
    }
  })

  // Lists under archived spaces are intentionally hidden rather than treated as
  // legacy orphans. Lists whose parent was deleted or never assigned stay visible.
  const archivedSpaceIds = new Set(
    spaces.filter((space) => !isActive(space)).map((space) => space.id),
  )
  const orphans = activeLists.filter(
    (list) =>
      (!list.spaceId || (!spaceIds.has(list.spaceId) && !archivedSpaceIds.has(list.spaceId))) &&
      (!list.folderId || !allFolderIds.has(list.folderId)),
  )
  if (orphans.length)
    nodes.push({
      space: null,
      id: ORPHAN_SPACE_ID,
      name: t('hierarchy.otherLists'),
      folders: [],
      lists: orphans,
    })
  return nodes
}

export function breadcrumbForList(tree: SpaceNode[], listId: string): Crumb[] {
  for (const node of tree) {
    const rootList = node.lists.find((list) => list.id === listId)
    if (rootList) return [...spaceCrumb(node), { kind: 'list', id: listId, label: rootList.name }]
    for (const entry of node.folders) {
      const list = entry.lists.find((candidate) => candidate.id === listId)
      if (list)
        return [
          ...spaceCrumb(node),
          { kind: 'folder', id: entry.folder.id, label: entry.folder.name },
          { kind: 'list', id: listId, label: list.name },
        ]
    }
  }
  return []
}

const spaceCrumb = (node: SpaceNode): Crumb[] =>
  node.space ? [{ kind: 'space', id: node.space.id, label: node.name }] : []

/** Ids of the nodes to open so that a list is visible in the tree. */
export function ancestorsOfList(tree: SpaceNode[], listId: string): string[] {
  return breadcrumbForList(tree, listId)
    .filter((crumb) => crumb.kind !== 'list')
    .map((crumb) => crumb.id)
}

/**
 * Swaps an item with its neighbour and renumbers the siblings 1..n, so a move
 * up or down is the keyboard alternative to dragging. Returns the changed ranks.
 */
export function reorder<T extends { id: string; order?: number; name: string }>(
  siblings: T[],
  id: string,
  direction: -1 | 1,
): Array<{ id: string; order: number }> {
  const ordered = [...siblings].sort(byOrder)
  const index = ordered.findIndex((item) => item.id === id)
  const target = index + direction
  if (index < 0 || target < 0 || target >= ordered.length) return []
  const [moved] = ordered.splice(index, 1)
  ordered.splice(target, 0, moved!)
  return ordered
    .map((item, position) => ({ id: item.id, order: position + 1, before: item.order ?? 0 }))
    .filter((item) => item.order !== item.before)
    .map(({ id: itemId, order }) => ({ id: itemId, order }))
}

export function moveDestinations(tree: SpaceNode[]): MoveDestination[] {
  return tree.flatMap((node) =>
    node.space
      ? [
          { key: node.id, label: node.name, spaceId: node.id, folderId: '' },
          ...node.folders.map(({ folder }) => ({
            key: folder.id,
            label: `${node.name} / ${folder.name}`,
            spaceId: node.id,
            folderId: folder.id,
          })),
        ]
      : [],
  )
}

/** Rank after the last sibling, so a new or moved node lands at the end. */
export const nextOrder = (siblings: Array<{ order?: number }>) =>
  siblings.reduce((max, item) => Math.max(max, item.order ?? 0), 0) + 1

export type PageCrumb = { label: string; to?: string }
export type PageHeading = { title: string; crumbs: PageCrumb[] }

/**
 * Titles of the pages absent from the main navigation. Without them, the breadcrumb and the browser
 * tab fell back to the generic title “Girdra”.
 */
export const SECONDARY_PAGE_TITLES: Record<string, string> = {
  '/archive': t('nav.archive.title'),
  '/apps/calendar': t('apps.calendar.title'),
  '/apps/github/log': t('nav.githubLog.title'),
  '/settings/account': t('profile.account'),
  '/settings/automations': t('automation.title'),
  '/settings/connectors': t('settings.connectors.title'),
  '/settings/types': t('settings.itemTypes.title'),
  '/settings/members': t('members.title'),
  '/settings/applications': t('links.applications'),
  '/settings/templates': t('settings.itemTemplates.title'),
}

/** Parent page shown in the breadcrumb of the sub-pages. */
const PARENT_PAGES: Array<{ prefix: string; path: string }> = [
  { prefix: '/settings/', path: '/settings' },
  { prefix: '/apps/', path: '/apps' },
]

/**
 * Title and breadcrumb of the page header. A list shows its place in the hierarchy (Space / Folder)
 * above its own name; any other page shows its known title, never a generic fallback that hides
 * where the user is. The current title is rendered by the `h1` of the bar: the breadcrumb therefore
 * never repeats it.
 */
export function pageHeading(
  path: string,
  listId: string,
  tree: SpaceNode[],
  titles: Record<string, string>,
): PageHeading {
  const home: PageCrumb = { label: t('nav.home.title'), to: '/' }
  if (path === '/lists' && listId) {
    const trail = breadcrumbForList(tree, listId)
    const list = trail.at(-1)
    if (list) {
      return {
        title: list.label,
        crumbs: [home, ...trail.slice(0, -1).map((crumb) => ({ label: crumb.label }))],
      }
    }
  }
  const title = titles[path] ?? SECONDARY_PAGE_TITLES[path]
  if (!title) return { title: 'Girdra', crumbs: [home] }
  if (path === '/') return { title, crumbs: [] }
  const parent = PARENT_PAGES.find(({ prefix }) => path.startsWith(prefix))
  const parentTitle = parent ? titles[parent.path] : undefined
  return {
    title,
    crumbs: [home, ...(parent && parentTitle ? [{ label: parentTitle, to: parent.path }] : [])],
  }
}
