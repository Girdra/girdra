<script setup lang="ts">
import {
  ChevronRight,
  CircleCheck,
  CircleDot,
  GitMerge,
  List,
  TriangleAlert,
  Workflow,
} from '@lucide/vue'
import { computed, useId } from 'vue'
import { RouterLink } from 'vue-router'

import StatusPill from '@/components/ds/StatusPill.vue'
import Button from '@/components/ui/Button.vue'
import { eventLabel, HEALTH_DISPLAY, type RepositoryRow } from '@/lib/githubRepositories'
import { relativeTime } from '@/lib/inbox'

const props = defineProps<{ row: RepositoryRow; expanded: boolean; syncing: boolean }>()
const emit = defineEmits<{ toggle: []; edit: []; sync: [] }>()

const ICONS = {
  'issue-open': CircleDot,
  'issue-closed': CircleCheck,
  'pull-request': GitMerge,
  workflow: Workflow,
} as const

const bodyId = useId()
const mapping = computed(() => props.row.mapping)
const display = computed(() => HEALTH_DISPLAY[props.row.health])
const pausedCount = computed(() => props.row.automations.filter((entry) => entry.paused).length)
const rulesAllPaused = computed(
  () => pausedCount.value > 0 && pausedCount.value === mapping.value.workflowRules.length,
)
const automationCount = computed(() => {
  const count = props.row.automations.length
  const label = `${count} automatisme${count > 1 ? 's' : ''}`
  return pausedCount.value ? `${label}, ${pausedCount.value} en pause` : label
})
const lastEvent = computed(() => {
  const event = mapping.value.lastEvent
  if (!event) return 'Aucun événement reçu'
  return `Dernier événement : ${eventLabel(event.event)}, ${relativeTime(event.receivedAt)}`
})
</script>

<template>
  <li class="grid gap-2 p-3 sm:px-4" :data-health="row.health">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
      <div class="min-w-0 flex-1 basis-full sm:basis-0">
        <h4 class="ds-body-sm-strong break-words">{{ mapping.repository }}</h4>
        <p class="ds-caption mt-0.5 flex flex-wrap gap-x-3 gap-y-1 text-fg-secondary">
          <RouterLink
            v-if="mapping.listId && mapping.listName"
            :to="`/listes?listId=${encodeURIComponent(mapping.listId)}`"
            class="inline-flex min-w-0 items-center gap-1 text-foreground underline-offset-2 hover:underline focus-visible:shadow-focus focus-visible:outline-none"
          >
            <List class="size-3.5 shrink-0" aria-hidden="true" />
            <span class="sr-only">Liste reliée :</span>
            <span class="min-w-0 break-words">{{ mapping.listName }}</span>
          </RouterLink>
          <span v-else-if="!mapping.listId">Aucune liste reliée</span>
          <span>{{ lastEvent }}</span>
        </p>
      </div>
      <StatusPill :label="display.label" :kind="display.kind" :tone="display.tone" />
      <div class="ml-auto flex items-center gap-1 sm:ml-0">
        <Button
          v-if="row.automations.length"
          variant="ghost"
          size="sm"
          :aria-expanded="expanded"
          :aria-controls="bodyId"
          :aria-label="`${automationCount} de ${mapping.repository}`"
          @click="emit('toggle')"
        >
          <ChevronRight
            :class="['size-3.5 transition-transform', expanded && 'rotate-90']"
            aria-hidden="true"
          />
          {{ automationCount }}
        </Button>
        <Button
          variant="outline"
          size="sm"
          :aria-label="`${mapping.listId ? 'Modifier' : 'Relier'} ${mapping.repository}`"
          @click="emit('edit')"
        >
          {{ mapping.listId ? 'Modifier' : 'Relier' }}
        </Button>
      </div>
    </div>

    <p
      v-for="problem in row.problems"
      :key="problem"
      class="ds-body-sm flex items-start gap-2 text-fg-danger"
    >
      <TriangleAlert class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <span class="min-w-0 break-words">{{ problem }}</span>
    </p>
    <p v-if="row.health === 'quiet'" class="ds-body-sm flex items-start gap-2 text-fg-warning">
      <TriangleAlert class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <span class="min-w-0">
        Rien reçu de GitHub depuis plus d’un mois. Si le dépôt est actif, vérifiez les webhooks dans
        les réglages GitHub.
      </span>
    </p>

    <div v-if="row.automations.length" v-show="expanded" :id="bodyId" class="grid gap-2">
      <ul class="grid gap-1.5" :aria-label="`Automatismes de ${mapping.repository}`">
        <li
          v-for="(automation, index) in row.automations"
          :key="index"
          class="ds-body-sm flex items-start gap-2"
        >
          <component
            :is="ICONS[automation.kind]"
            class="mt-0.5 size-4 shrink-0 text-ic-secondary"
            aria-hidden="true"
          />
          <span class="min-w-0 break-words" :class="automation.paused && 'text-fg-secondary'">
            <strong v-if="automation.paused" class="font-medium">En pause :</strong>
            {{ automation.text }}
          </span>
        </li>
      </ul>
      <p v-if="rulesAllPaused" class="ds-caption text-fg-secondary">
        Une règle en pause remplace toujours la clôture par «&nbsp;Closes&nbsp;» : aucune carte
        n’avance à la fusion.
      </p>
      <Button
        variant="ghost"
        size="sm"
        class="-ml-3 justify-self-start"
        :disabled="syncing"
        :aria-label="`Synchroniser les issues de ${mapping.repository}`"
        @click="emit('sync')"
      >
        {{ syncing ? 'Synchronisation…' : 'Synchroniser les issues' }}
      </Button>
    </div>
  </li>
</template>
