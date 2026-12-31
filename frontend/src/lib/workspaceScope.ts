import { computed, ref } from 'vue'

/**
 * Workspace whose item types, templates and recurrences are read and written: that of the open list
 * (like the installation of the default values), otherwise the first space.
 */
export const DEFAULT_WORKSPACE = 'default'
const current = ref('')
export const activeWorkspaceId = computed(() => current.value || DEFAULT_WORKSPACE)
export function setActiveWorkspace(id?: string) {
  if (id) current.value = id
}
/** Resets the space (tests only). */
export function resetWorkspaceScopeForTests() {
  current.value = ''
}
