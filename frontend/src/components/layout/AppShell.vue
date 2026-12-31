<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  BarChart3,
  Bell,
  ClipboardList,
  GitPullRequest,
  LayoutGrid,
  Home,
  SlidersHorizontal,
  X,
} from '@lucide/vue'
import AppSidebar from './AppSidebar.vue'
import AppTopbar from './AppTopbar.vue'
import OfflineStatus from './OfflineStatus.vue'
import { setActiveWorkspace } from '@/lib/workspaceScope'
import MobileNav from './MobileNav.vue'
import NewItemDialog from './NewItemDialog.vue'
import ProfileDrawer from './ProfileDrawer.vue'
import ShareDialog from './ShareDialog.vue'
import ShortcutsHelp from './ShortcutsHelp.vue'
import Button from '@/components/ui/Button.vue'
import { Sheet, SheetContent, SheetDescription, SheetTitle } from '@/components/ui/sheet'
import CommandPalette from './CommandPalette.vue'
import type { PaletteItem } from '@/lib/palette'
import { useAuth } from '@/composables/useAuth'
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'
import { useInboxBadge } from '@/composables/useInboxBadge'
import { useItemIndex } from '@/composables/useItemIndex'
import { useProductivityPreferences } from '@/composables/useProductivityPreferences'
import { useShareDialog } from '@/composables/useShareDialog'
import { useShortcuts } from '@/composables/useShortcuts'
import { useTheme } from '@/composables/useTheme'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { useToast } from '@/composables/useToast'
import { WORKSPACE_CHANGED, useWorkspace } from '@/composables/useWorkspace'
import { locateList, useListLocation } from '@/composables/useListLocation'
import { itemParam } from '@/lib/locations'
import { isTypingTarget } from '@/lib/shortcuts'
import { pageHeading } from '@/lib/workspace'
import { api, createOrganizationItem, type Checklist } from '@/lib/api'
import type { AccessGrant } from '@/types/api'
import { useItemTemplates } from '@/composables/useItemTemplates'
import { useLiveRefresh, useLiveUpdates } from '@/composables/useLiveUpdates'
import {
  BASE_TASK_TYPE_NAME,
  defaultStatusFor,
  defaultTaskTypeName,
  typeChoices as mergeTypeChoices,
} from '@/lib/taskTypes'

const route = useRoute()
const router = useRouter()
const { user, logout, isAdmin } = useAuth()
const { preferences, isFavorite, toggleFavorite, remember } = useProductivityPreferences()
const menu = ref(false)
const profileOpen = ref(false)
const paletteOpen = ref(false)
const helpOpen = ref(false)
const workspace = useWorkspace()
const { currentListId } = useListLocation()
const isListRoute = computed(() => route.name === 'liste' || route.name === 'listes')
const listHref = (listId: string, query: Record<string, string> = {}) =>
  router.resolve(locateList(listId, query)).fullPath
const commandLists = workspace.lists
const { isDark: dark, toggleTheme: theme } = useTheme()
const toast = useToast()
const inbox = useInboxBadge()
const taskTypes = useTaskTypes()
const itemTemplates = useItemTemplates()
const itemIndex = useItemIndex((to) => void router.push(to))
// Le flux d'événements porte l'activité owner-scoped : il reste réservé aux administrateurs.
useLiveUpdates({
  enabled: () => isAdmin.value,
})
useLiveRefresh((event) => {
  if (event.resync || event.resource === 'workspace' || event.resource === 'list') {
    void workspace.load()
    itemIndex.invalidate()
  } else if (event.resource === 'item') {
    itemIndex.invalidate()
  }
  if (event.resync || event.resource === 'inbox' || event.resource === 'unknown')
    void inbox.refresh()
})
const links = [
  {
    to: '/listes',
    label: 'Espaces et listes',
    description: 'Votre navigation par listes',
    icon: ClipboardList,
  },
  {
    to: '/tableaux-de-bord',
    label: 'Tableaux de bord',
    description: 'Composer des indicateurs par liste',
    icon: BarChart3,
  },
  { to: '/', label: 'Accueil', description: 'Votre point de départ', icon: Home },
  { to: '/notifications', label: 'Inbox', description: 'Vos alertes', icon: Bell },
  {
    to: '/apps/github/pull-requests',
    label: 'GitHub : pull requests',
    description: 'Suivre le développement lié aux cartes',
    icon: GitPullRequest,
  },
  {
    to: '/apps/github/connecteur',
    label: 'GitHub : connecteur',
    description: 'Autorisation, dépôts, synchronisation',
    icon: GitPullRequest,
  },
  { to: '/apps', label: 'Apps', description: 'Ouvrir ou épingler une app', icon: LayoutGrid },
  {
    to: '/parametres',
    label: 'Paramètres',
    description: 'Préférences et compte',
    icon: SlidersHorizontal,
  },
] as const
/** Pages ouvertes aux utilisateurs non administrateurs ; l’administration reste réservée au propriétaire. */
const MEMBER_PAGES = new Set<string>(['/', '/listes', '/notifications'])
const navigationItems = computed<PaletteItem[]>(() =>
  links
    .filter(({ to }) => isAdmin.value || MEMBER_PAGES.has(to))
    .map(({ label, description, to }) => ({
      label,
      description,
      to,
      action: () => void router.push(to),
    })),
)
const actionItems = computed<PaletteItem[]>(() => [
  {
    label: 'Nouvel élément',
    description: 'Création express dans une liste',
    action: () => askNewItem(currentList.value),
  },
  { label: 'Changer de thème', description: 'Basculer clair / sombre', action: theme },
])
// La création d'un élément passe par une modale de création express, jamais par `window.prompt`.
const newItem = ref<{ listId?: string; type?: string } | null>(null)
const newItemBusy = ref(false)
const newItemError = ref('')
const newItemTypes = computed(() => mergeTypeChoices(taskTypes.all.value, []))
function askNewItem(list?: { id: string }, type?: string) {
  newItemError.value = ''
  void (async () => {
    await taskTypes.load()
    void itemTemplates.load()
    const requestedType = type?.trim()
    const baseTypeIsConfigured = taskTypes.active.value.some(
      (taskType) => taskType.name === BASE_TASK_TYPE_NAME,
    )
    const itemType =
      requestedType && (requestedType !== BASE_TASK_TYPE_NAME || baseTypeIsConfigured)
        ? requestedType
        : defaultTaskTypeName(taskTypes.active.value)
    newItem.value = { ...(list ? { listId: list.id } : {}), type: itemType }
  })()
}
async function submitNewItem(input: {
  listId: string
  type: string
  title: string
  description?: string
  status?: string
  checklists?: Checklist[]
}) {
  newItemBusy.value = true
  newItemError.value = ''
  try {
    let created = await createOrganizationItem(input.listId, input.type, input.title)
    // le statut par défaut du type, quand la liste le connaît
    // le statut d'un modèle l'emporte sur celui du type ; la description ne vient que d'un modèle
    const status =
      input.status ??
      defaultStatusFor(
        taskTypes.all.value,
        input.type,
        commandLists.value.find((list) => list.id === input.listId)?.statuses ?? [],
      )
    if (status || input.description || input.checklists?.length) {
      created = await api.saveOrganizationItem(created, {
        ...(status ? { status } : {}),
        ...(input.description ? { description: input.description } : {}),
        ...(input.checklists?.length ? { checklists: input.checklists } : {}),
      })
    }
    newItem.value = null
    window.dispatchEvent(new Event(WORKSPACE_CHANGED))
    itemIndex.invalidate()
    await router.push(locateList(input.listId, { item: itemParam(created) }))
    toast.success('Élément créé.')
  } catch {
    newItemError.value = 'Impossible d’ajouter cet élément. Réessayez.'
  } finally {
    newItemBusy.value = false
  }
}
const listCommandItems = computed<PaletteItem[]>(() =>
  commandLists.value.flatMap((list) =>
    (list.commands ?? [])
      .filter((command) => !command.archived)
      .map((command) => ({
        label: command.label,
        description: `${list.name}${command.shortcut ? ` · ${command.shortcut}` : ''}`,
        to:
          command.kind === 'open-list'
            ? listHref(list.id)
            : command.kind === 'create-item'
              ? listHref(list.id, { quick: 'create', type: command.itemType ?? '' })
              : command.kind === 'apply-view'
                ? listHref(list.id, { view: command.targetId ?? '' })
                : command.kind === 'open-dashboard'
                  ? `/tableaux-de-bord?id=${encodeURIComponent(command.targetId ?? '')}`
                  : undefined,
        action: () => {
          if (command.kind === 'open-list') void router.push(locateList(list.id))
          else if (command.kind === 'create-item') askNewItem(list, command.itemType)
          else if (command.kind === 'apply-view')
            void router.push(locateList(list.id, { view: command.targetId }))
          else if (command.kind === 'open-dashboard')
            void router.push({ path: '/tableaux-de-bord', query: { id: command.targetId } })
        },
      })),
  ),
)
const listNavigationItems = computed<PaletteItem[]>(() =>
  commandLists.value.map((list) => ({
    label: list.name,
    description: list.description || 'Ouvrir la liste',
    to: listHref(list.id),
    action: () => void router.push(locateList(list.id)),
  })),
)
const currentListActions = computed<PaletteItem[]>(() => {
  const list = isListRoute.value
    ? commandLists.value.find((item) => item.id === currentListId.value)
    : undefined
  if (!list) return []
  const favoritePath = `/listes?listId=${list.id}`
  return [
    {
      label: 'Créer un élément dans la liste actuelle',
      description: list.name,
      action: () => askNewItem(list),
    },
    {
      label: isFavorite(favoritePath)
        ? 'Retirer la liste des favoris'
        : 'Ajouter la liste aux favoris',
      description: list.name,
      action: () => toggleFavorite(favoritePath),
    },
  ]
})
const currentList = computed(() =>
  isListRoute.value
    ? commandLists.value.find((item) => item.id === currentListId.value)
    : undefined,
)
// Types, modèles et récurrences vivent dans l'espace de la liste ouverte (sinon le premier espace).
watch(
  [() => currentList.value?.spaceId, () => workspace.spaces.value],
  ([spaceId, spaces]) =>
    setActiveWorkspace(spaceId || spaces.find((space) => !space.archivedAt)?.id),
  { immediate: true },
)
/** Clé des favoris de la liste ouverte (adresse historique, conservée pour les favoris existants). */
const currentPath = computed(() =>
  currentList.value ? `/listes?listId=${currentList.value.id}` : '',
)
/** Listes où l'on peut ajouter un élément : toutes pour un administrateur, celles partagées en modification pour un membre. */
const creatableLists = computed(() =>
  commandLists.value.filter(
    (list) => !list.id.startsWith('system:') && (!list.access || list.access === 'edit'),
  ),
)
const canCreate = computed(() => creatableLists.value.length > 0)
const shareDialog = useShareDialog()
function shareCurrentList() {
  const list = currentList.value
  if (list) shareDialog.open({ level: 'list', id: list.id, name: list.name })
}
// Les grants effectifs incluent ceux hérités de l’espace ou du dossier. Seul un
// administrateur peut les lister ; un membre voit uniquement son propre avatar.
const household = useHouseholdMembers()
const listGrants = ref<AccessGrant[]>([])
const grantsListId = ref('')
let grantsRequest = 0
watch(
  [() => isAdmin.value, () => currentList.value?.id],
  ([admin, listId]) => {
    const request = ++grantsRequest
    grantsListId.value = ''
    listGrants.value = []
    if (!admin || !listId) return
    void api
      .accessGrants({ level: 'list', resourceId: listId })
      .then((grants) => {
        if (request !== grantsRequest) return
        listGrants.value = grants
        grantsListId.value = listId
      })
      .catch(() => {
        // En cas d'échec, ne pas afficher les membres sans accès vérifié.
      })
  },
  { immediate: true },
)
const people = computed(() => {
  const self = user.value
  const listId = currentList.value?.id
  const verifiedGrantIds = new Set(
    grantsListId.value === listId
      ? listGrants.value.filter((grant) => !grant.archivedAt).map((grant) => grant.memberId)
      : [],
  )
  const accessibleMembers = household.members.value.filter(
    (member) =>
      member.status === 'active' &&
      !member.archivedAt &&
      (isAdmin.value
        ? member.role === 'owner' || member.role === 'admin' || verifiedGrantIds.has(member.id)
        : member.email === self?.email),
  )
  if (accessibleMembers.length)
    return accessibleMembers.map((member) => ({
      name: member.name,
      ...(member.picture ? { src: member.picture } : {}),
    }))
  return self ? [{ name: self.name, ...(self.picture ? { src: self.picture } : {}) }] : []
})
const shareLink = computed(() =>
  currentList.value
    ? new URL(listHref(currentList.value.id), window.location.origin).toString()
    : '',
)
async function copyShareLink() {
  try {
    await navigator.clipboard.writeText(shareLink.value)
    toast.success('Lien copié.')
  } catch {
    toast.info(shareLink.value)
  }
}
const paletteActions = computed(() => [
  ...actionItems.value,
  ...listCommandItems.value,
  ...currentListActions.value,
])
const pageTitles = Object.fromEntries(links.map((link) => [link.to, link.label]))
const heading = computed(() =>
  pageHeading(
    isListRoute.value ? '/listes' : route.path,
    isListRoute.value ? currentListId.value : '',
    workspace.tree.value,
    pageTitles,
  ),
)
const title = computed(() => heading.value.title)
const breadcrumbs = computed(() => heading.value.crumbs)
watch(
  title,
  (value) => {
    document.title = value === 'Girdra' ? 'Girdra' : `${value} — Girdra`
  },
  { immediate: true },
)
async function signOut() {
  await logout()
  await router.push('/connexion')
}
function savePreferences() {
  localStorage.setItem('girdra-productivity-preferences', JSON.stringify(preferences.value))
}
watch(() => preferences.value.shortcutsEnabled, savePreferences)
function toggleSidebar() {
  preferences.value.sidebarCollapsed = !preferences.value.sidebarCollapsed
  savePreferences()
}
async function openPalette() {
  await refreshCommandLists()
  paletteOpen.value = true
  void itemIndex.ensure(commandLists.value)
}
const refreshCommandLists = () => workspace.load()
/** Raccourcis choisis par l'utilisateur dans les commandes de ses listes (hors saisie). */
function onListCommandKey(event: KeyboardEvent) {
  if (!preferences.value.shortcutsEnabled || event.defaultPrevented) return
  if (isTypingTarget(event.target)) return
  const key = [
    event.ctrlKey ? 'ctrl' : '',
    event.metaKey ? 'meta' : '',
    event.altKey ? 'alt' : '',
    event.shiftKey ? 'shift' : '',
    event.key.toLowerCase(),
  ]
    .filter(Boolean)
    .join('+')
  const shortcut = listCommandItems.value.find((item) =>
    item.description?.toLowerCase().includes(`· ${key}`),
  )
  if (shortcut) {
    event.preventDefault()
    shortcut.action?.()
  }
}
const openNewItem = () => {
  if (canCreate.value && !newItem.value) askNewItem(currentList.value)
}
useShortcuts(
  () => ({
    palette: () => (paletteOpen.value ? (paletteOpen.value = false) : void openPalette()),
    help: () => (helpOpen.value = true),
    'new-item': openNewItem,
    'new-item-anywhere': openNewItem,
    'go-inbox': () => void router.push('/notifications'),
    'go-home': () => void router.push('/'),
  }),
  () => preferences.value.shortcutsEnabled,
)
const helpCommands = computed(() =>
  listCommandItems.value
    .filter((item) => item.description?.includes(' · '))
    .map((item) => ({ label: item.label, shortcut: item.description!.split(' · ').at(-1)! })),
)
watch(
  () => route.path,
  (path) => {
    remember(path)
    menu.value = false
    void inbox.refresh()
  },
  { immediate: true },
)
onMounted(() => {
  void household.load()
  window.addEventListener('keydown', onListCommandKey)
  void refreshCommandLists()
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onListCommandKey)
})
</script>

<template>
  <div class="min-h-screen bg-background">
    <aside
      class="fixed inset-y-0 left-0 z-40 hidden border-r border-sidebar-border bg-sidebar transition-[width] lg:block"
      :style="{
        width: preferences.sidebarCollapsed
          ? 'var(--size-sidebar-collapsed)'
          : 'var(--size-sidebar)',
      }"
    >
      <AppSidebar
        :collapsed="preferences.sidebarCollapsed"
        :unread="inbox.count.value"
        :user="user"
        :dark="dark"
        :can-create="canCreate"
        @toggle="toggleSidebar"
        @search="openPalette"
        @sign-out="signOut"
        @profile="profileOpen = true"
        @create="askNewItem(currentList)"
        @help="helpOpen = true"
        @theme="theme"
      />
    </aside>
    <Sheet v-model:open="menu">
      <SheetContent
        side="left"
        class="w-(--size-sidebar) max-w-[85vw] gap-0 border-sidebar-border bg-sidebar p-0 lg:hidden"
      >
        <SheetTitle class="sr-only">Menu principal</SheetTitle>
        <SheetDescription class="sr-only">
          Navigation entre vos espaces, dossiers et listes.
        </SheetDescription>
        <AppSidebar
          :collapsed="false"
          :unread="inbox.count.value"
          :user="user"
          :rail="false"
          @toggle="toggleSidebar"
          @navigate="menu = false"
          @search="((menu = false), openPalette())"
          @sign-out="signOut"
          @profile="((menu = false), (profileOpen = true))"
        />
      </SheetContent>
    </Sheet>
    <ProfileDrawer v-model:open="profileOpen" :user="user" @sign-out="signOut" />
    <main
      :style="{
        '--shell-offset': preferences.sidebarCollapsed
          ? 'var(--size-sidebar-collapsed)'
          : 'var(--size-sidebar)',
      }"
      class="lg:pl-(--shell-offset)"
    >
      <AppTopbar
        :title="title"
        :crumbs="breadcrumbs"
        :sidebar-collapsed="preferences.sidebarCollapsed"
        :search-lists="commandLists"
        :search-folders="workspace.folders.value"
        :search-spaces="workspace.spaces.value"
        :search-items="navigationItems"
        :dark="dark"
        :list="currentList"
        :favorite="currentList ? isFavorite(currentPath) : false"
        :people="people"
        :link="shareLink"
        :can-create="canCreate"
        :can-share="isAdmin && !currentList?.id.startsWith('system:')"
        @share="shareCurrentList"
        @open-menu="menu = true"
        @toggle-sidebar="toggleSidebar"
        @open-palette="openPalette"
        @open-help="helpOpen = true"
        @toggle-theme="theme"
        @toggle-favorite="toggleFavorite(currentPath)"
        @copy-link="copyShareLink"
        @new-item="askNewItem(currentList)"
        @open-profile="profileOpen = true"
      />
      <div
        class="w-full space-y-4 px-4 pt-3 pb-[calc(7rem+env(safe-area-inset-bottom))] sm:px-6 sm:pb-28 lg:px-6"
      >
        <!-- Le cache hors ligne chiffré appartient au propriétaire : un membre n'en a pas. -->
        <OfflineStatus v-if="isAdmin" />
        <slot />
      </div>
    </main>
    <MobileNav
      :unread="inbox.count.value"
      :can-create="canCreate"
      @open-menu="menu = true"
      @open-palette="openPalette"
      @new-item="askNewItem(currentList)"
    />
    <NewItemDialog
      :open="newItem !== null"
      :lists="creatableLists"
      :list-id="newItem?.listId"
      :type="newItem?.type"
      :types="newItemTypes"
      :templates="itemTemplates.active.value"
      :busy="newItemBusy"
      :error="newItemError"
      @close="newItem = null"
      @submit="submitNewItem"
    />
    <CommandPalette
      :open="paletteOpen"
      :navigation="navigationItems"
      :actions="paletteActions"
      :lists="listNavigationItems"
      :items="itemIndex.items.value"
      :loading-items="itemIndex.loading.value"
      @close="paletteOpen = false"
    />
    <ShortcutsHelp
      v-model:enabled="preferences.shortcutsEnabled"
      :open="helpOpen"
      :list-commands="helpCommands"
      @close="helpOpen = false"
    />
    <ShareDialog v-if="isAdmin" />
  </div>
</template>
