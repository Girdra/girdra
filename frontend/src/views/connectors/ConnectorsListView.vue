<script setup lang="ts">
import { ChevronRight, GitPullRequest, Plug } from '@lucide/vue'
import { computed, onMounted, ref, type Component } from 'vue'
import { RouterLink } from 'vue-router'

import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import StatusPill from '@/components/ds/StatusPill.vue'
import Button from '@/components/ui/Button.vue'
import { api } from '@/lib/api'
import { CONNECTOR_PROVIDERS, connectorPath, summarizeConnectors } from '@/lib/connectorCatalog'
import type { Connector } from '@/types/api'

const ICONS: Record<string, Component> = { github: GitPullRequest }

const connectors = ref<Connector[]>([])
const loading = ref(true)
const error = ref('')

const rows = computed(() =>
  CONNECTOR_PROVIDERS.map((provider) => ({
    provider,
    to: connectorPath(provider),
    icon: ICONS[provider.provider] ?? Plug,
    summary: summarizeConnectors(provider, connectors.value),
  })),
)

function countLabel(count: number): string {
  if (count === 0) return 'Aucun connecteur'
  return `${count} connecteur${count > 1 ? 's' : ''}`
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    connectors.value = await api.connectors()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Chargement impossible.'
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="mx-auto max-w-4xl space-y-5">
    <header class="min-w-0">
      <RouterLink
        to="/parametres"
        class="ds-caption inline-flex min-h-11 items-center text-fg-secondary hover:underline"
        >← Paramètres</RouterLink
      >
      <h2 class="ds-title-md mt-1">Connecteurs</h2>
      <p class="ds-body-sm max-w-xl text-fg-secondary">
        Les services externes reliés à Girdra. Ouvrez un connecteur pour le configurer, l’autoriser
        et suivre sa synchronisation.
      </p>
    </header>

    <InlineAlert v-if="error" variant="error" title="Chargement impossible">
      {{ error }}
      <template #action>
        <Button size="sm" variant="outline" @click="load">Réessayer</Button>
      </template>
    </InlineAlert>

    <SkeletonRow v-if="loading" :count="CONNECTOR_PROVIDERS.length" />
    <ul v-else class="grid gap-2" aria-label="Connecteurs">
      <li v-for="row in rows" :key="row.provider.slug" class="min-w-0">
        <RouterLink
          :to="row.to"
          class="flex min-h-11 min-w-0 flex-wrap items-center gap-3 rounded-xl border border-line-subtle bg-surface p-3 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >
          <span
            class="grid size-9 shrink-0 place-items-center rounded-lg border border-line-subtle"
            aria-hidden="true"
          >
            <component :is="row.icon" class="size-5" />
          </span>
          <span class="min-w-0 flex-1 basis-48">
            <span class="ds-body-sm-strong block truncate">{{ row.provider.name }}</span>
            <span class="ds-caption block truncate text-fg-tertiary">
              {{ row.provider.description }}
            </span>
          </span>
          <span class="ds-caption text-fg-secondary">{{ countLabel(row.summary.count) }}</span>
          <StatusPill
            :label="row.summary.label"
            :kind="row.summary.kind"
            :tone="row.summary.tone"
          />
          <ChevronRight class="size-4 shrink-0 text-fg-tertiary" aria-hidden="true" />
        </RouterLink>
      </li>
    </ul>
  </div>
</template>
