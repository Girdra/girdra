<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import { locateList } from '@/composables/useListLocation'
import { useWorkspace } from '@/composables/useWorkspace'
import { api, ApiError } from '@/lib/api'
import { itemParam } from '@/lib/locations'

/**
 * Adresse stable d'un élément par son numéro public : `/hs/HS-12` (ou `/hs/12`) ouvre l'élément
 * dans sa liste, à l'adresse lisible de celle-ci (`/espaces/…?item=HS-12`). C'est la cible du
 * lien automatique « HS-… » configuré dans GitHub.
 */
const route = useRoute()
const router = useRouter()
const notFound = ref('')

function publicIdOf(value: string) {
  const id = value.trim().toUpperCase()
  return /^\d+$/.test(id) ? `HS-${id}` : id
}

onMounted(async () => {
  const publicId = publicIdOf(String(route.params.publicId ?? ''))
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
        ? `Aucun élément ne porte le numéro ${publicId}.`
        : `Impossible d’ouvrir ${publicId}. Réessayez.`
  }
})
</script>

<template>
  <EmptyState v-if="notFound" kind="error" title="Élément introuvable" :description="notFound" />
  <SkeletonRow v-else :count="3" />
</template>
