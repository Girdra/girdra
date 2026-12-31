import { computed, ref, watch } from 'vue'
import { activeWorkspaceId } from '@/lib/workspaceScope'
import { api, ApiError, type TaskType, type TaskTypeInput } from '@/lib/api'

const all = ref<TaskType[]>([])
const loaded = ref(false)
const loading = ref(false)
const error = ref('')
const notice = ref('')
let inflight: Promise<void> | null = null
let wanted = false

const byOrder = (a: TaskType, b: TaskType) =>
  a.order - b.order || a.name.localeCompare(b.name, 'fr')

const normalizeTaskType = (type: TaskType): TaskType => ({
  ...type,
  statuses: Array.isArray(type.statuses) ? type.statuses : [],
  fields: Array.isArray(type.fields) ? type.fields : [],
})

/**
 * Types de tâches configurables, partagés par tous les écrans : un seul chargement, les mutations
 * mettent à jour l'état local. Un conflit de version relit la liste au lieu d'écraser.
 */
export function useTaskTypes() {
  /** Types utilisables : ni archivés ni désactivés. */
  const active = computed(() =>
    all.value.filter((type) => type.active && !type.archivedAt).sort(byOrder),
  )
  const archived = computed(() => all.value.filter((type) => type.archivedAt).sort(byOrder))
  const configured = computed(() => all.value.filter((type) => !type.archivedAt).sort(byOrder))

  function load(force = false): Promise<void> {
    wanted = true
    if (loaded.value && !force) return Promise.resolve()
    inflight ??= (async () => {
      loading.value = true
      error.value = ''
      try {
        const values = await api.listTaskTypes()
        all.value = Array.isArray(values) ? values.map(normalizeTaskType) : []
        loaded.value = true
      } catch {
        error.value = 'Impossible de charger les types de tâches.'
      } finally {
        loading.value = false
      }
    })().finally(() => {
      inflight = null
    })
    return inflight
  }

  // Un autre espace a ses propres éléments : on repart d'une liste vide et on recharge.
  watch(activeWorkspaceId, () => {
    all.value = []
    loaded.value = false
    if (wanted) void load(true)
  })

  const upsert = (type: TaskType) => {
    all.value = all.value.some((entry) => entry.id === type.id)
      ? all.value.map((entry) => (entry.id === type.id ? type : entry))
      : [...all.value, type]
  }

  async function run<T>(work: () => Promise<T>, failure: string): Promise<T | undefined> {
    notice.value = ''
    try {
      return await work()
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        notice.value = 'Ces types ont été modifiés ailleurs. La liste a été rechargée.'
        await load(true)
      } else if (cause instanceof ApiError && cause.status === 422) {
        notice.value = cause.message || failure
      } else notice.value = failure
      return undefined
    }
  }

  const create = (input: TaskTypeInput) =>
    run(async () => {
      const created = await api.createTaskType({ order: all.value.length + 1, ...input })
      upsert(created)
      return created
    }, 'Impossible de créer ce type.')

  const save = (type: TaskType, changes: Partial<TaskTypeInput>) =>
    run(async () => {
      const saved = await api.saveTaskType(type, changes)
      upsert(saved)
      return saved
    }, 'Impossible d’enregistrer ce type.')

  const archive = (type: TaskType) =>
    run(async () => {
      const saved = await api.archiveTaskType(type)
      upsert(saved)
      return saved
    }, 'Impossible d’archiver ce type.')

  const retire = (type: TaskType, targetTypeId: string) =>
    run(async () => {
      const saved = await api.retireTaskType(type, targetTypeId)
      await load(true)
      return saved
    }, 'Impossible de transférer ce type de tâche.')

  const replaceBaseTaskType = (targetTypeId: string) =>
    run(async () => {
      const target = active.value.find((type) => type.id === targetTypeId)
      if (!target) throw new Error('Type de remplacement indisponible.')
      const saved = await api.replaceBaseTaskType(target)
      await load(true)
      return saved
    }, 'Impossible de transférer le type de base.')

  const restore = (type: TaskType) =>
    run(async () => {
      const saved = await api.restoreTaskType(type)
      upsert(saved)
      return saved
    }, 'Impossible de restaurer ce type.')

  /** Échange l'ordre de deux types voisins : l'alternative au clavier à « déplacer ». */
  async function move(type: TaskType, direction: -1 | 1) {
    const list = configured.value
    const index = list.findIndex((entry) => entry.id === type.id)
    const other = list[index + direction]
    if (index < 0 || !other) return
    await run(async () => {
      // deux écritures : si la seconde échoue, la première reste valable (ordre toujours cohérent)
      const first = await api.saveTaskType(type, { order: other.order })
      upsert(first)
      const second = await api.saveTaskType(other, { order: type.order })
      upsert(second)
    }, 'Impossible de réordonner ces types.')
  }

  return {
    all,
    active,
    archived,
    configured,
    loaded,
    loading,
    error,
    notice,
    load,
    create,
    save,
    archive,
    retire,
    replaceBaseTaskType,
    restore,
    move,
  }
}

/** Remet l'état partagé à zéro (tests uniquement). */
export function resetTaskTypesForTests() {
  all.value = []
  loaded.value = false
  loading.value = false
  error.value = ''
  notice.value = ''
  inflight = null
  wanted = false
}
