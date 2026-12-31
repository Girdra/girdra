import { computed, ref } from 'vue'
import { workspaceCollection } from '@/composables/workspaceCollection'
import { api, ApiError, type ItemTemplate, type ItemTemplateInput } from '@/lib/api'
import { duplicateOf } from '@/lib/itemTemplates'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

const collection = workspaceCollection<ItemTemplate>(
  () => api.listItemTemplates(),
  t('itemTemplate.loadFailed'),
)
const { all, loaded, loading, error, load } = collection
const notice = ref('')

const byName = (a: ItemTemplate, b: ItemTemplate) => compareText(a.name, b.name)

/**
 * Item templates, shared by all screens: a single load, mutations update the local state. A version
 * conflict reads the list again instead of overwriting a customization.
 */
export function useItemTemplates() {
  const active = computed(() => all.value.filter((entry) => !entry.archivedAt).sort(byName))
  const archived = computed(() => all.value.filter((entry) => entry.archivedAt).sort(byName))

  collection.followWorkspace()

  const upsert = (template: ItemTemplate) => {
    all.value = all.value.some((entry) => entry.id === template.id)
      ? all.value.map((entry) => (entry.id === template.id ? template : entry))
      : [...all.value, template]
  }

  async function run<T>(work: () => Promise<T>, failure: string): Promise<T | undefined> {
    notice.value = ''
    try {
      return await work()
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        notice.value = t('itemTemplate.conflict')
        await load(true)
      } else if (cause instanceof ApiError && cause.status === 422) {
        notice.value = cause.message || failure
      } else notice.value = failure
      return undefined
    }
  }

  const create = (input: ItemTemplateInput) =>
    run(async () => {
      const created = await api.createItemTemplate(input)
      upsert(created)
      return created
    }, t('itemTemplate.createFailed'))

  const save = (template: ItemTemplate, changes: Partial<ItemTemplateInput>) =>
    run(async () => {
      const saved = await api.saveItemTemplate(template, changes)
      upsert(saved)
      return saved
    }, t('itemTemplate.saveFailed'))

  const duplicate = (template: ItemTemplate) => create(duplicateOf(template))

  const archive = (template: ItemTemplate) =>
    run(async () => {
      const saved = await api.archiveItemTemplate(template)
      upsert(saved)
      return saved
    }, t('itemTemplate.archiveFailed'))

  const restore = (template: ItemTemplate) =>
    run(async () => {
      const saved = await api.restoreItemTemplate(template)
      upsert(saved)
      return saved
    }, t('itemTemplate.restoreFailed'))

  return {
    all,
    active,
    archived,
    loaded,
    loading,
    error,
    notice,
    load,
    create,
    save,
    duplicate,
    archive,
    restore,
  }
}

/** Resets the shared state (tests only). */
export function resetItemTemplatesForTests() {
  collection.reset()
  notice.value = ''
}
