<script setup lang="ts">
import { computed, inject } from 'vue'
import { Link2 } from '@/components/icons'
import type { OrganizationItem } from '@/lib/api'
import { LIST_CONTEXT_KEY } from '@/composables/useListContext'
import { itemTitle } from '@/lib/listViews'
import { t } from '@/i18n'

const props = defineProps<{ item: OrganizationItem }>()
const context = inject(LIST_CONTEXT_KEY, null)
const badge = computed(() => context?.linkBadgeFor?.(props.item))

/** Red: the item depends on another one that is still open, or holds one back. */
const dependencyLabel = computed(() => {
  const value = badge.value
  if (!value || (!value.blockedBy && !value.blocking)) return ''
  return [
    value.blockedBy ? t('item.blockedByCount', { count: value.blockedBy }) : '',
    value.blocking ? t('item.blocksCount', { count: value.blocking }) : '',
  ]
    .filter(Boolean)
    .join(' · ')
})
/** Yellow: the item is linked to other items, without a dependency. */
const relatedLabel = computed(() =>
  badge.value?.related ? t('item.relatedCount', { count: badge.value.related }) : '',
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
      :aria-label="t('common.labelValue', { label: itemTitle(item), value: dependencyLabel })"
      :title="dependencyLabel"
      data-testid="item-link-dependency"
    >
      <Link2 class="size-3" aria-hidden="true" />
    </span>
    <span
      v-if="relatedLabel"
      role="img"
      class="inline-flex text-fg-related"
      :aria-label="t('common.labelValue', { label: itemTitle(item), value: relatedLabel })"
      :title="relatedLabel"
      data-testid="item-link-related"
    >
      <Link2 class="size-3" aria-hidden="true" />
    </span>
  </span>
</template>
