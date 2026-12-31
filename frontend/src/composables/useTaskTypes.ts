import { computed, ref } from 'vue'
import { workspaceCollection } from '@/composables/workspaceCollection'
import { api, ApiError, type TaskType, type TaskTypeInput } from '@/lib/api'
import { typeStyle } from '@/lib/taskTypes'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

const byOrder = (a: TaskType, b: TaskType) => a.order - b.order || compareText(a.name, b.name)

const normalizeTaskType = (type: TaskType): TaskType => ({
  ...type,
  statuses: Array.isArray(type.statuses) ? type.statuses : [],
  fields: Array.isArray(type.fields) ? type.fields : [],
})

const collection = workspaceCollection<TaskType>(async () => {
  const values = await api.listTaskTypes()
  return Array.isArray(values) ? values.map(normalizeTaskType) : []
}, t('itemType.loadFailed'))
const { all, loaded, loading, error, load } = collection
const notice = ref('')

/**
 * Configurable item types, shared by all screens: a single load, mutations update the local state.
 * A version conflict reads the list again instead of overwriting.
 */
export function useTaskTypes() {
  /** Types that can be used: neither archived nor turned off. */
  const active = computed(() =>
    all.value.filter((type) => type.active && !type.archivedAt).sort(byOrder),
  )
  const archived = computed(() => all.value.filter((type) => type.archivedAt).sort(byOrder))
  const configured = computed(() => all.value.filter((type) => !type.archivedAt).sort(byOrder))

  /** Name to display for the type stored on an item. */
  const labelOf = (name: string) => typeStyle(all.value, name).label

  collection.followWorkspace()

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
        notice.value = t('itemType.conflict')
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
    }, t('itemType.createFailed'))

  const save = (type: TaskType, changes: Partial<TaskTypeInput>) =>
    run(async () => {
      const saved = await api.saveTaskType(type, changes)
      upsert(saved)
      return saved
    }, t('itemType.saveFailed'))

  const archive = (type: TaskType) =>
    run(async () => {
      const saved = await api.archiveTaskType(type)
      upsert(saved)
      return saved
    }, t('itemType.archiveFailed'))

  const retire = (type: TaskType, targetTypeId: string) =>
    run(async () => {
      const saved = await api.retireTaskType(type, targetTypeId)
      await load(true)
      return saved
    }, t('itemType.transferFailed'))

  const replaceBaseTaskType = (targetTypeId: string) =>
    run(async () => {
      const target = active.value.find((type) => type.id === targetTypeId)
      if (!target) throw new Error('Replacement type unavailable.')
      const saved = await api.replaceBaseTaskType(target)
      await load(true)
      return saved
    }, t('itemType.baseTransferFailed'))

  const restore = (type: TaskType) =>
    run(async () => {
      const saved = await api.restoreTaskType(type)
      upsert(saved)
      return saved
    }, t('itemType.restoreFailed'))

  /** Swaps the order of two neighbor types: the keyboard alternative to moving them. */
  async function move(type: TaskType, direction: -1 | 1) {
    const list = configured.value
    const index = list.findIndex((entry) => entry.id === type.id)
    const other = list[index + direction]
    if (index < 0 || !other) return
    await run(async () => {
      // two writes: if the second one fails, the first stays valid (the order is always consistent)
      const first = await api.saveTaskType(type, { order: other.order })
      upsert(first)
      const second = await api.saveTaskType(other, { order: type.order })
      upsert(second)
    }, t('itemType.reorderFailed'))
  }

  return {
    all,
    active,
    archived,
    configured,
    labelOf,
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

/** Resets the shared state (tests only). */
export function resetTaskTypesForTests() {
  collection.reset()
  notice.value = ''
}
