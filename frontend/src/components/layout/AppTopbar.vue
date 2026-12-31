<script setup lang="ts">
import { computed } from 'vue'
import { HelpCircle, Link2, Menu, Moon, PanelLeft, Plus, Star, Sun, UserPlus } from '@lucide/vue'
import AvatarStack from '@/components/ds/AvatarStack.vue'
import Kbd from '@/components/ds/Kbd.vue'
import Button from '@/components/ui/Button.vue'
import Popover from '@/components/ui/Popover.vue'
import type { Person } from '@/lib/people'
import { shortcutText } from '@/lib/shortcuts'
import { cn } from '@/lib/utils'
import { useAppVersions } from '@/composables/useAppVersions'
import GlobalSearch from './GlobalSearch.vue'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'
import type { PaletteItem } from '@/lib/palette'

type Crumb = { label: string; to?: string }

/**
 * Barre supérieure : fil d'Ariane, actions de la liste courante (favori, membres, partage),
 * création d'un élément, recherche, aide et thème.
 */
const props = defineProps<{
  title: string
  crumbs: Crumb[]
  sidebarCollapsed: boolean
  searchLists: Pick<OrganizationList, 'id' | 'name' | 'statuses' | 'folderId' | 'archivedAt'>[]
  searchFolders: OrganizationFolder[]
  searchSpaces: OrganizationSpace[]
  searchItems: PaletteItem[]
  dark: boolean
  /** Liste courante ; absente hors d'une liste. */
  list?: { name: string; visibility: 'private' | 'shared'; sharedWith?: string[] }
  favorite: boolean
  people: Person[]
  link: string
  canCreate: boolean
  /** Administrateur : peut partager la liste avec un utilisateur. */
  canShare?: boolean
}>()
const emit = defineEmits<{
  openMenu: []
  toggleSidebar: []
  openPalette: []
  openHelp: []
  toggleTheme: []
  toggleFavorite: []
  copyLink: []
  newItem: []
  openProfile: []
  share: []
}>()

const versions = useAppVersions()

const visibility = computed(() =>
  props.list?.visibility === 'shared'
    ? `Partagée avec ${props.list.sharedWith?.length ?? 0} personne(s)`
    : 'Personnelle : visible par vous seul',
)
const iconButton =
  'grid size-7 shrink-0 place-items-center rounded-lg text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none'
</script>

<template>
  <header
    class="sticky top-0 z-20 flex min-h-11 items-center justify-between gap-3 border-b border-line-subtle bg-surface/95 px-3 py-1 backdrop-blur sm:px-4"
  >
    <div class="flex min-w-0 items-center gap-2">
      <button
        type="button"
        :class="cn(iconButton, 'lg:hidden')"
        aria-label="Ouvrir le menu"
        @click="emit('openMenu')"
      >
        <Menu class="size-4" aria-hidden="true" />
      </button>
      <button
        type="button"
        :class="cn(iconButton, 'hidden lg:grid')"
        :aria-label="sidebarCollapsed ? 'Déplier la barre latérale' : 'Replier la barre latérale'"
        @click="emit('toggleSidebar')"
      >
        <PanelLeft class="size-4" aria-hidden="true" />
      </button>
      <!-- Emplacement sur une ligne, comme ClickUp : Espace / Dossier / Liste (titre de la page). -->
      <div class="flex min-w-0 items-center gap-1">
        <nav
          v-if="crumbs.length"
          aria-label="Fil d’Ariane"
          class="ds-body-sm hidden min-w-0 items-center gap-1 text-fg-secondary sm:flex"
        >
          <template v-for="(crumb, index) in crumbs" :key="`${index}-${crumb.label}`">
            <RouterLink
              v-if="crumb.to"
              :to="crumb.to"
              class="max-w-40 truncate rounded px-1 whitespace-nowrap hover:bg-hover hover:text-foreground"
              >{{ crumb.label }}</RouterLink
            >
            <span v-else class="max-w-40 truncate px-1">{{ crumb.label }}</span>
            <span aria-hidden="true" class="text-fg-disabled">/</span>
          </template>
        </nav>
        <h1 class="ds-body-sm-strong truncate px-1" :title="title">{{ title }}</h1>
      </div>
      <template v-if="list">
        <button
          type="button"
          :class="cn(iconButton, favorite && 'text-fg-warning')"
          :aria-label="favorite ? 'Retirer la liste des favoris' : 'Ajouter la liste aux favoris'"
          :aria-pressed="favorite"
          @click="emit('toggleFavorite')"
        >
          <Star class="size-4" :fill="favorite ? 'currentColor' : 'none'" aria-hidden="true" />
        </button>
        <AvatarStack :people="people" class="hidden sm:inline-flex" />
        <Popover label="Partager" trigger-class="hidden sm:inline-flex" align="start">
          <template #trigger><Link2 class="size-3.5" aria-hidden="true" />Partager</template>
          <div class="grid w-72 max-w-full gap-2">
            <p class="ds-body-sm-strong">Partager « {{ list.name }} »</p>
            <p class="ds-caption text-fg-secondary">{{ visibility }}</p>
            <input
              readonly
              :value="link"
              aria-label="Lien de la liste"
              class="ds-body-sm h-8 w-full min-w-0 rounded-md border border-line-input bg-surface px-2"
              @focus="($event.target as HTMLInputElement).select()"
            />
            <Button size="sm" variant="outline" @click="emit('copyLink')">Copier le lien</Button>
            <Button v-if="canShare" size="sm" @click="emit('share')">
              <UserPlus class="size-4" aria-hidden="true" />Partager avec un utilisateur…
            </Button>
          </div>
        </Popover>
      </template>
    </div>

    <div class="flex shrink-0 items-center gap-1">
      <button
        type="button"
        data-testid="topbar-version"
        class="ds-caption hidden h-8 shrink-0 items-center gap-1.5 rounded-lg px-2 font-mono text-fg-tertiary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none sm:inline-flex"
        :aria-label="`Version ${versions.front}. Ouvrir le profil et les versions`"
        :title="
          versions.mismatch.value
            ? `Front ${versions.front} ≠ API ${versions.api.value}`
            : 'Version du front'
        "
        @click="emit('openProfile')"
      >
        <span
          v-if="versions.mismatch.value"
          class="size-1.5 rounded-full bg-fg-warning"
          aria-hidden="true"
        />{{ versions.front.split('+')[0] }}
      </button>
      <GlobalSearch
        :lists="searchLists"
        :folders="searchFolders"
        :spaces="searchSpaces"
        :items="searchItems"
      />
      <Button
        v-if="canCreate"
        size="sm"
        class="hidden h-7 sm:inline-flex"
        aria-keyshortcuts="N"
        @click="emit('newItem')"
      >
        <Plus class="size-4" aria-hidden="true" />Nouvel élément<Kbd
          aria-hidden="true"
          class="border-white/40 bg-transparent text-fg-on-brand"
          >N</Kbd
        >
      </Button>
      <button
        type="button"
        :class="cn(iconButton, 'lg:hidden')"
        aria-label="Raccourcis clavier"
        @click="emit('openHelp')"
      >
        <HelpCircle class="size-4" aria-hidden="true" />
      </button>
      <button
        type="button"
        :class="cn(iconButton, 'lg:hidden')"
        :aria-label="dark ? 'Activer le thème clair' : 'Activer le thème sombre'"
        @click="emit('toggleTheme')"
      >
        <Sun v-if="dark" class="size-4" aria-hidden="true" />
        <Moon v-else class="size-4" aria-hidden="true" />
      </button>
    </div>
  </header>
</template>
