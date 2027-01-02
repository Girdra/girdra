<script setup lang="ts">
import { computed } from 'vue'
import { ListChecks } from '@/components/icons'
import type { OrganizationItem } from '@/lib/api'
import { itemChecklistProgress } from '@/lib/checklists'
import { t } from '@/i18n'

/** Progress of the checklists of an item (3/7) in the List and Board views. */
const props = defineProps<{ item: OrganizationItem }>()
const progress = computed(() => itemChecklistProgress(props.item))
const complete = computed(
  () => progress.value.total > 0 && progress.value.done === progress.value.total,
)
const label = computed(() =>
  t('checklist.progress', { done: progress.value.done, total: progress.value.total }),
)
</script>

<template>
  <span
    v-if="progress.total"
    role="img"
    :aria-label="label"
    :title="label"
    :class="[
      'inline-flex shrink-0 items-center gap-1 rounded bg-subtle px-1.5 py-0.5 text-xs tabular-nums',
      complete ? 'text-fg-success' : 'text-fg-secondary',
    ]"
  >
    <ListChecks class="size-3" aria-hidden="true" />{{ progress.done }}/{{ progress.total }}
  </span>
</template>
