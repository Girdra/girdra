import { computed } from 'vue'
import { useRoute, type LocationQueryRaw, type RouteLocationNormalized } from 'vue-router'
import { useWorkspace } from '@/composables/useWorkspace'
import { listLocation, routeListId, type Hierarchy } from '@/lib/locations'

/** Arborescence partagée (espaces, dossiers, listes) telle que la barre latérale l'a chargée. */
export function workspaceHierarchy(): Hierarchy {
  const workspace = useWorkspace()
  return {
    spaces: workspace.spaces.value,
    folders: workspace.folders.value,
    lists: workspace.lists.value,
  }
}

/** Adresse lisible d'une liste (`/espaces/maison/achats/courses`) avec ses paramètres. */
export const locateList = (listId: string, query: LocationQueryRaw = {}) =>
  listLocation(workspaceHierarchy(), listId, query)

/**
 * Adresses des listes d'après l'arborescence chargée : génère l'adresse lisible d'une liste
 * et retrouve la liste désignée par la route courante.
 */
export function useListLocation() {
  const route = useRoute()
  const workspace = useWorkspace()
  const currentListId = computed(() => routeListId(workspaceHierarchy(), route))
  return { locate: locateList, currentListId, loaded: workspace.loaded, load: workspace.load }
}

/**
 * Garde de l'adresse historique `/listes?listId=` : redirige vers l'adresse lisible de la
 * liste dès que l'arborescence la connaît, en gardant les autres paramètres (`item`, `view`…).
 * Une liste hors arborescence, ou une arborescence pas encore chargée (avant la connexion),
 * garde l'adresse historique.
 */
export function canonicalListRedirect(to: RouteLocationNormalized) {
  const listId = typeof to.query.listId === 'string' ? to.query.listId : ''
  if (!listId || !useWorkspace().loaded.value) return true
  const target = locateList(listId, to.query)
  return typeof target === 'object' && 'name' in target ? { ...target, hash: to.hash } : true
}
