<script setup lang="ts">
import { computed } from 'vue'
import StatusPill from '@/components/ds/StatusPill.vue'
import { cellText, columnsOf } from '@/lib/portalViews'
import { statusKind } from '@/lib/statusKind'
import { toneOf } from '@/lib/tones'
import { t } from '@/i18n'
import type { PublicItem, PublicList, PublicView } from '@/types/api'

/** Read-only table of the published items, with the columns that the shared view chose. */
const props = defineProps<{ list: PublicList; items: PublicItem[]; view?: PublicView }>()
const emit = defineEmits<{ open: [item: PublicItem] }>()

const columns = computed(() => columnsOf(props.view, props.list, props.items))
</script>

<template>
  <div
    class="overflow-x-auto rounded-xl border border-line-subtle bg-surface"
    data-testid="portal-table"
  >
    <table class="w-full min-w-[32rem] text-left text-sm">
      <thead class="bg-subtle">
        <tr>
          <th
            v-for="column in columns"
            :key="column.field"
            scope="col"
            class="ds-caption px-3 py-2 font-medium text-fg-secondary"
          >
            {{ column.label }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="item.id" class="border-t border-line-subtle hover:bg-hover">
          <td v-for="column in columns" :key="column.field" class="px-3 py-2 align-middle">
            <button
              v-if="column.field === 'title'"
              type="button"
              class="text-left font-medium hover:underline focus-visible:shadow-focus focus-visible:outline-none"
              @click="emit('open', item)"
            >
              {{ item.title }}
            </button>
            <StatusPill
              v-else-if="column.field === 'status'"
              :label="item.status.name"
              :kind="statusKind(list.statuses, item.status.name)"
              :tone="toneOf(item.status.color)"
              variant="dot"
            />
            <span
              v-else
              :class="column.field === 'publicId' ? 'ds-caption font-mono text-fg-tertiary' : ''"
              >{{ cellText(item, column.field) }}</span
            >
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
