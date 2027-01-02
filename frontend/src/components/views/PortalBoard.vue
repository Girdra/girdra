<script setup lang="ts">
import { computed } from 'vue'
import StatusIcon from '@/components/ds/StatusIcon.vue'
import { boardColumns } from '@/lib/portalViews'
import { statusKind } from '@/lib/statusKind'
import { toneOf } from '@/lib/tones'
import { t } from '@/i18n'
import type { PublicItem, PublicList, PublicView } from '@/types/api'

/**
 * Read-only Kanban of the published items, one column per published status. It looks like the
 * board of the app, without anything to edit or drag.
 */
const props = defineProps<{ list: PublicList; items: PublicItem[]; view?: PublicView }>()
const emit = defineEmits<{ open: [item: PublicItem] }>()

const columns = computed(() =>
  boardColumns(props.list, props.items, props.view?.showEmptyColumns ?? false),
)
</script>

<template>
  <div
    class="flex min-w-full items-stretch gap-3 overflow-x-auto overscroll-x-contain pb-3"
    role="group"
    :aria-label="t('portal.view.board')"
    data-testid="portal-board"
  >
    <section
      v-for="column in columns"
      :key="column.status.id"
      class="flex min-w-[min(17rem,calc(100vw-2rem))] flex-1 flex-col rounded-lg bg-subtle sm:min-w-64"
      :aria-label="t('portal.board.column', { name: column.status.name })"
      :data-testid="`portal-board-${column.status.id}`"
    >
      <header class="flex items-center gap-2 px-2 py-2">
        <span
          class="inline-flex h-6 min-w-0 items-center gap-1.5 rounded-md px-2 text-[0.6875rem] font-semibold tracking-wide text-fg-secondary uppercase"
        >
          <StatusIcon
            :kind="statusKind(list.statuses, column.status.name)"
            :tone="toneOf(column.status.color)"
            class="size-3.5"
            decorative
          />
          <h3 class="min-w-0 truncate" :title="column.status.name">{{ column.status.name }}</h3>
        </span>
        <span class="ds-caption text-fg-tertiary tabular-nums">{{ column.items.length }}</span>
      </header>
      <ul class="flex min-h-12 flex-1 flex-col gap-2 px-2 pb-2">
        <li v-for="item in column.items" :key="item.id">
          <button
            type="button"
            class="group block w-full space-y-1.5 rounded-lg border border-line-subtle bg-surface p-2.5 text-left text-sm shadow-xs transition-colors hover:border-line-strong hover:shadow-sm focus-visible:shadow-focus focus-visible:outline-none sm:p-3"
            @click="emit('open', item)"
          >
            <span class="block font-medium break-words">
              <span class="ds-caption mr-1 font-mono text-fg-tertiary">{{ item.publicId }}</span>
              {{ item.title }}
            </span>
            <span class="ds-caption flex flex-wrap items-center gap-x-2 text-fg-secondary">
              <span v-if="item.type">{{ item.type }}</span>
              <span v-if="list.acceptsRequests" :data-testid="`portal-votes-${item.id}`">
                {{ t('portal.votes.count', { count: item.votes }) }}
              </span>
            </span>
          </button>
        </li>
        <li v-if="!column.items.length" class="ds-caption px-1 py-2 text-fg-tertiary">
          {{ t('portal.board.empty') }}
        </li>
      </ul>
    </section>
  </div>
</template>
