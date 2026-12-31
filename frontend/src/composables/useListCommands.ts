import type { useListViews } from '@/composables/useListViews'
import type { OrganizationItem, OrganizationList, OrganizationListCommand } from '@/lib/api'
import { BASE_TASK_TYPE_NAME } from '@/lib/taskTypes'

/**
 * Exécute les commandes configurées sur une liste. Le callback de création reste
 * injecté pour permettre aux listes typées d'ajouter leur propre renderer plus tard.
 */
export function useListCommands(deps: {
  list: () => OrganizationList
  views: ReturnType<typeof useListViews>
  createItem: (type: string) => Promise<OrganizationItem | undefined>
  openItem: (item: OrganizationItem) => void
  defaultItemType?: () => string | Promise<string>
  extension?: (command: OrganizationListCommand) => Promise<boolean>
  allowCreate?: () => boolean
}) {
  async function run(command: OrganizationListCommand) {
    if (command.archived) return
    if (command.kind === 'create-item') {
      if (deps.allowCreate?.() === false) return
      const defaultType = await deps.defaultItemType?.()
      const requestedType = command.itemType?.trim()
      const itemType =
        !requestedType ||
        (requestedType === BASE_TASK_TYPE_NAME &&
          defaultType &&
          defaultType !== BASE_TASK_TYPE_NAME)
          ? defaultType || BASE_TASK_TYPE_NAME
          : requestedType
      const item = await deps.createItem(itemType)
      if (item) deps.openItem(item)
      return
    }
    if (command.kind === 'apply-view') {
      const target = command.targetId
      if (target && deps.views.tabs.value.some((tab) => tab.id === target)) deps.views.open(target)
      return
    }
    await deps.extension?.(command)
  }

  return { run }
}
