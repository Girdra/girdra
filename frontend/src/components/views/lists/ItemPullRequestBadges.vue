<script setup lang="ts">
import { computed, inject } from 'vue'
import type { OrganizationItem } from '@/lib/api'
import { LIST_CONTEXT_KEY } from '@/composables/useListContext'
import ItemLinkIndicators from '@/components/views/lists/ItemLinkIndicators.vue'
import ItemPullRequestBadge from '@/components/views/lists/ItemPullRequestBadge.vue'
import { itemTitle } from '@/lib/listViews'
import { t } from '@/i18n'

const props = withDefaults(defineProps<{ item: OrganizationItem; compact?: boolean }>(), {
  compact: false,
})
const context = inject(LIST_CONTEXT_KEY, null)
const pullRequests = computed(() => context?.pullRequestsFor?.(props.item) ?? [])
const hasLinks = computed(() => {
  const badge = context?.linkBadgeFor?.(props.item)
  return Boolean(badge && (badge.related || badge.blockedBy || badge.blocking))
})
</script>

<template>
  <div v-if="pullRequests.length || hasLinks" class="flex min-w-0 flex-wrap items-center gap-1">
    <ItemLinkIndicators :item="item" />
    <ul
      v-if="pullRequests.length"
      class="flex min-w-0 flex-wrap items-center gap-1"
      :aria-label="t('pullRequests.linkedTo', { title: itemTitle(item) })"
    >
      <li v-for="pull in pullRequests" :key="`${pull.repository}#${pull.number}`" class="min-w-0">
        <ItemPullRequestBadge :pull="pull" :compact="compact" />
      </li>
    </ul>
  </div>
</template>
