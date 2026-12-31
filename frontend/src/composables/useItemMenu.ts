import type { RouteLocationRaw, Router } from 'vue-router'
import type { ItemOpenMode, OrganizationField, OrganizationItem, OrganizationList } from '@/lib/api'
import { itemMenu, type MenuEntry } from '@/lib/itemMenu'
import { siblingPosition } from '@/lib/hierarchy'
import type { useItemActions } from '@/composables/useItemActions'
import { locateList } from '@/composables/useListLocation'
import { itemParam } from '@/lib/locations'
import { useAuth } from '@/composables/useAuth'
import { useShareDialog } from '@/composables/useShareDialog'

type Actions = ReturnType<typeof useItemActions>

/** Actions du menu qui demandent une interface (saisie, fenêtre) : l'écran hôte les prend en charge. */
export type ItemMenuUi = {
  open: (item: OrganizationItem, mode?: ItemOpenMode) => void
  rename: (item: OrganizationItem) => void
  pickDueDate: (item: OrganizationItem) => void
  createSubitem: (item: OrganizationItem) => void
  chooseParent: (item: OrganizationItem) => void
  saveAsTemplate: (item: OrganizationItem) => void
  notify: (message: string) => void
  /** Après un archivage : l'écran confirme et peut proposer d'annuler. */
  archived: (item: OrganizationItem, archived: OrganizationItem) => void
}

export type ItemMenuContext = {
  actions: Actions
  ui: ItemMenuUi
  router: Router
  list: () => OrganizationList | undefined
  lists: () => OrganizationList[]
  fields: () => OrganizationField[]
  /** Items de la liste, pour retrouver le parent et la place parmi les frères. */
  items: () => OrganizationItem[]
  openMode: () => ItemOpenMode
  readonlyList: () => boolean
  /** Types proposés dans la liste (identifiant et nom). */
  types: () => Array<{ id: string; name: string }>
  isFavorite: (path: string) => boolean
  toggleFavorite: (path: string) => void
}

/** Chemin stable d'un item : clé de ses favoris (inchangée pour conserver les favoris existants). */
export const itemPath = (item: Pick<OrganizationItem, 'id' | 'listId'>): RouteLocationRaw => ({
  path: '/listes',
  query: { listId: item.listId, item: item.id },
})

/**
 * Relie le menu d'actions d'un item aux services : chaque choix est exécuté avec version optimiste,
 * archivage logique et rechargement en cas de conflit (voir `useItemActions`).
 */
export function useItemMenu(context: ItemMenuContext) {
  const auth = useAuth()
  const shareDialog = useShareDialog()
  const pathOf = (item: OrganizationItem) => context.router.resolve(itemPath(item)).fullPath
  /** Adresse lisible copiée : `/espaces/<espace>/<dossier>/<liste>?item=HS-12`. */
  const linkOf = (item: OrganizationItem) =>
    context.router.resolve(locateList(item.listId, { item: itemParam(item) })).fullPath

  function priorityOf(item: OrganizationItem) {
    const field = context
      .fields()
      .find((entry) => entry.type === 'select' && /priorit/i.test(entry.name) && !entry.archivedAt)
    if (!field?.options?.length) return undefined
    return {
      fieldId: field.id,
      options: field.options,
      ...(item.fields?.[field.id]?.option ? { current: item.fields[field.id]!.option! } : {}),
    }
  }

  function entriesFor(item: OrganizationItem): MenuEntry[] {
    const list = context.list()
    return itemMenu({
      item,
      readonlyList: context.readonlyList(),
      statuses: list?.statuses ?? [],
      lists: context
        .lists()
        .filter((entry) => !entry.archivedAt && !entry.id.startsWith('system:'))
        .map((entry) => ({ id: entry.id, name: entry.name })),
      openMode: context.openMode(),
      types: context.types(),
      ...(priorityOf(item) ? { priority: priorityOf(item)! } : {}),
      position: siblingPosition(context.items(), item),
      templates: true,
      favorite: context.isFavorite(pathOf(item)),
      canShare: auth.isAdmin.value && !item.id.startsWith('system:'),
    })
  }

  async function copyLink(item: OrganizationItem) {
    const link = new URL(linkOf(item), window.location.origin).toString()
    try {
      await navigator.clipboard.writeText(link)
      context.ui.notify('Lien copié.')
    } catch {
      context.ui.notify(link)
    }
  }

  /** Exécute le choix `id` du menu de `item`. */
  async function run(item: OrganizationItem, id: string) {
    const { actions, ui } = context
    const [name, ...rest] = id.split(':')
    const value = rest.join(':')
    switch (name) {
      case 'open':
        return ui.open(item)
      case 'open-in':
        return ui.open(item, value as ItemOpenMode)
      case 'rename':
        return ui.rename(item)
      case 'duplicate':
        return void (await actions.duplicate(item))
      case 'copy-link':
        return copyLink(item)
      case 'copy-public-id':
        if (!item.publicId) return ui.notify('Référence Girdra indisponible.')
        try {
          await navigator.clipboard.writeText(item.publicId)
          ui.notify(`Référence ${item.publicId} copiée.`)
        } catch {
          ui.notify(item.publicId)
        }
        return
      case 'type':
        return void (await actions.setType(item, value))
      case 'assign':
        // Le panneau lit les accès effectifs de cet item avant de proposer des membres.
        return ui.open(item)
      case 'due': {
        if (value === 'pick') return ui.pickDueDate(item)
        if (value === 'none') return void (await actions.setDueDay(item, ''))
        const days = { today: 0, tomorrow: 1, 'next-week': 7 }[value]
        return days === undefined ? undefined : void (await actions.setDueIn(item, days))
      }
      case 'priority': {
        const priority = priorityOf(item)
        if (!priority) return undefined
        return void (await actions.setField(item, priority.fieldId, {
          type: 'select',
          option: value,
        }))
      }
      case 'subitem':
        return ui.createSubitem(item)
      case 'parent-set':
        return ui.chooseParent(item)
      case 'parent-detach':
        return void (await actions.setParent(item))
      case 'parent-open': {
        const parent = context.items().find((entry) => entry.id === item.parentId)
        return parent ? ui.open(parent) : ui.notify('Le parent de cet élément est introuvable.')
      }
      case 'sibling-up':
        return void (await actions.moveAmongSiblings(item, -1))
      case 'sibling-down':
        return void (await actions.moveAmongSiblings(item, 1))
      case 'move-list':
        return void (await actions.moveToList(item, value))
      case 'move-column':
        return void (await actions.setStatus(item, value))
      case 'favorite':
        return context.toggleFavorite(pathOf(item))
      case 'save-template':
        return ui.saveAsTemplate(item)
      case 'share':
        return shareDialog.open({ level: 'item', id: item.id, name: item.title })
      case 'archive': {
        const archived = await actions.archive(item)
        return archived ? ui.archived(item, archived) : undefined
      }
      default:
        return undefined
    }
  }

  return { entriesFor, run }
}
