<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import {
  api,
  ApiError,
  type ListStatus,
  type RecurrenceFrequency,
  type RecurrenceInput,
} from '@/lib/api'
import type { RecurrenceRule, RecurrenceTarget, RecurrenceWeekday } from '@/lib/api'
import {
  describeRecurrence,
  emptyForm,
  formatDay,
  formFromRule,
  formProblem,
  MODES,
  MONTH_LABEL,
  ORDINALS,
  ruleInputFromForm,
  unitLabel,
  WEEKDAY_LABEL,
  WEEKDAY_SHORT_LABEL,
  WEEKDAY_ORDER,
  dayOf,
  type RecurrenceForm,
} from '@/lib/recurrence'
import { t } from '@/i18n'

/**
 * Recurrence editor of an item. The next due dates come from the server (preview of the draft): the
 * editor translates choices into a rule, it does not compute any date.
 */
const props = defineProps<{
  open: boolean
  target: RecurrenceTarget
  statuses: ListStatus[]
  /** Due date of the item: suggested start day. */
  dueAt?: string | undefined
  rule: RecurrenceRule | null
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: []; submit: [input: RecurrenceInput] }>()

const form = ref<RecurrenceForm>(emptyForm())
const occurrences = ref<string[]>([])
const previewError = ref('')
const previewing = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
let token = 0

watch(
  () => [props.open, props.rule] as const,
  ([open, rule]) => {
    if (!open) return
    form.value = rule ? formFromRule(rule) : emptyForm(dayOf(props.dueAt) || undefined)
  },
  { immediate: true },
)

const problem = computed(() => formProblem(form.value))
// the preview does not depend on the mode: it can be shown before the choice is made
const previewable = computed(() => !formProblem({ ...form.value, mode: 'new' }))

watch(
  [form, () => props.open],
  () => {
    clearTimeout(timer)
    if (!props.open) return
    if (!previewable.value) {
      occurrences.value = []
      previewError.value = ''
      return
    }
    previewing.value = true
    timer = setTimeout(async () => {
      const mine = ++token
      try {
        const dates = await api.previewRecurrence(
          props.target,
          ruleInputFromForm(form.value),
          `${form.value.start}T00:00:00Z`,
          5,
        )
        if (mine !== token) return
        occurrences.value = dates
        previewError.value = ''
      } catch (cause) {
        if (mine !== token) return
        occurrences.value = []
        previewError.value =
          cause instanceof ApiError && cause.status === 422
            ? t('recurrenceDialog.invalid')
            : t('recurrenceDialog.previewFailed')
      } finally {
        if (mine === token) previewing.value = false
      }
    }, 300)
  },
  { deep: true, immediate: true },
)
onBeforeUnmount(() => clearTimeout(timer))

const summary = computed(() => describeRecurrence(ruleInputFromForm(form.value)))
const monthly = computed(
  () => form.value.frequency === 'monthly' || form.value.frequency === 'yearly',
)
const unit = computed(() => unitLabel(form.value.frequency, form.value.interval))
const triggerOptions = computed(() => [
  { value: '', label: t('recurrenceDialog.onClose') },
  ...props.statuses.map((status) => ({
    value: status.name,
    label: t('recurrenceDialog.onStatus', { status: status.name }),
  })),
])

const PRESETS: Array<{
  label: string
  frequency: RecurrenceFrequency
  weekdays?: RecurrenceWeekday[]
}> = [
  { label: t('recurrenceDialog.daily'), frequency: 'daily' },
  { label: t('recurrenceDialog.weekly'), frequency: 'weekly' },
  { label: t('recurrenceDialog.workdays'), frequency: 'weekly', weekdays: [1, 2, 3, 4, 5] },
  { label: t('recurrenceDialog.monthly'), frequency: 'monthly' },
  { label: t('recurrenceDialog.yearly'), frequency: 'yearly' },
]
function preset(entry: (typeof PRESETS)[number]) {
  form.value = {
    ...form.value,
    frequency: entry.frequency,
    interval: 1,
    by: 'day',
    ...(entry.weekdays ? { weekdays: entry.weekdays } : {}),
  }
}
function toggleWeekday(day: RecurrenceWeekday) {
  const current = form.value.weekdays
  form.value.weekdays = current.includes(day)
    ? current.filter((entry) => entry !== day)
    : [...current, day]
}
function submit() {
  if (problem.value || props.busy) return
  emit('submit', ruleInputFromForm(form.value))
}
const control =
  'ds-body-sm h-9 min-w-0 rounded-md border border-line-input bg-surface px-2 focus-visible:shadow-focus focus-visible:outline-none'
const chip =
  'ds-body-sm inline-flex h-8 items-center rounded-full border border-line-input px-3 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none'
</script>

<template>
  <Modal
    :open="open"
    :title="rule ? t('recurrenceDialog.edit') : t('recurrenceDialog.repeat')"
    :description="t('recurrenceDialog.hint')"
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <div class="flex flex-wrap gap-1.5" role="group" :aria-label="t('recurrenceDialog.presets')">
        <button
          v-for="entry in PRESETS"
          :key="entry.label"
          type="button"
          :class="chip"
          @click="preset(entry)"
        >
          {{ entry.label }}
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2 text-sm">
        <span>{{ t('recurrenceDialog.every') }}</span>
        <input
          v-model.number="form.interval"
          type="number"
          min="1"
          max="999"
          :aria-label="t('recurrenceDialog.interval')"
          :class="[control, 'w-20']"
        />
        <SelectField
          :model-value="form.frequency"
          :aria-label="t('recurrenceDialog.unit')"
          class="w-32"
          :options="[
            { value: 'daily', label: unitLabel('daily', form.interval) },
            { value: 'weekly', label: unitLabel('weekly', form.interval) },
            { value: 'monthly', label: unitLabel('monthly', form.interval) },
            { value: 'yearly', label: unitLabel('yearly', form.interval) },
          ]"
          @update:model-value="form.frequency = $event as typeof form.frequency"
        />
      </div>

      <fieldset v-if="form.frequency === 'weekly'" class="grid gap-1.5">
        <legend class="mb-1 text-sm">{{ t('recurrenceDialog.onDays') }}</legend>
        <div class="flex flex-wrap gap-1.5">
          <label
            v-for="day in WEEKDAY_ORDER"
            :key="day"
            class="ds-body-sm inline-flex h-8 cursor-pointer items-center rounded-full border border-line-input px-3 capitalize has-[:checked]:border-line-brand has-[:checked]:bg-selected has-[:checked]:text-fg-brand has-[:focus-visible]:shadow-focus"
          >
            <input
              type="checkbox"
              class="sr-only"
              :checked="form.weekdays.includes(day)"
              @change="toggleWeekday(day)"
            />
            {{ WEEKDAY_SHORT_LABEL[day] }}
            <span class="sr-only">{{ WEEKDAY_LABEL[day] }}</span>
          </label>
        </div>
      </fieldset>

      <fieldset v-if="monthly" class="grid gap-2">
        <legend class="mb-1 text-sm">
          {{
            form.frequency === 'yearly'
              ? t('recurrenceDialog.dayOfYear')
              : t('recurrenceDialog.dayOfMonth')
          }}
        </legend>
        <div v-if="form.frequency === 'yearly'" class="flex items-center gap-2 text-sm">
          <span>{{ t('recurrenceDialog.in') }}</span>
          <SelectField
            :model-value="String(form.month)"
            :aria-label="t('recurrenceDialog.month')"
            class="w-40"
            :options="MONTH_LABEL.map((name, index) => ({ value: String(index + 1), label: name }))"
            @update:model-value="form.month = Number($event)"
          />
        </div>
        <label class="flex flex-wrap items-center gap-2 text-sm">
          <input v-model="form.by" type="radio" value="day" name="recurrence-by" />
          {{ t('recurrenceDialog.on') }}
          <input
            v-model.number="form.dayOfMonth"
            type="number"
            min="1"
            max="31"
            :aria-label="t('recurrenceDialog.monthDay')"
            :disabled="form.by !== 'day'"
            :class="[control, 'w-20']"
          />
        </label>
        <label class="flex flex-wrap items-center gap-2 text-sm">
          <input v-model="form.by" type="radio" value="position" name="recurrence-by" />
          {{ t('recurrenceDialog.on') }}
          <SelectField
            :model-value="String(form.ordinal)"
            :aria-label="t('recurrenceDialog.rank')"
            :disabled="form.by !== 'position'"
            class="w-32"
            :options="ORDINALS.map((entry) => ({ value: String(entry.value), label: entry.label }))"
            @update:model-value="form.ordinal = Number($event)"
          />
          <SelectField
            :model-value="String(form.positionWeekday)"
            :aria-label="t('recurrenceDialog.weekday')"
            :disabled="form.by !== 'position'"
            class="w-36"
            :options="
              WEEKDAY_ORDER.map((day) => ({ value: String(day), label: WEEKDAY_LABEL[day] }))
            "
            @update:model-value="form.positionWeekday = Number($event)"
          />
        </label>
        <p class="ds-caption text-fg-tertiary">
          {{ t('recurrenceDialog.shortMonth') }}
        </p>
      </fieldset>

      <div class="grid gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1 text-sm">
          {{ t('recurrenceDialog.start') }}
          <input v-model="form.start" type="date" :class="control" />
        </label>
        <fieldset class="grid min-w-0 gap-1 text-sm">
          <legend class="mb-1">{{ t('recurrenceDialog.end') }}</legend>
          <label class="flex items-center gap-2">
            <input v-model="form.end" type="radio" value="never" name="recurrence-end" />{{
              t('recurrenceDialog.never')
            }}
          </label>
          <label class="flex flex-wrap items-center gap-2">
            <input v-model="form.end" type="radio" value="date" name="recurrence-end" />{{
              t('recurrenceDialog.on')
            }}
            <input
              v-model="form.endDate"
              type="date"
              :aria-label="t('recurrenceDialog.endDate')"
              :disabled="form.end !== 'date'"
              :class="[control, 'w-40']"
            />
          </label>
          <label class="flex flex-wrap items-center gap-2">
            <input v-model="form.end" type="radio" value="count" name="recurrence-end" />{{
              t('recurrenceDialog.after')
            }}
            <input
              v-model.number="form.count"
              type="number"
              min="1"
              :aria-label="t('recurrenceDialog.count')"
              :disabled="form.end !== 'count'"
              :class="[control, 'w-20']"
            />
            {{ t('recurrenceDialog.times') }}
          </label>
        </fieldset>
      </div>

      <fieldset class="grid gap-2" aria-describedby="recurrence-mode-hint">
        <legend class="mb-1 text-sm">{{ t('recurrenceDialog.onEach') }}</legend>
        <label
          v-for="entry in MODES"
          :key="entry.mode"
          class="flex cursor-pointer items-start gap-2 rounded-lg border border-line-input p-3 has-[:checked]:border-line-brand has-[:checked]:bg-selected has-[:focus-visible]:shadow-focus"
        >
          <input
            v-model="form.mode"
            type="radio"
            name="recurrence-mode"
            :value="entry.mode"
            class="mt-1"
          />
          <span class="min-w-0">
            <span class="ds-body-sm-strong block">{{ entry.label }}</span>
            <span class="ds-caption block break-words text-fg-secondary">{{ entry.help }}</span>
          </span>
        </label>
        <p id="recurrence-mode-hint" class="sr-only">{{ t('recurrenceDialog.required') }}</p>
      </fieldset>

      <label v-if="form.mode === 'new_task'" class="grid gap-1 text-sm">
        {{ t('recurrenceDialog.createNext') }}
        <SelectField
          v-model="form.triggerStatus"
          :aria-label="t('recurrenceDialog.trigger')"
          :class="control"
          :options="triggerOptions"
        />
        <span class="ds-caption text-fg-tertiary">
          {{ t('recurrenceDialog.triggerHint') }}
        </span>
      </label>

      <section
        :aria-label="t('recurrence.upcoming')"
        aria-live="polite"
        class="rounded-lg border border-dashed border-line-strong p-3 text-sm"
      >
        <p class="ds-caption mb-1 text-fg-tertiary">
          {{ t('recurrenceDialog.upcoming') }}
        </p>
        <p class="ds-body-sm mb-1 break-words font-medium">{{ summary }}</p>
        <p v-if="previewing && !occurrences.length" class="ds-caption text-fg-tertiary">
          {{ t('recurrenceDialog.computing') }}
        </p>
        <ol v-else-if="occurrences.length" class="grid gap-0.5">
          <li v-for="at in occurrences" :key="at" class="ds-body-sm">
            {{ formatDay(dayOf(at)) }}
          </li>
        </ol>
        <p v-else-if="previewError" role="alert" class="ds-caption break-words text-fg-danger">
          {{ previewError }}
        </p>
        <p v-else-if="previewable" class="ds-caption text-fg-warning">
          {{ t('recurrenceDialog.noUpcoming') }}
        </p>
        <p v-else class="ds-caption text-fg-tertiary">{{ problem }}</p>
      </section>

      <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
      <p v-if="problem && previewable" class="ds-caption text-fg-secondary">{{ problem }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="busy || Boolean(problem)">
          {{ busy ? t('common.saving') : rule ? t('common.save') : t('recurrenceDialog.enable') }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
