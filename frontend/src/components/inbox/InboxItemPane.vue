<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ExternalLink, X } from '@lucide/vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import ItemTypeChip from '@/components/views/lists/ItemTypeChip.vue'
import Button from '@/components/ui/Button.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import { api, ApiError, type OrganizationItem } from '@/lib/api'
import { eventMeta, relativeTime } from '@/lib/inbox'
import { itemStatus, itemTitle } from '@/lib/listViews'
import { itemParam } from '@/lib/locations'
import { sourcePath } from '@/lib/sourceLinks'
import type { GirdraNotification } from '@/types/api'

/**
 * L'élément d'une notification, ouvert à côté de l'Inbox. Il est lu au moment de l'affichage et
 * jamais copié dans la notification : si l'élément a disparu, le volet le dit.
 */
const props = defineProps<{ notification: GirdraNotification }>()
const emit = defineEmits<{ close: [] }>()

type State = 'none' | 'loading' | 'ready' | 'missing' | 'error'
const item = ref<OrganizationItem | null>(null)
const state = ref<State>('none')
let token = 0

async function load() {
  const id = props.notification.itemId
  const mine = ++token
  item.value = null
  if (!id) {
    state.value = 'none'
    return
  }
  state.value = 'loading'
  try {
    const found = await api.getOrganizationItem(id)
    if (mine !== token) return
    item.value = found
    state.value = found.archivedAt ? 'missing' : 'ready'
  } catch (cause) {
    if (mine !== token) return
    state.value = cause instanceof ApiError && cause.status === 404 ? 'missing' : 'error'
  }
}
watch(() => props.notification.id, load, { immediate: true })

const meta = computed(() => eventMeta(props.notification.type))
const link = computed(() => {
  if (props.notification.route) return props.notification.route
  const found = item.value
  if (!found) return ''
  return (
    sourcePath(found) ??
    `/listes?listId=${found.listId}&item=${encodeURIComponent(itemParam(found))}`
  )
})
</script>

<template>
  <section
    aria-label="Contexte de l’élément"
    class="flex h-full min-h-0 flex-col gap-4 overflow-y-auto p-4"
  >
    <header class="flex items-start gap-2">
      <div class="min-w-0 flex-1">
        <p class="ds-caption flex items-center gap-1.5 text-fg-tertiary">
          <component :is="meta.icon" class="size-3.5" aria-hidden="true" />
          {{ meta.label }} · {{ relativeTime(notification.createdAt) }}
        </p>
        <h2 class="ds-title-md break-words">{{ notification.title }}</h2>
      </div>
      <Button
        variant="ghost"
        size="icon"
        class="size-8"
        aria-label="Fermer le volet"
        @click="emit('close')"
      >
        <X class="size-4" aria-hidden="true" />
      </Button>
    </header>
    <p v-if="notification.body" class="ds-body break-words text-fg-secondary">
      {{ notification.body }}
    </p>

    <SkeletonRow v-if="state === 'loading'" :count="3" />
    <EmptyState
      v-else-if="state === 'missing'"
      kind="source-missing"
      title="Élément introuvable"
      description="Cet élément a été archivé ou n’existe plus. La notification reste consultable."
    />
    <InlineAlert v-else-if="state === 'error'" variant="error" title="Élément indisponible">
      Impossible de charger l’élément.
      <template #action>
        <Button size="sm" variant="outline" @click="load">Réessayer</Button>
      </template>
    </InlineAlert>
    <article
      v-else-if="state === 'ready' && item"
      aria-label="Élément"
      class="space-y-2 rounded-xl border border-line-subtle bg-surface p-4"
    >
      <div class="flex flex-wrap items-center gap-2">
        <ItemTypeChip v-if="item.type" :name="item.type" />
        <span class="ds-caption rounded-full border border-line-input px-2 py-0.5">{{
          itemStatus(item) || 'Sans statut'
        }}</span>
        <time v-if="item.dueAt" class="ds-caption text-fg-secondary" :datetime="item.dueAt"
          >Échéance {{ item.dueAt.slice(0, 10) }}</time
        >
      </div>
      <h3 class="ds-body-strong break-words">{{ itemTitle(item) }}</h3>
      <p v-if="item.description" class="ds-body-sm line-clamp-6 break-words text-fg-secondary">
        {{ item.description }}
      </p>
    </article>

    <div v-if="link" class="mt-auto">
      <RouterLink
        :to="link"
        class="ds-body-sm inline-flex h-9 items-center gap-1.5 rounded-lg bg-brand px-3 font-medium text-fg-on-brand hover:opacity-90 focus-visible:shadow-focus focus-visible:outline-none"
      >
        <ExternalLink class="size-4" aria-hidden="true" />Ouvrir l’élément
      </RouterLink>
    </div>
  </section>
</template>
