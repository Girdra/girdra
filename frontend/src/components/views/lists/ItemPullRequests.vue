<script setup lang="ts">
import { ref, watch } from 'vue'
import { GitPullRequest } from '@lucide/vue'
import ItemPullRequestBadge from '@/components/views/lists/ItemPullRequestBadge.vue'
import { api, type ItemPullRequest } from '@/lib/api'

/**
 * Pull Requests GitHub qui citent l'élément par son numéro HS (titre ou description de la PR).
 * Lues dans la projection des Pull Requests : rien n'est copié sur l'élément.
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
  <section aria-label="Pull Requests">
    <h3 v-if="pulls.length" class="ds-heading mb-2 flex items-center gap-1.5">
      <GitPullRequest class="size-3.5" aria-hidden="true" />Pull Requests · {{ pulls.length }}
    </h3>
    <p v-if="loadError" role="status" class="ds-caption text-fg-tertiary">
      Impossible de charger les Pull Requests associées.
    </p>
    <ul v-else-if="pulls.length" class="flex flex-wrap gap-2">
      <li v-for="pull in pulls" :key="`${pull.repository}#${pull.number}`" class="grid gap-1">
        <ItemPullRequestBadge :pull="pull" />
        <p v-if="pull.closing" class="ds-caption mt-1 text-fg-tertiary">
          « Closes » détecté : fallback si aucune règle Actions n’est configurée.
        </p>
      </li>
    </ul>
  </section>
</template>
