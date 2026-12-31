import { computed, ref } from 'vue'
import { workspaceCollection } from '@/composables/workspaceCollection'
import { api, ApiError, type ItemTemplate, type ItemTemplateInput } from '@/lib/api'
import { duplicateOf } from '@/lib/itemTemplates'

const collection = workspaceCollection<ItemTemplate>(
  () => api.listItemTemplates(),
  'Impossible de charger les modèles.',
)
const { all, loaded, loading, error, load } = collection
const notice = ref('')

const byName = (a: ItemTemplate, b: ItemTemplate) => a.name.localeCompare(b.name, 'fr')

/**
 * Modèles d'items, partagés par tous les écrans : un seul chargement, les mutations mettent à
 * jour l'état local. Un conflit de version relit la liste au lieu d'écraser une personnalisation.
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
        notice.value =
          'Ce modèle a été modifié ailleurs. La liste a été rechargée : vos changements n’ont pas été appliqués.'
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
    }, 'Impossible de créer ce modèle.')

  const save = (template: ItemTemplate, changes: Partial<ItemTemplateInput>) =>
    run(async () => {
      const saved = await api.saveItemTemplate(template, changes)
      upsert(saved)
      return saved
    }, 'Impossible d’enregistrer ce modèle.')

  const duplicate = (template: ItemTemplate) => create(duplicateOf(template))

  const archive = (template: ItemTemplate) =>
    run(async () => {
      const saved = await api.archiveItemTemplate(template)
      upsert(saved)
      return saved
    }, 'Impossible d’archiver ce modèle.')

  const restore = (template: ItemTemplate) =>
    run(async () => {
      const saved = await api.restoreItemTemplate(template)
      upsert(saved)
      return saved
    }, 'Impossible de restaurer ce modèle.')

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

/** Remet l'état partagé à zéro (tests uniquement). */
export function resetItemTemplatesForTests() {
  collection.reset()
  notice.value = ''
}
