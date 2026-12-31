import { computed } from 'vue'
import { useRoute, type LocationQueryRaw, type RouteLocationNormalized } from 'vue-router'
import { useWorkspace } from '@/composables/useWorkspace'
import { listLocation, routeListId, type Hierarchy } from '@/lib/locations'

/** Shared tree (spaces, folders, lists) as the sidebar loaded it. */
export function workspaceHierarchy(): Hierarchy {
  const workspace = useWorkspace()
  return {
    spaces: workspace.spaces.value,
    folders: workspace.folders.value,
    lists: workspace.lists.value,
  }
}

/** Readable address of a list (`/spaces/family/purchases/groceries`) with its parameters. */
export const locateList = (listId: string, query: LocationQueryRaw = {}) =>
  listLocation(workspaceHierarchy(), listId, query)

/**
 * Addresses of the lists from the loaded tree: builds the readable address of a list and finds the
 * list named by the current route.
 */
export function useListLocation() {
  const route = useRoute()
  const workspace = useWorkspace()
  const currentListId = computed(() => routeListId(workspaceHierarchy(), route))
  return { locate: locateList, currentListId, loaded: workspace.loaded, load: workspace.load }
}

/**
 * Guard of the historical address `/lists?listId=`: redirects to the readable address of the list
 * as soon as the tree knows it, keeping the other parameters (`item`, `view`…). A list outside the
 * tree, or a tree that is not loaded yet (before the sign-in), keeps the historical address.
 */
export function canonicalListRedirect(to: RouteLocationNormalized) {
  const listId = typeof to.query.listId === 'string' ? to.query.listId : ''
  if (!listId || !useWorkspace().loaded.value) return true
  const target = locateList(listId, to.query)
  return typeof target === 'object' && 'name' in target ? { ...target, hash: to.hash } : true
}
