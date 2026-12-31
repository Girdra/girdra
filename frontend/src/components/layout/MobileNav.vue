<script setup lang="ts">
import { Inbox, List, Plus, Search, UserRound } from '@lucide/vue'
import { useRoute } from 'vue-router'
import { cn } from '@/lib/utils'

/**
 * Navigation du pouce sur téléphone : Listes (le tiroir des espaces), Inbox, Recherche et Moi,
 * avec un bouton flottant de création au-dessus. Masquée dès que la barre latérale s'affiche.
 */
defineProps<{ unread: number; canCreate: boolean }>()
const emit = defineEmits<{ openMenu: []; openPalette: []; newItem: [] }>()
const route = useRoute()
const item =
  'relative flex min-h-14 flex-col items-center justify-center gap-0.5 text-fg-secondary focus-visible:shadow-focus focus-visible:outline-none aria-[current=page]:text-fg-brand'
</script>

<template>
  <div class="lg:hidden">
    <button
      v-if="canCreate"
      type="button"
      data-wide
      class="fixed right-4 bottom-[calc(4.5rem+env(safe-area-inset-bottom))] z-30 grid size-14 place-items-center rounded-full bg-brand text-fg-on-brand shadow-lg hover:bg-brand-hover focus-visible:shadow-focus focus-visible:outline-none"
      aria-label="Nouvel élément"
      @click="emit('newItem')"
    >
      <Plus class="size-6" aria-hidden="true" />
    </button>
    <nav
      aria-label="Navigation mobile"
      class="fixed inset-x-0 bottom-0 z-30 grid grid-cols-4 border-t border-line-subtle bg-background pb-[env(safe-area-inset-bottom)]"
    >
      <button type="button" data-wide :class="item" @click="emit('openMenu')">
        <List class="size-5" aria-hidden="true" />
        <span class="ds-caption">Listes</span>
      </button>
      <RouterLink
        to="/notifications"
        :class="item"
        :aria-current="route.path === '/notifications' ? 'page' : undefined"
      >
        <span class="relative">
          <Inbox class="size-5" aria-hidden="true" />
          <span
            v-if="unread"
            aria-hidden="true"
            class="ds-caption absolute -top-1.5 -right-2.5 min-w-4 rounded-full bg-brand px-1 text-center text-[0.625rem] leading-4 text-fg-on-brand"
            >{{ unread > 99 ? '99+' : unread }}</span
          >
        </span>
        <span class="ds-caption"
          >Inbox<span v-if="unread" class="sr-only"> ({{ unread }} non lues)</span></span
        >
      </RouterLink>
      <button
        type="button"
        data-wide
        :class="item"
        aria-label="Recherche : ouvrir la palette de commandes"
        @click="emit('openPalette')"
      >
        <Search class="size-5" aria-hidden="true" />
        <span class="ds-caption">Recherche</span>
      </button>
      <RouterLink
        to="/parametres"
        :class="cn(item)"
        :aria-current="route.path.startsWith('/parametres') ? 'page' : undefined"
      >
        <UserRound class="size-5" aria-hidden="true" />
        <span class="ds-caption">Moi</span>
      </RouterLink>
    </nav>
  </div>
</template>
