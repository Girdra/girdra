<script setup lang="ts">
import { computed, ref } from 'vue'
import { Pause, Pencil, Play, Repeat, Trash2 } from '@/components/icons'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import RecurrenceDialog from '@/components/views/lists/RecurrenceDialog.vue'
import Button from '@/components/ui/Button.vue'
import { useItemRecurrence, inputOf } from '@/composables/useItemRecurrence'
import type { ListStatus, OrganizationItem, RecurrenceInput, RecurrenceTarget } from '@/lib/api'
import {
  dayOf,
  describeRecurrence,
  formatDay,
  MODES,
  recurrenceState,
  type RecurrenceState,
} from '@/lib/recurrence'
import { t } from '@/i18n'

/**
 * “Recurrence” section of the panel of an item: summary of the rule, state, next due dates
 * (computed by the server) and actions. A recurrence only makes sense for a local item.
 */
const props = withDefaults(
  defineProps<{ item: OrganizationItem; statuses?: ListStatus[]; readonly?: boolean }>(),
  { statuses: () => [] },
)
const target = computed<RecurrenceTarget>(() => ({
  id: props.item.id,
  listId: props.item.listId,
  title: props.item.title,
  dueAt: props.item.dueAt,
}))
const recurrence = useItemRecurrence(target)
const dialogOpen = ref(false)
const busy = ref(false)

const rule = recurrence.rule
const state = computed<RecurrenceState | undefined>(() =>
  rule.value ? recurrenceState(rule.value, recurrence.upcoming.value.length) : undefined,
)
const STATE_LABEL: Record<RecurrenceState, string> = {
  active: t('recurrence.state.active'),
  paused: t('recurrence.state.paused'),
  archived: t('recurrence.state.archived'),
  ended: t('recurrence.state.ended'),
}
const modeLabel = computed(() => MODES.find((entry) => entry.mode === rule.value?.strategy))

async function submit(input: RecurrenceInput) {
  busy.value = true
  const saved = await recurrence.save(input)
  busy.value = false
  if (saved) dialogOpen.value = false
}
</script>

<template>
  <section :aria-label="t('recurrence.title')">
    <h3 class="ds-overline mb-2 flex items-center gap-1.5 text-fg-tertiary">
      <Repeat class="size-3.5" aria-hidden="true" />{{ t('recurrence.title') }}
    </h3>

    <p
      v-if="recurrence.loading.value && !recurrence.loaded.value"
      class="ds-body-sm text-fg-tertiary"
    >
      {{ t('common.loading') }}
    </p>
    <InlineAlert v-else-if="recurrence.error.value" variant="error">
      {{ recurrence.error.value }}
      <template #action>
        <Button size="sm" variant="outline" @click="recurrence.load()">{{
          t('common.retry')
        }}</Button>
      </template>
    </InlineAlert>

    <template v-else-if="rule">
      <div class="space-y-2 rounded-lg border border-line-subtle p-3">
        <div class="flex flex-wrap items-center gap-2">
          <p class="ds-body-sm-strong min-w-0 flex-1 break-words">
            {{
              describeRecurrence({
                frequency: rule.frequency,
                interval: rule.interval,
                weekdays: rule.weekdays,
                dayOfMonth: rule.dayOfMonth,
                ...(rule.position ? { position: rule.position } : {}),
                month: rule.month,
                ...(rule.endAt ? { endAt: rule.endAt } : {}),
                maxCount: rule.maxCount,
              })
            }}
          </p>
          <span
            :data-state="state"
            class="ds-caption shrink-0 rounded-full border border-line-input px-2 py-0.5"
            :class="state === 'paused' && 'text-fg-warning'"
            >{{ state && STATE_LABEL[state] }}</span
          >
        </div>
        <p class="ds-caption break-words text-fg-secondary">
          {{
            t('recurrence.modeFrom', {
              mode: modeLabel?.label,
              date: formatDay(dayOf(rule.startAt)),
            })
          }}
        </p>
        <p v-if="state === 'paused'" role="status" class="ds-caption text-fg-warning">
          {{ t('recurrence.pausedHint') }}
        </p>
        <p v-else-if="state === 'ended'" role="status" class="ds-caption text-fg-secondary">
          {{ t('recurrence.endedHint') }}
        </p>
        <div v-if="state === 'active' || state === 'paused'">
          <p class="ds-caption mb-0.5 text-fg-tertiary">{{ t('recurrence.upcoming') }}</p>
          <ol class="grid gap-0.5" :aria-label="t('recurrence.upcoming')">
            <li v-for="at in recurrence.upcoming.value" :key="at" class="ds-body-sm">
              {{ formatDay(dayOf(at)) }}
            </li>
          </ol>
        </div>
        <div v-if="!readonly" class="flex flex-wrap gap-1.5 pt-1">
          <Button variant="outline" size="sm" @click="dialogOpen = true">
            <Pencil class="size-3.5" aria-hidden="true" />{{ t('common.edit') }}
          </Button>
          <Button v-if="rule.paused" variant="outline" size="sm" @click="recurrence.resume()">
            <Play class="size-3.5" aria-hidden="true" />{{ t('recurrence.resume') }}
          </Button>
          <Button v-else variant="outline" size="sm" @click="recurrence.pause()">
            <Pause class="size-3.5" aria-hidden="true" />{{ t('recurrence.pause') }}
          </Button>
          <Button variant="ghost" size="sm" @click="recurrence.remove()">
            <Trash2 class="size-3.5" aria-hidden="true" />{{ t('recurrence.stop') }}
          </Button>
        </div>
      </div>
    </template>

    <div v-else-if="recurrence.loaded.value" class="flex flex-wrap items-center gap-2">
      <p class="ds-body-sm flex-1 basis-40 text-fg-tertiary">{{ t('recurrence.none') }}</p>
      <Button v-if="!readonly" variant="outline" size="sm" @click="dialogOpen = true">
        <Repeat class="size-3.5" aria-hidden="true" />{{ t('recurrence.repeat') }}
      </Button>
    </div>

    <InlineAlert
      v-if="recurrence.notice.value && !dialogOpen"
      variant="warning"
      dismissible
      class="mt-2"
    >
      {{ recurrence.notice.value }}
    </InlineAlert>

    <RecurrenceDialog
      :open="dialogOpen"
      :target="target"
      :statuses="statuses"
      :due-at="item.dueAt"
      :rule="rule"
      :busy="busy"
      :error="recurrence.notice.value"
      @close="dialogOpen = false"
      @submit="submit"
    />
  </section>
</template>
