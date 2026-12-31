import { computed, ref, type Ref } from 'vue'
import {
  api,
  ApiError,
  type OrganizationItem,
  type OrganizationList,
  type OrganizationListCommand,
  type StatusSet,
} from '@/lib/api'
import { normalizeItem } from '@/lib/itemData'
import { markSummaryItems } from '@/lib/itemCollection'

/**
 * Réglages d'une liste : commandes de la palette (avec leur raccourci) et statuts. Chaque écriture
 * garde la version du serveur ; un conflit 409 recharge la liste au lieu d'écraser l'autre édition.
 */
export function useListSettings(deps: {
  list: () => OrganizationList | undefined
  lists: Ref<OrganizationList[]>
  items: Ref<Record<string, OrganizationItem[]>>
  reload: (silent?: boolean) => Promise<void>
}) {
  const activeList = computed(() => deps.list())
  const lists = deps.lists
  const items = deps.items
  const load = deps.reload

  const editingCommandID = ref('')
  const commandDraft = ref<OrganizationListCommand>({
    id: '',
    label: '',
    kind: 'open-list',
    shortcut: '',
  })
  const savingCommands = ref(false)
  const commandError = ref('')
  const commandFormOpen = ref(false)

  const commandShortcutError = computed(() => {
    const shortcut = normalizeShortcut(commandDraft.value.shortcut)
    if (!shortcut) return ''
    if (!/^(?:(?:ctrl|meta|alt|shift)\+)*[a-z0-9]$/.test(shortcut))
      return 'Utilisez une touche seule ou une combinaison comme Alt+N ou Ctrl+Maj+P.'
    if (['ctrl+k', 'meta+k', 'escape', '?'].includes(shortcut))
      return 'Ce raccourci est réservé à la navigation ou à l’aide.'
    const duplicate = lists.value.some((list) =>
      (list.commands ?? []).some(
        (command) =>
          !command.archived &&
          command.id !== editingCommandID.value &&
          normalizeShortcut(command.shortcut) === shortcut,
      ),
    )
    return duplicate ? 'Ce raccourci est déjà utilisé dans cette liste.' : ''
  })

  function normalizeShortcut(value?: string) {
    return (
      value
        ?.trim()
        .toLowerCase()
        .replace(/\s/g, '')
        .replace(/maj\+/g, 'shift+')
        .replace(/contrôle\+/g, 'ctrl+')
        .replace(/commande\+/g, 'meta+') ?? ''
    )
  }
  function commandKindLabel(kind: OrganizationListCommand['kind']) {
    return {
      'open-list': 'Ouvrir la liste',
      'create-item': 'Créer un élément typé',
      'apply-view': 'Appliquer une vue',
      'open-dashboard': 'Ouvrir un tableau de bord',
    }[kind]
  }

  const statusesBusy = ref(false)
  const statusesError = ref('')
  const closingStatusBusy = ref(false)
  const closingStatusError = ref('')

  async function saveClosingStatus(statusId: string) {
    if (!activeList.value || closingStatusBusy.value) return
    closingStatusBusy.value = true
    closingStatusError.value = ''
    try {
      const saved = await api.updateOrganizationList(
        activeList.value,
        activeList.value.commands ?? [],
        { pullRequestClosingStatusId: statusId },
      )
      lists.value = lists.value.map((list) => (list.id === saved.id ? { ...list, ...saved } : list))
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        closingStatusError.value =
          'La liste a été modifiée ailleurs. Elle a été rechargée : vérifiez le statut.'
        await load(true)
      } else {
        closingStatusError.value =
          cause instanceof ApiError
            ? cause.message
            : 'Impossible d’enregistrer le statut de clôture.'
      }
    } finally {
      closingStatusBusy.value = false
    }
  }

  async function saveStatuses(
    statuses: Parameters<typeof api.saveOrganizationListStatuses>[1],
    statusSets: StatusSet[] = activeList.value?.statusSets ?? [],
    statusMapping: Record<string, string> = {},
  ) {
    if (!activeList.value) return
    statusesBusy.value = true
    statusesError.value = ''
    try {
      const saved = await api.saveOrganizationListStatuses(
        activeList.value,
        statuses,
        statusSets,
        statusMapping,
      )
      lists.value = lists.value.map((list) => (list.id === saved.id ? { ...list, ...saved } : list))
      // A renamed status renamed its items on the server: read them again.
      items.value = {
        ...items.value,
        [saved.id]: markSummaryItems(
          ((await api.listOrganizationItems(saved.id, false, { summary: true })) ?? [])
            .filter(Boolean)
            .map(normalizeItem),
          items.value[saved.id],
        ),
      }
      notifyCommandsChanged()
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        statusesError.value =
          'La liste a été modifiée ailleurs. Elle a été rechargée : vérifiez les statuts.'
        await load(true)
      } else
        statusesError.value =
          cause instanceof ApiError ? cause.message : 'Impossible d’enregistrer les statuts.'
    } finally {
      statusesBusy.value = false
    }
  }

  function beginCommandEdit(command?: OrganizationListCommand) {
    editingCommandID.value = command?.id ?? ''
    commandDraft.value = command
      ? { ...command }
      : { id: crypto.randomUUID(), label: '', kind: 'open-list', shortcut: '' }
    commandError.value = ''
    commandFormOpen.value = true
  }
  function notifyCommandsChanged() {
    window.dispatchEvent(new Event('girdra:productivity-commands-changed'))
  }
  function validateCommand() {
    if (!activeList.value) return 'Choisissez une liste.'
    if (!commandDraft.value.label.trim()) return 'Le nom de la commande est obligatoire.'
    if (commandShortcutError.value) return commandShortcutError.value
    if (commandDraft.value.kind === 'create-item' && !commandDraft.value.itemType?.trim())
      return 'Choisissez le type d’élément à créer.'
    if (
      ['apply-view', 'open-dashboard'].includes(commandDraft.value.kind) &&
      !commandDraft.value.targetId
    )
      return 'Choisissez une destination.'
    return ''
  }
  async function saveCommand() {
    const validation = validateCommand()
    if (validation) {
      commandError.value = validation
      return
    }
    if (!activeList.value) return
    savingCommands.value = true
    commandError.value = ''
    const commands = [...(activeList.value.commands ?? [])]
    const { shortcut, targetId, itemType, ...base } = commandDraft.value
    const command: OrganizationListCommand = {
      ...base,
      label: base.label.trim(),
      ...(shortcut?.trim() ? { shortcut: shortcut.trim().toLowerCase() } : {}),
      ...(targetId ? { targetId } : {}),
      ...(itemType ? { itemType } : {}),
    }
    const index = commands.findIndex((entry) => entry.id === command.id)
    if (index < 0) commands.push(command)
    else commands[index] = command
    try {
      const updated = await api.updateOrganizationList(activeList.value, commands)
      lists.value = lists.value.map((list) => (list.id === updated.id ? updated : list))
      notifyCommandsChanged()
      commandFormOpen.value = false
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        try {
          lists.value = await api.listOrganizationLists()
          commandError.value =
            'La liste a été modifiée ailleurs. La configuration a été rechargée ; vérifiez-la avant de réessayer.'
        } catch {
          commandError.value = 'Conflit de version. Rechargez la liste avant de réessayer.'
        }
      } else commandError.value = 'Impossible d’enregistrer les commandes de cette liste.'
    } finally {
      savingCommands.value = false
    }
  }
  async function toggleCommand(command: OrganizationListCommand) {
    if (!activeList.value) return
    const commands = (activeList.value.commands ?? []).map((entry) =>
      entry.id === command.id ? { ...entry, archived: !entry.archived } : entry,
    )
    await persistCommands(commands)
  }
  async function removeCommand(command: OrganizationListCommand) {
    if (!activeList.value) return
    await persistCommands(
      (activeList.value.commands ?? []).map((entry) =>
        entry.id === command.id ? { ...entry, archived: true } : entry,
      ),
    )
  }
  async function persistCommands(commands: OrganizationListCommand[]) {
    if (!activeList.value) return
    savingCommands.value = true
    commandError.value = ''
    try {
      const updated = await api.updateOrganizationList(activeList.value, commands)
      lists.value = lists.value.map((list) => (list.id === updated.id ? updated : list))
      notifyCommandsChanged()
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        try {
          lists.value = await api.listOrganizationLists()
          commandError.value = 'La liste a changé : ses commandes ont été rechargées.'
        } catch {
          commandError.value = 'Conflit de version. Rechargez la liste avant de réessayer.'
        }
      } else commandError.value = 'Impossible de modifier les commandes de cette liste.'
    } finally {
      savingCommands.value = false
    }
  }

  return {
    editingCommandID,
    commandDraft,
    savingCommands,
    commandError,
    commandFormOpen,
    commandShortcutError,
    commandKindLabel,
    beginCommandEdit,
    saveCommand,
    toggleCommand,
    removeCommand,
    statusesBusy,
    statusesError,
    saveStatuses,
    closingStatusBusy,
    closingStatusError,
    saveClosingStatus,
  }
}
