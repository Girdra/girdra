<script setup lang="ts">
import {
  ChevronRight,
  CircleCheck,
  CircleDot,
  GitMerge,
  List,
  TriangleAlert,
  Workflow,
} from '@/components/icons'
import { computed, useId } from 'vue'
import { RouterLink } from 'vue-router'

import StatusPill from '@/components/ds/StatusPill.vue'
import Button from '@/components/ui/Button.vue'
import { eventLabel, HEALTH_DISPLAY, type RepositoryRow } from '@/lib/githubRepositories'
import { relativeTime } from '@/lib/inbox'
import { t } from '@/i18n'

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
  return pausedCount.value
    ? t('githubRepositories.automationCountPaused', { count, paused: pausedCount.value })
    : t('githubRepositories.automationCount', { count })
})
const lastEvent = computed(() => {
  const event = mapping.value.lastEvent
  if (!event) return t('githubRepositories.noEvent')
  return t('githubRepositories.lastEvent', {
    event: eventLabel(event.event),
    time: relativeTime(event.receivedAt),
  })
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
            :to="`/lists?listId=${encodeURIComponent(mapping.listId)}`"
            class="inline-flex min-w-0 items-center gap-1 text-foreground underline-offset-2 hover:underline focus-visible:shadow-focus focus-visible:outline-none"
          >
            <List class="size-3.5 shrink-0" aria-hidden="true" />
            <span class="sr-only">{{ t('githubRepositories.linkedListLabel') }}</span>
            <span class="min-w-0 break-words">{{ mapping.listName }}</span>
          </RouterLink>
          <span v-else-if="!mapping.listId">{{ t('githubRepositories.noLinkedList') }}</span>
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
          :aria-label="
            t('githubRepositories.automationCountOf', {
              summary: automationCount,
              repository: mapping.repository,
            })
          "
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
          :aria-label="
            mapping.listId
              ? t('common.editNamed', { name: mapping.repository })
              : t('githubRepositories.linkNamed', { repository: mapping.repository })
          "
          @click="emit('edit')"
        >
          {{ mapping.listId ? t('common.edit') : t('githubRepositories.link') }}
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
        {{ t('githubRepositories.quietHint') }}
      </span>
    </p>

    <div v-if="row.automations.length" v-show="expanded" :id="bodyId" class="grid gap-2">
      <ul
        class="grid gap-1.5"
        :aria-label="t('githubRepositories.automationsOf', { repository: mapping.repository })"
      >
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
            <strong v-if="automation.paused" class="font-medium">{{
              t('githubRepositories.pausedPrefix')
            }}</strong>
            {{ automation.text }}
          </span>
        </li>
      </ul>
      <p v-if="rulesAllPaused" class="ds-caption text-fg-secondary">
        {{ t('githubRepositories.allPausedHint') }}
      </p>
      <Button
        variant="ghost"
        size="sm"
        class="-ml-3 justify-self-start"
        :disabled="syncing"
        :aria-label="t('githubRepositories.syncIssuesOf', { repository: mapping.repository })"
        @click="emit('sync')"
      >
        {{ syncing ? t('common.synchronizing') : t('githubRepositories.syncIssues') }}
      </Button>
    </div>
  </li>
</template>
