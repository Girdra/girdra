<script setup lang="ts">
import { ref, watch } from 'vue'
import { GitPullRequest } from '@/components/icons'
import ItemPullRequestBadge from '@/components/views/lists/ItemPullRequestBadge.vue'
import { api, type ItemPullRequest } from '@/lib/api'
import { t } from '@/i18n'

/**
 * GitHub pull requests that mention the item by its number (title or description of the pull
 * request). Read from the projection of pull requests: nothing is copied to the item.
 */
const props = defineProps<{ itemId: string; publicId?: string }>()
const pulls = ref<ItemPullRequest[]>([])
const loadError = ref(false)

watch(
  () => [props.itemId, props.publicId],
  async () => {
    pulls.value = []
    loadError.value = false
    if (!props.publicId) return
    const itemId = props.itemId
    try {
      const loaded = (await api.listItemPullRequests(itemId)) ?? []
      if (itemId === props.itemId) pulls.value = loaded
    } catch {
      if (itemId === props.itemId) loadError.value = true
    }
  },
  { immediate: true },
)
</script>

<template>
  <section :aria-label="t('pullRequests.title')">
    <h3 v-if="pulls.length" class="ds-heading mb-2 flex items-center gap-1.5">
      <GitPullRequest class="size-3.5" aria-hidden="true" />{{
        t('pullRequests.count', { number: pulls.length })
      }}
    </h3>
    <p v-if="loadError" role="status" class="ds-caption text-fg-tertiary">
      {{ t('pullRequests.linkedLoadFailed') }}
    </p>
    <ul v-else-if="pulls.length" class="flex flex-wrap gap-2">
      <li v-for="pull in pulls" :key="`${pull.repository}#${pull.number}`" class="grid gap-1">
        <ItemPullRequestBadge :pull="pull" />
        <p v-if="pull.closing" class="ds-caption mt-1 text-fg-tertiary">
          {{ t('pullRequests.closesDetected') }}
        </p>
      </li>
    </ul>
  </section>
</template>
