<script setup lang="ts">
import { computed } from 'vue'
import {
  Archive,
  ChevronsLeft,
  ChevronsRight,
  HelpCircle,
  LayoutGrid,
  Home,
  Inbox,
  LayoutDashboard,
  LogOut,
  Moon,
  Plus,
  Search,
  Sun,
} from '@/components/icons'
import CountBadge from '@/components/ds/CountBadge.vue'
import Kbd from '@/components/ds/Kbd.vue'
import { useAppPins } from '@/composables/useAppPins'
import { useAuth } from '@/composables/useAuth'
import { shortcutText } from '@/lib/shortcuts'
import { cn } from '@/lib/utils'
import AppsMenu from './AppsMenu.vue'
import WorkspaceTree from './WorkspaceTree.vue'
import './workspace-tree.css'
import { t } from '@/i18n'

/**
 * Two-column sidebar: an icon rail on the left (create, search, Apps menu and pinned apps, help,
 * theme, profile, sign out) and a panel (brand, search, main destinations, Space → Folder → List
 * tree). When folded, only the rail remains and also carries the main destinations. The panel comes
 * before the rail in the DOM (tab order: brand, search, navigation), the rail is placed on the left
 * with `order-first`.
 */
withDefaults(
  defineProps<{
    collapsed: boolean
    unread: number
    user: { name?: string; email?: string; picture?: string } | null
    dark?: boolean
    canCreate?: boolean
    /** Mobile drawer: without a rail, help and theme stay in the top bar. */
    rail?: boolean
  }>(),
  { dark: false, canCreate: false, rail: true },
)
const emit = defineEmits<{
  toggle: []
  navigate: []
  search: []
  signOut: []
  profile: []
  create: []
  help: []
  theme: []
}>()

const ALL_NAV = [
  { to: '/', label: t('nav.home.title'), icon: Home, member: true },
  { to: '/notifications', label: t('nav.inbox.title'), icon: Inbox, member: true },
  {
    to: '/dashboards',
    label: t('nav.dashboards.title'),
    icon: LayoutDashboard,
    member: false,
  },
  { to: '/archive', label: t('nav.archive.title'), icon: Archive, member: false },
] as const
// A member who is not an administrator only sees what is shared with them: no dashboards, archive
// or apps.
const { isAdmin } = useAuth()
const NAV = computed(() => ALL_NAV.filter((entry) => isAdmin.value || entry.member))

const pins = useAppPins()

const railButton =
  'relative grid size-8 shrink-0 place-items-center rounded-lg text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none'

function hideBrokenAvatar(event: Event) {
  ;(event.target as HTMLImageElement).remove()
}
</script>

<template>
  <div class="flex h-full min-h-0">
    <!-- Panel: hidden when the bar is folded. -->
    <div
      v-if="!collapsed"
      class="relative flex min-h-0 min-w-0 flex-1 flex-col border-sidebar-border bg-sidebar"
      :class="rail && 'border-l'"
    >
      <div class="flex h-12 shrink-0 items-center gap-1 pr-10 pl-3">
        <RouterLink
          to="/"
          class="flex min-w-0 flex-1 items-center gap-2 rounded-lg focus-visible:shadow-focus focus-visible:outline-none"
          @click="emit('navigate')"
        >
          <span
            class="ds-caption grid size-6 shrink-0 place-items-center rounded-md bg-brand font-semibold text-fg-on-brand"
            aria-hidden="true"
            >G</span
          >
          <span class="min-w-0">
            <strong class="ds-body-sm-strong block truncate leading-4">Girdra</strong>
            <small class="block truncate text-[0.6875rem] leading-3 text-fg-tertiary">{{
              t('nav.tagline')
            }}</small>
          </span>
        </RouterLink>
      </div>

      <div class="shrink-0 px-3 pb-2">
        <button
          type="button"
          aria-keyshortcuts="Control+K Meta+K"
          class="ds-body-sm flex h-7 w-full items-center gap-2 rounded-md bg-hover px-2 text-left text-fg-secondary hover:bg-pressed focus-visible:shadow-focus focus-visible:outline-none"
          @click="emit('search')"
        >
          <Search class="size-3.5 shrink-0" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate">{{ t('nav.search.placeholder') }}</span>
          <Kbd aria-hidden="true">{{ shortcutText('palette') }}</Kbd>
        </button>
      </div>

      <nav :aria-label="t('nav.main')" class="shrink-0 px-2 pb-1">
        <ul class="grid gap-px">
          <li v-for="entry in NAV" :key="entry.to">
            <RouterLink
              :to="entry.to"
              class="ds-body-sm flex h-7 items-center gap-2 rounded-md px-2 text-fg-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
              active-class="bg-selected font-medium text-fg-brand"
              exact-active-class="bg-selected font-medium text-fg-brand"
              @click="emit('navigate')"
            >
              <component :is="entry.icon" class="size-4 shrink-0" aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate">{{ entry.label }}</span>
              <CountBadge
                v-if="entry.to === '/notifications'"
                :count="unread"
                tone="red"
                :aria-label="t('nav.unread', { count: unread })"
              />
            </RouterLink>
          </li>
        </ul>
      </nav>
      <!-- Mobile drawer: no rail, the pinned apps and the catalog stay in the panel. -->
      <nav v-if="!rail && isAdmin" :aria-label="t('nav.apps.title')" class="shrink-0 px-2 pb-1">
        <ul class="grid gap-px">
          <li v-for="app in pins.apps.value" :key="app.id">
            <RouterLink
              :to="app.to"
              class="ds-body-sm flex h-7 items-center gap-2 rounded-md px-2 text-fg-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
              active-class="bg-selected font-medium text-fg-brand"
              @click="emit('navigate')"
            >
              <component :is="app.icon" class="size-4 shrink-0" aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate">{{ app.name }}</span>
            </RouterLink>
          </li>
          <li>
            <RouterLink
              to="/apps"
              class="ds-body-sm flex h-7 items-center gap-2 rounded-md px-2 text-fg-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
              exact-active-class="bg-selected font-medium text-fg-brand"
              @click="emit('navigate')"
            >
              <LayoutGrid class="size-4 shrink-0" aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate">{{ t('nav.apps.title') }}</span>
            </RouterLink>
          </li>
        </ul>
      </nav>
      <div class="mx-3 my-1 h-px shrink-0 bg-sidebar-border" aria-hidden="true" />

      <div class="-mx-1 min-h-0 flex-1 overflow-y-auto px-2 pb-2">
        <WorkspaceTree @navigate="emit('navigate')" />
      </div>

      <!--
        After the tree in the DOM (tab order: brand, search, navigation), shown at the top right.
      -->
      <button
        type="button"
        class="absolute top-2.5 right-2 hidden size-7 shrink-0 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none lg:grid"
        :aria-label="t('nav.sidebar.collapseLabel')"
        :title="t('common.collapse')"
        @click="emit('toggle')"
      >
        <ChevronsLeft class="size-4" aria-hidden="true" />
      </button>
      <!-- Mobile drawer: no rail, the profile and the sign out button stay at the bottom. -->
      <div v-if="!rail" class="flex shrink-0 items-center gap-2 border-t border-sidebar-border p-2">
        <button
          type="button"
          data-testid="open-profile"
          class="flex min-w-0 flex-1 items-center gap-2 rounded-md p-1 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
          @click="emit('profile')"
        >
          <span
            class="ds-caption relative grid size-7 shrink-0 place-items-center overflow-hidden rounded-full bg-tag-brand text-tag-brand-fg"
          >
            <span aria-hidden="true">{{ user?.name?.charAt(0).toUpperCase() }}</span>
            <img
              v-if="user?.picture"
              :src="user.picture"
              :alt="t('nav.profile.photo', { name: user.name })"
              referrerpolicy="no-referrer"
              class="absolute inset-0 size-full object-cover"
              @error="hideBrokenAvatar"
            />
          </span>
          <span class="min-w-0 flex-1">
            <span class="ds-body-sm-strong block truncate">{{ user?.name }}</span>
            <span class="ds-caption block truncate text-fg-tertiary">{{ user?.email }}</span>
          </span>
          <span class="sr-only">{{ t('nav.profile.title') }}</span>
        </button>
        <button
          type="button"
          :class="railButton"
          :aria-label="t('nav.signOut')"
          :title="t('nav.signOut')"
          @click="emit('signOut')"
        >
          <LogOut class="size-4" aria-hidden="true" />
        </button>
      </div>
    </div>

    <!-- Icon rail, always on the left. -->
    <div
      v-if="rail || collapsed"
      class="order-first flex w-(--size-sidebar-collapsed) shrink-0 flex-col items-center gap-1 bg-(--color-bg-rail) py-2"
    >
      <RouterLink
        v-if="collapsed"
        to="/"
        :aria-label="t('nav.homeLink')"
        class="ds-caption mb-1 grid size-8 place-items-center rounded-lg bg-brand font-semibold text-fg-on-brand focus-visible:shadow-focus focus-visible:outline-none"
        @click="emit('navigate')"
        ><span aria-hidden="true">G</span></RouterLink
      >
      <button
        v-if="canCreate"
        type="button"
        :class="cn(railButton, 'bg-surface shadow-xs')"
        :aria-label="t('nav.createItem')"
        :title="t('nav.createItem')"
        @click="emit('create')"
      >
        <Plus class="size-4" aria-hidden="true" />
      </button>
      <button
        v-if="collapsed"
        type="button"
        :class="railButton"
        aria-keyshortcuts="Control+K Meta+K"
        :aria-label="t('nav.search.placeholder')"
        :title="t('nav.search.withShortcut', { shortcut: shortcutText('palette') })"
        @click="emit('search')"
      >
        <Search class="size-4" aria-hidden="true" />
      </button>

      <nav v-if="collapsed" :aria-label="t('nav.main')" class="mt-1">
        <ul class="grid gap-1">
          <li v-for="entry in NAV" :key="entry.to">
            <RouterLink
              :to="entry.to"
              :aria-label="entry.label"
              :title="entry.label"
              :class="railButton"
              active-class="bg-selected text-fg-brand"
              exact-active-class="bg-selected text-fg-brand"
              @click="emit('navigate')"
            >
              <component :is="entry.icon" class="size-4" aria-hidden="true" />
              <span
                v-if="entry.to === '/notifications' && unread"
                class="absolute top-1 right-1 size-2 rounded-full bg-tag-red-solid"
                aria-hidden="true"
              />
              <span v-if="entry.to === '/notifications' && unread" class="sr-only">{{
                t('nav.unread', { count: unread })
              }}</span>
            </RouterLink>
          </li>
        </ul>
      </nav>

      <div class="my-1 h-px w-5 bg-sidebar-border" aria-hidden="true" />
      <AppsMenu v-if="isAdmin" :trigger-class="railButton" @navigate="emit('navigate')" />
      <nav v-if="isAdmin && pins.apps.value.length" :aria-label="t('nav.pinnedApps')">
        <ul class="grid gap-1">
          <li v-for="app in pins.apps.value" :key="app.id">
            <RouterLink
              :to="app.to"
              :aria-label="app.name"
              :title="app.name"
              :class="railButton"
              active-class="bg-selected text-fg-brand"
              data-testid="pinned-app"
              @click="emit('navigate')"
            >
              <component :is="app.icon" class="size-4" aria-hidden="true" />
            </RouterLink>
          </li>
        </ul>
      </nav>

      <div class="flex-1" />

      <template v-if="rail">
        <button
          type="button"
          :class="cn(railButton, 'hidden lg:grid')"
          :aria-label="t('nav.shortcuts')"
          :title="t('nav.shortcuts')"
          @click="emit('help')"
        >
          <HelpCircle class="size-4" aria-hidden="true" />
        </button>
        <button
          type="button"
          :class="cn(railButton, 'hidden lg:grid')"
          :aria-label="dark ? t('nav.theme.useLight') : t('nav.theme.useDark')"
          :title="dark ? t('nav.theme.light') : t('nav.theme.dark')"
          @click="emit('theme')"
        >
          <Sun v-if="dark" class="size-4" aria-hidden="true" />
          <Moon v-else class="size-4" aria-hidden="true" />
        </button>
        <button
          type="button"
          :class="railButton"
          :aria-label="t('nav.signOut')"
          :title="t('nav.signOut')"
          @click="emit('signOut')"
        >
          <LogOut class="size-4" aria-hidden="true" />
        </button>
        <button
          type="button"
          data-testid="open-profile"
          class="mt-1 rounded-full focus-visible:shadow-focus focus-visible:outline-none"
          :title="user?.name"
          @click="emit('profile')"
        >
          <span
            class="ds-caption relative grid size-8 place-items-center overflow-hidden rounded-full bg-tag-brand text-tag-brand-fg"
          >
            <span aria-hidden="true">{{ user?.name?.charAt(0).toUpperCase() }}</span>
            <img
              v-if="user?.picture"
              :src="user.picture"
              :alt="t('nav.profile.photo', { name: user.name })"
              referrerpolicy="no-referrer"
              class="absolute inset-0 size-full object-cover"
              @error="hideBrokenAvatar"
            />
          </span>
          <span class="sr-only">{{ t('nav.profile.titleNamed', { name: user?.name }) }}</span>
        </button>
      </template>
      <button
        v-if="collapsed"
        type="button"
        :class="cn(railButton, 'hidden lg:grid')"
        :aria-label="t('nav.sidebar.expandLabel')"
        :title="t('common.expand')"
        @click="emit('toggle')"
      >
        <ChevronsRight class="size-4" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>
