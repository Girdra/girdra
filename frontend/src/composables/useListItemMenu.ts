import { nextTick, ref, type ComputedRef } from 'vue'
import type { Router } from 'vue-router'
import type { useItemActions } from '@/composables/useItemActions'
import { useItemTemplates } from '@/composables/useItemTemplates'
import { templateFromItem } from '@/lib/itemTemplates'
import { useItemMenu } from '@/composables/useItemMenu'
import type { useItemPanel } from '@/composables/useItemPanel'
import { useProductivityPreferences } from '@/composables/useProductivityPreferences'
import { useToast } from '@/composables/useToast'
import type { ItemOpenMode, OrganizationField, OrganizationItem, OrganizationList } from '@/lib/api'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { t } from '@/i18n'

/**
 * Actions menu of the items of a list, connected to the services: choices that need an input
 * (rename, date, sub-item, parent) go through the state exposed here, which the screen displays.
 */
export function useListItemMenu(deps: {
  actions: ReturnType<typeof useItemActions>
  panel: ReturnType<typeof useItemPanel>
  router: Router
  list: () => OrganizationList
  lists: () => OrganizationList[]
  fields: () => OrganizationField[]
  items: () => OrganizationItem[]
  openMode: ComputedRef<ItemOpenMode>
  readonlyList: ComputedRef<boolean>
  typeChoices: ComputedRef<string[]>
  notice: (message: string) => void
}) {
  const { actions, panel, router } = deps
  const toast = useToast()
  const { labelOf } = useTaskTypes()
  const templates = useItemTemplates()
  const { isFavorite, toggleFavorite } = useProductivityPreferences()
  const openMode = deps.openMode
  const readonlyList = deps.readonlyList
  const typeChoices = deps.typeChoices
  const renamingId = ref('')
  const pickingDueId = ref('')
  const subitemParent = ref<OrganizationItem | null>(null)
  const parentTarget = ref<OrganizationItem | null>(null)
  const itemMenu = useItemMenu({
    actions,
    router,
    list: () => deps.list(),
    lists: () => deps.lists(),
    fields: () => deps.fields(),
    items: () => deps.items(),
    openMode: () => openMode.value,
    readonlyList: () => readonlyList.value,
    types: () => typeChoices.value.map((type) => ({ id: type, name: labelOf(type) })),
    isFavorite,
    toggleFavorite,
    ui: {
      open: (item, mode) => {
        panel.modeOverride.value = mode ?? ''
        panel.openItem(item)
      },
      rename: (item) => {
        renamingId.value = item.id
      },
      pickDueDate: (item) => {
        pickingDueId.value = item.id
      },
      createSubitem: (item) => {
        subitemParent.value = item
      },
      chooseParent: (item) => {
        parentTarget.value = item
      },
      saveAsTemplate: (item) => {
        void templates
          .create(templateFromItem(item, deps.fields()))
          .then((created) =>
            deps.notice(
              created ? t('itemTemplate.savedAs', { name: created.name }) : templates.notice.value,
            ),
          )
      },
      notify: (message) => {
        deps.notice(message)
      },
      archived: (_, archived) => {
        toast.undoable(t('item.archivedToast'), () => void actions.restore(archived))
        void nextTick(() => document.getElementById('quick-add-title')?.focus())
      },
    },
  })
  function endEdit() {
    renamingId.value = ''
    pickingDueId.value = ''
  }
  async function addSubitem(title: string) {
    const parent = subitemParent.value
    subitemParent.value = null
    if (parent) await actions.createChild(parent, title)
  }
  async function chooseParent(parentId: string) {
    const item = parentTarget.value
    parentTarget.value = null
    if (item) await actions.setParent(item, parentId || undefined)
  }

  return {
    itemMenu,
    renamingId,
    pickingDueId,
    subitemParent,
    parentTarget,
    endEdit,
    addSubitem,
    chooseParent,
  }
}
