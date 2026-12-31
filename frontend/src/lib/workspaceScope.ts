import { computed, ref } from 'vue'

/**
 * Espace de travail dont les types de tâches, modèles et récurrences sont lus et écrits : celui de
 * la liste ouverte (comme l'installation des valeurs par défaut), sinon le premier espace.
 */
export const DEFAULT_WORKSPACE = 'default'
const current = ref('')
export const activeWorkspaceId = computed(() => current.value || DEFAULT_WORKSPACE)
export function setActiveWorkspace(id?: string) {
  if (id) current.value = id
}
/** Remet l'espace à zéro (tests uniquement). */
export function resetWorkspaceScopeForTests() {
  current.value = ''
}
