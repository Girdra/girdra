import { ref, watch, type Ref } from 'vue'
import { activeWorkspaceId } from '@/lib/workspaceScope'

/**
 * Entries of the active workspace, shared by every screen and loaded once.
 *
 * When the workspace changes, the former entries stay until the new ones arrive, so that a field
 * in use does not vanish. An answer meant for another workspace is never kept.
 */
export function workspaceCollection<T>(list: () => Promise<T[]>, failure: string) {
  const all = ref([]) as Ref<T[]>
  const loaded = ref(false)
  const loading = ref(false)
  const error = ref('')
  let inflight: { workspace: string; done: Promise<void> } | null = null
  /** Workspace of the entries in `all`. */
  let source = ''
  let wanted = false

  async function fetchFor(workspace: string) {
    let values: T[] | null = null
    try {
      const answer = await list()
      values = Array.isArray(answer) ? answer : []
    } catch {
      // Reported below, unless the workspace changed meanwhile.
    }
    if (workspace !== activeWorkspaceId.value) return load()

    if (values) {
      all.value = values
      source = workspace
      loaded.value = true
    } else {
      if (source !== workspace) all.value = []
      error.value = failure
    }
    loading.value = false
    inflight = null
  }

  function load(force = false): Promise<void> {
    wanted = true
    if (loaded.value && !force) return Promise.resolve()
    const workspace = activeWorkspaceId.value
    if (inflight?.workspace !== workspace) {
      loading.value = true
      error.value = ''
      inflight = { workspace, done: fetchFor(workspace) }
    }
    return inflight.done
  }

  /** To call from the setup of a component. */
  function followWorkspace() {
    watch(activeWorkspaceId, () => {
      loaded.value = false
      if (wanted) void load(true)
    })
  }

  /** Tests only. */
  function reset() {
    all.value = []
    loaded.value = false
    loading.value = false
    error.value = ''
    inflight = null
    source = ''
    wanted = false
  }

  return { all, loaded, loading, error, load, followWorkspace, reset }
}
