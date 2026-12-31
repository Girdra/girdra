import { ref, type Ref } from 'vue'
import type { useItemActions } from '@/composables/useItemActions'
import { api, type OrganizationItem, type OrganizationList } from '@/lib/api'
import { upsertItemById } from '@/lib/itemCollection'

/** Ajout rapide d'un élément (formulaire de la liste ou pied d'une colonne du Board). */
export function useQuickAdd(deps: {
  list: () => OrganizationList
  items: Ref<Record<string, OrganizationItem[]>>
  selectedItemId: Ref<string>
  actions: ReturnType<typeof useItemActions>
  notice: Ref<string>
}) {
  const { items, selectedItemId, actions } = deps
  const itemNotice = deps.notice
  const quickAddTitle = ref('')
  const quickAddType = ref('task')
  const quickAddPrefix = ref('')
  const addingItem = ref(false)
  async function quickAddItem() {
    if (!quickAddTitle.value.trim()) return
    addingItem.value = true
    itemNotice.value = ''
    try {
      const listId = deps.list().id
      const item = await api.createOrganizationItem(
        listId,
        quickAddType.value,
        quickAddTitle.value.trim(),
        undefined,
        quickAddPrefix.value ? { itemPrefix: quickAddPrefix.value } : undefined,
      )
      items.value = upsertItemById(items.value, item)
      selectedItemId.value = item.id
      quickAddTitle.value = ''
      quickAddPrefix.value = ''
      itemNotice.value = 'Élément ajouté.'
    } catch {
      itemNotice.value = 'Impossible d’ajouter cet élément. Réessayez.'
    } finally {
      addingItem.value = false
    }
  }
  async function addToColumn(status: string, title: string) {
    const created = await actions.create(deps.list().id, title, quickAddType.value, status)
    if (created) selectedItemId.value = created.id
  }

  async function addToColumnAtTop(status: string, title: string) {
    const listId = deps.list().id
    const created = await actions.create(listId, title, quickAddType.value, status)
    if (!created) return
    selectedItemId.value = created.id
    const column = (items.value[listId] ?? []).filter((item) => item.status === status)
    await actions.place(created, status, 0, column)
  }

  async function createCommandItem(type: string, title: string) {
    if (!title.trim()) return
    addingItem.value = true
    itemNotice.value = ''
    try {
      const listId = deps.list().id
      const item = await api.createOrganizationItem(listId, type, title.trim())
      items.value = upsertItemById(items.value, item)
      selectedItemId.value = item.id
      itemNotice.value = 'Élément ajouté.'
      return item
    } catch {
      itemNotice.value = 'Impossible d’ajouter cet élément. Réessayez.'
    } finally {
      addingItem.value = false
    }
  }

  return {
    quickAddTitle,
    quickAddType,
    quickAddPrefix,
    addingItem,
    quickAddItem,
    addToColumn,
    addToColumnAtTop,
    createCommandItem,
  }
}
