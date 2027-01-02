<script setup lang="ts">
import { Inbox, List, Plus, Search, UserRound } from '@/components/icons'
import { useRoute } from 'vue-router'
import { cn } from '@/lib/utils'
import { t } from '@/i18n'

/**
 * Thumb navigation on a phone: Lists (the drawer of spaces), Inbox, Search and Me, with a floating
 * creation button above. Hidden as soon as the sidebar is shown.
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
      :aria-label="t('nav.newItem.title')"
      @click="emit('newItem')"
    >
      <Plus class="size-6" aria-hidden="true" />
    </button>
    <nav
      :aria-label="t('nav.mobile')"
      class="fixed inset-x-0 bottom-0 z-30 grid grid-cols-4 border-t border-line-subtle bg-background pb-[env(safe-area-inset-bottom)]"
    >
      <button type="button" data-wide :class="item" @click="emit('openMenu')">
        <List class="size-5" aria-hidden="true" />
        <span class="ds-caption">{{ t('common.lists') }}</span>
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
          >{{ t('nav.inbox.title')
          }}<span v-if="unread" class="sr-only">
            {{ t('nav.unreadHint', { count: unread }) }}</span
          ></span
        >
      </RouterLink>
      <button
        type="button"
        data-wide
        :class="item"
        :aria-label="t('nav.search.openPalette')"
        @click="emit('openPalette')"
      >
        <Search class="size-5" aria-hidden="true" />
        <span class="ds-caption">{{ t('common.search') }}</span>
      </button>
      <RouterLink
        to="/settings"
        :class="cn(item)"
        :aria-current="route.path.startsWith('/settings') ? 'page' : undefined"
      >
        <UserRound class="size-5" aria-hidden="true" />
        <span class="ds-caption">{{ t('nav.me') }}</span>
      </RouterLink>
    </nav>
  </div>
</template>
