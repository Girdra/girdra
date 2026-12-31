<script setup lang="ts">
import { computed, inject } from 'vue'
import { Link2 } from '@lucide/vue'
import type { OrganizationItem } from '@/lib/api'
import { LIST_CONTEXT_KEY } from '@/composables/useListContext'
import { itemTitle } from '@/lib/listViews'

const props = defineProps<{ item: OrganizationItem }>()
const context = inject(LIST_CONTEXT_KEY, null)
const badge = computed(() => context?.linkBadgeFor?.(props.item))

const plural = (count: number, word: string) => `${count} ${word}${count > 1 ? 's' : ''}`

/** Rouge : l'item dépend d'un autre encore ouvert, ou en retient un. */
const dependencyLabel = computed(() => {
  const value = badge.value
  if (!value || (!value.blockedBy && !value.blocking)) return ''
  return [
    value.blockedBy
      ? `Bloqué par ${plural(value.blockedBy, 'élément')} ouvert${value.blockedBy > 1 ? 's' : ''}`
      : '',
    value.blocking ? `Bloque ${plural(value.blocking, 'élément')}` : '',
  ]
    .filter(Boolean)
    .join(' · ')
})
/** Jaune : l'item est lié à d'autres éléments, sans dépendance. */
const relatedLabel = computed(() =>
  badge.value?.related ? `Lié à ${plural(badge.value.related, 'élément')}` : '',
)
</script>

<template>
  <span
    v-if="dependencyLabel || relatedLabel"
    class="inline-flex shrink-0 items-center gap-0.5 align-middle"
    data-testid="item-link-indicators"
  >
    <span
      v-if="dependencyLabel"
      role="img"
      class="inline-flex text-fg-danger"
      :aria-label="`${itemTitle(item)} : ${dependencyLabel}`"
      :title="dependencyLabel"
      data-testid="item-link-dependency"
    >
      <Link2 class="size-3" aria-hidden="true" />
    </span>
    <span
      v-if="relatedLabel"
      role="img"
      class="inline-flex text-fg-related"
      :aria-label="`${itemTitle(item)} : ${relatedLabel}`"
      :title="relatedLabel"
      data-testid="item-link-related"
    >
      <Link2 class="size-3" aria-hidden="true" />
    </span>
  </span>
</template>
