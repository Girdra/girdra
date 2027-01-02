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
} from '@/components/icons'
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
import { t } from '@/i18n'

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
const isListRoute = computed(() => route.name === 'list' || route.name === 'lists')
const listHref = (listId: string, query: Record<string, string> = {}) =>
  router.resolve(locateList(listId, query)).fullPath
const commandLists = workspace.lists
const { isDark: dark, toggleTheme: theme } = useTheme()
const toast = useToast()
const inbox = useInboxBadge()
const taskTypes = useTaskTypes()
const itemTemplates = useItemTemplates()
const itemIndex = useItemIndex((to) => void router.push(to))
// The event stream carries the owner-scoped activity: it stays reserved for administrators.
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
    to: '/lists',
    label: t('nav.lists.title'),
    description: t('nav.lists.hint'),
    icon: ClipboardList,
  },
  {
    to: '/dashboards',
    label: t('nav.dashboards.title'),
    description: t('nav.dashboards.hint'),
    icon: BarChart3,
  },
  { to: '/', label: t('nav.home.title'), description: t('nav.home.hint'), icon: Home },
  {
    to: '/notifications',
    label: t('nav.inbox.title'),
    description: t('nav.inbox.hint'),
    icon: Bell,
  },
  {
    to: '/apps/github/pull-requests',
    label: t('nav.pullRequests.title'),
    description: t('nav.pullRequests.hint'),
    icon: GitPullRequest,
  },
  {
    to: '/apps/github/connector',
    label: t('nav.githubConnector.title'),
    description: t('nav.githubConnector.hint'),
    icon: GitPullRequest,
  },
  { to: '/apps', label: t('nav.apps.title'), description: t('nav.apps.hint'), icon: LayoutGrid },
  {
    to: '/settings',
    label: t('nav.settings.title'),
    description: t('nav.settings.hint'),
    icon: SlidersHorizontal,
  },
] as const
/**
 * Pages open to members who are not administrators; administration stays reserved for the owner.
 */
const MEMBER_PAGES = new Set<string>(['/', '/lists', '/notifications'])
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
    label: t('nav.newItem.title'),
    description: t('nav.newItem.hint'),
    action: () => askNewItem(currentList.value),
  },
  { label: t('nav.theme.title'), description: t('nav.theme.hint'), action: theme },
])
// An item is created in a quick creation dialog, never with `window.prompt`.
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
    // the default status of the type, when the list knows it; the status of a template wins over
    // that of the type, and the description only comes from a template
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
    toast.success(t('item.created'))
  } catch {
    newItemError.value = t('item.addFailed')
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
                  ? `/dashboards?id=${encodeURIComponent(command.targetId ?? '')}`
                  : undefined,
        action: () => {
          if (command.kind === 'open-list') void router.push(locateList(list.id))
          else if (command.kind === 'create-item') askNewItem(list, command.itemType)
          else if (command.kind === 'apply-view')
            void router.push(locateList(list.id, { view: command.targetId }))
          else if (command.kind === 'open-dashboard')
            void router.push({ path: '/dashboards', query: { id: command.targetId } })
        },
      })),
  ),
)
const listNavigationItems = computed<PaletteItem[]>(() =>
  commandLists.value.map((list) => ({
    label: list.name,
    description: list.description || t('nav.openList'),
    to: listHref(list.id),
    action: () => void router.push(locateList(list.id)),
  })),
)
const currentListActions = computed<PaletteItem[]>(() => {
  const list = isListRoute.value
    ? commandLists.value.find((item) => item.id === currentListId.value)
    : undefined
  if (!list) return []
  const favoritePath = `/lists?listId=${list.id}`
  return [
    {
      label: t('nav.createInList'),
      description: list.name,
      action: () => askNewItem(list),
    },
    {
      label: isFavorite(favoritePath) ? t('nav.favorites.removeList') : t('nav.favorites.addList'),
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
// Types, templates and recurrences live in the space of the open list (otherwise the first space).
watch(
  [() => currentList.value?.spaceId, () => workspace.spaces.value],
  ([spaceId, spaces]) =>
    setActiveWorkspace(spaceId || spaces.find((space) => !space.archivedAt)?.id),
  { immediate: true },
)
/** Key of the favorites of the open list (historical address, kept for the existing favorites). */
const currentPath = computed(() =>
  currentList.value ? `/lists?listId=${currentList.value.id}` : '',
)
/**
 * Lists where an item can be added: all of them for an administrator, those shared for editing for
 * a member.
 */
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
// Effective grants include those inherited from the space or the folder. Only an administrator can
// list them; a member only sees their own avatar.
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
        // On failure, do not show members whose access is not verified.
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
    toast.success(t('common.linkCopied'))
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
    isListRoute.value ? '/lists' : route.path,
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
    document.title = value === 'Girdra' ? 'Girdra' : t('nav.documentTitle', { title: value })
  },
  { immediate: true },
)
async function signOut() {
  await logout()
  await router.push('/login')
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
/** Shortcuts chosen by the member in the commands of their lists (outside typing). */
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
        <SheetTitle class="sr-only">{{ t('nav.mainMenu') }}</SheetTitle>
        <SheetDescription class="sr-only">
          {{ t('nav.mainMenuHint') }}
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
        <!-- The encrypted offline cache belongs to the owner: a member does not have one. -->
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
