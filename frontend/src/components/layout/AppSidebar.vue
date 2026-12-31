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
} from '@lucide/vue'
import CountBadge from '@/components/ds/CountBadge.vue'
import Kbd from '@/components/ds/Kbd.vue'
import { useAppPins } from '@/composables/useAppPins'
import { useAuth } from '@/composables/useAuth'
import { shortcutText } from '@/lib/shortcuts'
import { cn } from '@/lib/utils'
import AppsMenu from './AppsMenu.vue'
import WorkspaceTree from './WorkspaceTree.vue'
import './workspace-tree.css'

/**
 * Barre latérale à deux colonnes, sur le modèle ClickUp :
 *   - un rail d'icônes à gauche (créer, rechercher, menu Apps et apps épinglées, aide, thème,
 *     profil, déconnexion) ;
 *   - un panneau (marque, recherche, destinations principales, arborescence Espace → Dossier → Liste).
 * Repliée, il ne reste que le rail, qui porte alors aussi les destinations principales.
 * Le panneau est avant le rail dans le DOM (ordre de tabulation : marque, recherche, navigation),
 * le rail est placé à gauche par `order-first`.
 */
withDefaults(
  defineProps<{
    collapsed: boolean
    unread: number
    user: { name?: string; email?: string; picture?: string } | null
    dark?: boolean
    canCreate?: boolean
    /** Tiroir mobile : sans rail, l'aide et le thème restent dans la barre du haut. */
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
  { to: '/', label: 'Accueil', icon: Home, member: true },
  { to: '/notifications', label: 'Inbox', icon: Inbox, member: true },
  { to: '/tableaux-de-bord', label: 'Tableaux de bord', icon: LayoutDashboard, member: false },
  { to: '/archives', label: 'Archives', icon: Archive, member: false },
] as const
// Un membre (hors administrateurs) ne voit que ce qui lui est partagé : ni tableaux, ni archives, ni apps.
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
    <!-- Panneau : masqué quand la barre est repliée. -->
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
            >H</span
          >
          <span class="min-w-0">
            <strong class="ds-body-sm-strong block truncate leading-4">Girdra</strong>
            <small class="block truncate text-[0.6875rem] leading-3 text-fg-tertiary"
              >Tâches et workspaces</small
            >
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
          <span class="min-w-0 flex-1 truncate">Rechercher ou commander</span>
          <Kbd aria-hidden="true">{{ shortcutText('palette') }}</Kbd>
        </button>
      </div>

      <nav aria-label="Navigation principale" class="shrink-0 px-2 pb-1">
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
                :aria-label="`${unread} non lues`"
              />
            </RouterLink>
          </li>
        </ul>
      </nav>
      <!-- Tiroir mobile : pas de rail, les apps épinglées et le catalogue restent dans le panneau. -->
      <nav v-if="!rail && isAdmin" aria-label="Apps" class="shrink-0 px-2 pb-1">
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
              <span class="min-w-0 flex-1 truncate">Apps</span>
            </RouterLink>
          </li>
        </ul>
      </nav>
      <div class="mx-3 my-1 h-px shrink-0 bg-sidebar-border" aria-hidden="true" />

      <div class="-mx-1 min-h-0 flex-1 overflow-y-auto px-2 pb-2">
        <WorkspaceTree @navigate="emit('navigate')" />
      </div>

      <!-- Dans le DOM après l'arbre (ordre de tabulation : marque, recherche, navigation), affiché en haut à droite. -->
      <button
        type="button"
        class="absolute top-2.5 right-2 hidden size-7 shrink-0 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none lg:grid"
        aria-label="Replier la barre latérale"
        title="Replier"
        @click="emit('toggle')"
      >
        <ChevronsLeft class="size-4" aria-hidden="true" />
      </button>
      <!-- Tiroir mobile : pas de rail, le profil et la déconnexion restent en pied. -->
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
              :alt="`Photo de profil de ${user.name}`"
              referrerpolicy="no-referrer"
              class="absolute inset-0 size-full object-cover"
              @error="hideBrokenAvatar"
            />
          </span>
          <span class="min-w-0 flex-1">
            <span class="ds-body-sm-strong block truncate">{{ user?.name }}</span>
            <span class="ds-caption block truncate text-fg-tertiary">{{ user?.email }}</span>
          </span>
          <span class="sr-only">Profil et versions</span>
        </button>
        <button
          type="button"
          :class="railButton"
          aria-label="Se déconnecter"
          title="Se déconnecter"
          @click="emit('signOut')"
        >
          <LogOut class="size-4" aria-hidden="true" />
        </button>
      </div>
    </div>

    <!-- Rail d'icônes, toujours à gauche. -->
    <div
      v-if="rail || collapsed"
      class="order-first flex w-(--size-sidebar-collapsed) shrink-0 flex-col items-center gap-1 bg-(--color-bg-rail) py-2"
    >
      <RouterLink
        v-if="collapsed"
        to="/"
        aria-label="Accueil Girdra"
        class="ds-caption mb-1 grid size-8 place-items-center rounded-lg bg-brand font-semibold text-fg-on-brand focus-visible:shadow-focus focus-visible:outline-none"
        @click="emit('navigate')"
        ><span aria-hidden="true">H</span></RouterLink
      >
      <button
        v-if="canCreate"
        type="button"
        :class="cn(railButton, 'bg-surface shadow-xs')"
        aria-label="Créer un élément"
        title="Créer un élément"
        @click="emit('create')"
      >
        <Plus class="size-4" aria-hidden="true" />
      </button>
      <button
        v-if="collapsed"
        type="button"
        :class="railButton"
        aria-keyshortcuts="Control+K Meta+K"
        aria-label="Rechercher ou commander"
        :title="`Rechercher ou commander (${shortcutText('palette')})`"
        @click="emit('search')"
      >
        <Search class="size-4" aria-hidden="true" />
      </button>

      <nav v-if="collapsed" aria-label="Navigation principale" class="mt-1">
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
              <span v-if="entry.to === '/notifications' && unread" class="sr-only"
                >{{ unread }} non lues</span
              >
            </RouterLink>
          </li>
        </ul>
      </nav>

      <div class="my-1 h-px w-5 bg-sidebar-border" aria-hidden="true" />
      <AppsMenu v-if="isAdmin" :trigger-class="railButton" @navigate="emit('navigate')" />
      <nav v-if="isAdmin && pins.apps.value.length" aria-label="Apps épinglées">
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
          aria-label="Raccourcis clavier"
          title="Raccourcis clavier"
          @click="emit('help')"
        >
          <HelpCircle class="size-4" aria-hidden="true" />
        </button>
        <button
          type="button"
          :class="cn(railButton, 'hidden lg:grid')"
          :aria-label="dark ? 'Activer le thème clair' : 'Activer le thème sombre'"
          :title="dark ? 'Thème clair' : 'Thème sombre'"
          @click="emit('theme')"
        >
          <Sun v-if="dark" class="size-4" aria-hidden="true" />
          <Moon v-else class="size-4" aria-hidden="true" />
        </button>
        <button
          type="button"
          :class="railButton"
          aria-label="Se déconnecter"
          title="Se déconnecter"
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
              :alt="`Photo de profil de ${user.name}`"
              referrerpolicy="no-referrer"
              class="absolute inset-0 size-full object-cover"
              @error="hideBrokenAvatar"
            />
          </span>
          <span class="sr-only">{{ user?.name }} — Profil et versions</span>
        </button>
      </template>
      <button
        v-if="collapsed"
        type="button"
        :class="cn(railButton, 'hidden lg:grid')"
        aria-label="Déplier la barre latérale"
        title="Déplier"
        @click="emit('toggle')"
      >
        <ChevronsRight class="size-4" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>
