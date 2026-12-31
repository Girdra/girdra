<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import { locateList } from '@/composables/useListLocation'
import { useWorkspace } from '@/composables/useWorkspace'
import { api, ApiError } from '@/lib/api'
import { itemParam } from '@/lib/locations'
import { t } from '@/i18n'

/**
 * Stable address of an item by its public number: `/items/TASK-12` opens the item in its list,
 * at the readable address of the list (`/spaces/…?item=TASK-12`).
 */
const route = useRoute()
const router = useRouter()
const notFound = ref('')

onMounted(async () => {
  const publicId = String(route.params.publicId ?? '')
    .trim()
    .toUpperCase()
  try {
    const workspace = useWorkspace()
    const [item] = await Promise.all([
      api.getOrganizationItemByPublicId(publicId),
      workspace.loaded.value ? undefined : workspace.load().catch(() => undefined),
    ])
    await router.replace(locateList(item.listId, { item: itemParam(item) }))
  } catch (cause) {
    notFound.value =
      cause instanceof ApiError && cause.status === 404
        ? t('item.numberNotFound', { id: publicId })
        : t('item.numberOpenFailed', { id: publicId })
  }
})
</script>

<template>
  <EmptyState
    v-if="notFound"
    kind="error"
    :title="t('inbox.pane.notFound')"
    :description="notFound"
  />
  <SkeletonRow v-else :count="3" />
</template>
