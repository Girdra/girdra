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
  UNIT_LABEL,
  WEEKDAY_LABEL,
  WEEKDAY_ORDER,
  dayOf,
  type RecurrenceForm,
} from '@/lib/recurrence'

/**
 * Éditeur de récurrence d'un item. Les prochaines échéances affichées viennent du serveur (aperçu du
 * brouillon) : l'éditeur traduit des choix en règle, il ne calcule aucune date.
 */
const props = defineProps<{
  open: boolean
  target: RecurrenceTarget
  statuses: ListStatus[]
  /** Échéance de l'item : jour de départ proposé. */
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
// l'aperçu ne dépend pas du mode : on peut le montrer avant que le choix soit fait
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
            ? 'Cette récurrence n’est pas valide. Vérifiez les choix ci-dessus.'
            : 'Impossible de calculer les prochaines échéances.'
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
const unit = computed(() => UNIT_LABEL[form.value.frequency][form.value.interval === 1 ? 0 : 1])
const triggerOptions = computed(() => [
  { value: '', label: 'À la clôture (comportement standard)' },
  ...props.statuses.map((status) => ({
    value: status.name,
    label: `À l’arrivée dans « ${status.name} »`,
  })),
])

const PRESETS: Array<{
  label: string
  frequency: RecurrenceFrequency
  weekdays?: RecurrenceWeekday[]
}> = [
  { label: 'Chaque jour', frequency: 'daily' },
  { label: 'Chaque semaine', frequency: 'weekly' },
  { label: 'Jours ouvrés', frequency: 'weekly', weekdays: [1, 2, 3, 4, 5] },
  { label: 'Chaque mois', frequency: 'monthly' },
  { label: 'Chaque année', frequency: 'yearly' },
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
    :title="rule ? 'Modifier la récurrence' : 'Répéter cet élément'"
    description="Le serveur calcule les échéances ; les dates sont en UTC."
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <div class="flex flex-wrap gap-1.5" role="group" aria-label="Modèles de récurrence">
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
        <span>Répéter tous les</span>
        <input
          v-model.number="form.interval"
          type="number"
          min="1"
          max="999"
          aria-label="Intervalle"
          :class="[control, 'w-20']"
        />
        <SelectField
          :model-value="form.frequency"
          aria-label="Unité"
          class="w-32"
          :options="[
            { value: 'daily', label: form.interval === 1 ? 'jour' : 'jours' },
            { value: 'weekly', label: form.interval === 1 ? 'semaine' : 'semaines' },
            { value: 'monthly', label: 'mois' },
            { value: 'yearly', label: form.interval === 1 ? 'année' : 'ans' },
          ]"
          @update:model-value="form.frequency = $event as typeof form.frequency"
        />
      </div>

      <fieldset v-if="form.frequency === 'weekly'" class="grid gap-1.5">
        <legend class="mb-1 text-sm">Les jours suivants</legend>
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
            {{ WEEKDAY_LABEL[day].slice(0, 3) }}.
            <span class="sr-only">{{ WEEKDAY_LABEL[day] }}</span>
          </label>
        </div>
      </fieldset>

      <fieldset v-if="monthly" class="grid gap-2">
        <legend class="mb-1 text-sm">
          {{ form.frequency === 'yearly' ? 'Le jour de l’année' : 'Le jour du mois' }}
        </legend>
        <div v-if="form.frequency === 'yearly'" class="flex items-center gap-2 text-sm">
          <span>En</span>
          <SelectField
            :model-value="String(form.month)"
            aria-label="Mois"
            class="w-40"
            :options="MONTH_LABEL.map((name, index) => ({ value: String(index + 1), label: name }))"
            @update:model-value="form.month = Number($event)"
          />
        </div>
        <label class="flex flex-wrap items-center gap-2 text-sm">
          <input v-model="form.by" type="radio" value="day" name="recurrence-by" />
          Le
          <input
            v-model.number="form.dayOfMonth"
            type="number"
            min="1"
            max="31"
            aria-label="Jour du mois"
            :disabled="form.by !== 'day'"
            :class="[control, 'w-20']"
          />
        </label>
        <label class="flex flex-wrap items-center gap-2 text-sm">
          <input v-model="form.by" type="radio" value="position" name="recurrence-by" />
          Le
          <SelectField
            :model-value="String(form.ordinal)"
            aria-label="Rang"
            :disabled="form.by !== 'position'"
            class="w-32"
            :options="ORDINALS.map((entry) => ({ value: String(entry.value), label: entry.label }))"
            @update:model-value="form.ordinal = Number($event)"
          />
          <SelectField
            :model-value="String(form.positionWeekday)"
            aria-label="Jour de la semaine"
            :disabled="form.by !== 'position'"
            class="w-36"
            :options="
              WEEKDAY_ORDER.map((day) => ({ value: String(day), label: WEEKDAY_LABEL[day] }))
            "
            @update:model-value="form.positionWeekday = Number($event)"
          />
        </label>
        <p class="ds-caption text-fg-tertiary">
          Si le mois est trop court, l’échéance tombe son dernier jour (31 → 28, 29 ou 30).
        </p>
      </fieldset>

      <div class="grid gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1 text-sm">
          Premier jour
          <input v-model="form.start" type="date" :class="control" />
        </label>
        <fieldset class="grid min-w-0 gap-1 text-sm">
          <legend class="mb-1">Fin</legend>
          <label class="flex items-center gap-2">
            <input v-model="form.end" type="radio" value="never" name="recurrence-end" />Jamais
          </label>
          <label class="flex flex-wrap items-center gap-2">
            <input v-model="form.end" type="radio" value="date" name="recurrence-end" />Le
            <input
              v-model="form.endDate"
              type="date"
              aria-label="Date de fin"
              :disabled="form.end !== 'date'"
              :class="[control, 'w-40']"
            />
          </label>
          <label class="flex flex-wrap items-center gap-2">
            <input v-model="form.end" type="radio" value="count" name="recurrence-end" />Après
            <input
              v-model.number="form.count"
              type="number"
              min="1"
              aria-label="Nombre d’occurrences"
              :disabled="form.end !== 'count'"
              :class="[control, 'w-20']"
            />
            fois
          </label>
        </fieldset>
      </div>

      <fieldset class="grid gap-2" aria-describedby="recurrence-mode-hint">
        <legend class="mb-1 text-sm">À chaque échéance</legend>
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
        <p id="recurrence-mode-hint" class="sr-only">Ce choix est obligatoire.</p>
      </fieldset>

      <label v-if="form.mode === 'new_task'" class="grid gap-1 text-sm">
        Créer la tâche suivante
        <SelectField
          v-model="form.triggerStatus"
          aria-label="Statut déclencheur"
          :class="control"
          :options="triggerOptions"
        />
        <span class="ds-caption text-fg-tertiary">
          La tâche suivante est créée une seule fois quand cette tâche entre dans le statut choisi.
        </span>
      </label>

      <section
        aria-label="Prochaines échéances"
        aria-live="polite"
        class="rounded-lg border border-dashed border-line-strong p-3 text-sm"
      >
        <p class="ds-caption mb-1 text-fg-tertiary">
          Prochaines échéances (calculées par le serveur)
        </p>
        <p class="ds-body-sm mb-1 break-words font-medium">{{ summary }}</p>
        <p v-if="previewing && !occurrences.length" class="ds-caption text-fg-tertiary">
          Calcul en cours…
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
          Aucune échéance à venir avec ces choix.
        </p>
        <p v-else class="ds-caption text-fg-tertiary">{{ problem }}</p>
      </section>

      <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
      <p v-if="problem && previewable" class="ds-caption text-fg-secondary">{{ problem }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">Annuler</Button>
        <Button type="submit" :disabled="busy || Boolean(problem)">
          {{ busy ? 'Enregistrement…' : rule ? 'Enregistrer' : 'Activer la récurrence' }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
