<script setup lang="ts">
import { computed } from 'vue'
import { ListChecks } from '@lucide/vue'
import type { OrganizationItem } from '@/lib/api'
import { itemChecklistProgress } from '@/lib/checklists'

/** Progression des checklists d'un item (3/7) dans les vues Liste et Board. */
const props = defineProps<{ item: OrganizationItem }>()
const progress = computed(() => itemChecklistProgress(props.item))
const complete = computed(
  () => progress.value.total > 0 && progress.value.done === progress.value.total,
)
const label = computed(
  () => `Checklist : ${progress.value.done} sur ${progress.value.total} lignes cochées`,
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
