<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { CalendarDays, ChevronLeft, ChevronRight } from '@lucide/vue'

const props = defineProps<{
  modelValue: string
  inputId?: string
  label: string
  disabled?: boolean
}>()
const emit = defineEmits<{
  'update:modelValue': [value: string]
  change: [value: string]
  invalid: []
  done: []
}>()

const open = ref(false)
const entry = ref('')
const textInput = ref<HTMLInputElement>()
const root = ref<HTMLElement>()
const visibleMonth = ref(monthStart(props.modelValue) ?? monthStart(today()))

defineExpose({
  focus() {
    textInput.value?.focus()
    open.value = true
  },
})

function today() {
  return new Date().toISOString().slice(0, 10)
}

function monthStart(value: string) {
  const match = /^(\d{4})-(\d{2})-\d{2}$/.exec(value)
  return match ? new Date(Number(match[1]), Number(match[2]) - 1, 1) : undefined
}

function toISO(date: Date) {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

function fromISO(value: string) {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  return match ? new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3])) : undefined
}

const displayValue = computed(() => {
  const date = fromISO(props.modelValue.slice(0, 10))
  return date
    ? `${String(date.getDate()).padStart(2, '0')}/${String(date.getMonth() + 1).padStart(2, '0')}/${date.getFullYear()}`
    : ''
})

const monthLabel = computed(() =>
  visibleMonth.value.toLocaleDateString('fr-FR', { month: 'long', year: 'numeric' }),
)
const weekdays = ['L', 'M', 'M', 'J', 'V', 'S', 'D']
const shortcuts = computed(() => {
  const current = fromISO(today())!
  const tomorrow = new Date(current)
  tomorrow.setDate(tomorrow.getDate() + 1)
  const nextWeek = new Date(current)
  nextWeek.setDate(nextWeek.getDate() + ((8 - nextWeek.getDay()) % 7 || 7))
  return [
    { label: 'Aujourd’hui', value: today() },
    { label: 'Demain', value: toISO(tomorrow) },
    { label: 'Semaine prochaine', value: toISO(nextWeek) },
    { label: 'Effacer', value: '' },
  ]
})

const calendarDays = computed(() => {
  const first = new Date(visibleMonth.value.getFullYear(), visibleMonth.value.getMonth(), 1)
  const mondayOffset = (first.getDay() + 6) % 7
  const start = new Date(first)
  start.setDate(first.getDate() - mondayOffset)
  return Array.from({ length: 42 }, (_, index) => {
    const day = new Date(start)
    day.setDate(start.getDate() + index)
    return {
      day,
      value: toISO(day),
      inMonth: day.getMonth() === visibleMonth.value.getMonth(),
    }
  })
})

watch(
  () => props.modelValue,
  () => {
    entry.value = displayValue.value
    visibleMonth.value = monthStart(props.modelValue) ?? monthStart(today())!
  },
  { immediate: true },
)

function select(value: string) {
  emit('update:modelValue', value)
  emit('change', value)
  entry.value = ''
  open.value = false
  emit('done')
}

function parseEntry() {
  const value = entry.value.trim().toLocaleLowerCase('fr-FR')
  if (!value) return
  const now = fromISO(today())!
  if (value === "aujourd'hui" || value === 'aujourd’hui') return select(today())
  if (value === 'demain') {
    now.setDate(now.getDate() + 1)
    return select(toISO(now))
  }
  if (value === 'semaine prochaine') {
    now.setDate(now.getDate() + ((8 - now.getDay()) % 7 || 7))
    return select(toISO(now))
  }
  const match = /^(\d{1,2})[/.](\d{1,2})(?:[/.](\d{4}))?$/.exec(value)
  if (match) {
    const year = Number(match[3] ?? now.getFullYear())
    const date = new Date(year, Number(match[2]) - 1, Number(match[1]))
    if (
      date.getFullYear() === year &&
      date.getMonth() === Number(match[2]) - 1 &&
      date.getDate() === Number(match[1])
    )
      return select(toISO(date))
  }
  emit('invalid')
  entry.value = displayValue.value
}

function moveMonth(amount: number) {
  visibleMonth.value = new Date(
    visibleMonth.value.getFullYear(),
    visibleMonth.value.getMonth() + amount,
    1,
  )
}

function onFocus() {
  entry.value = displayValue.value
  open.value = !props.disabled
}

function onEscape() {
  open.value = false
  entry.value = displayValue.value
  emit('done')
}

function onBlur() {
  window.setTimeout(() => {
    if (!open.value) parseEntry()
  }, 0)
}

function onDocumentPointerDown(event: PointerEvent) {
  if (!root.value?.contains(event.target as Node)) {
    open.value = false
    parseEntry()
    emit('done')
  }
}

onMounted(() => document.addEventListener('pointerdown', onDocumentPointerDown))
onBeforeUnmount(() => document.removeEventListener('pointerdown', onDocumentPointerDown))
</script>

<template>
  <div ref="root" class="relative min-w-0">
    <div class="flex min-w-0 items-center gap-1">
      <input
        ref="textInput"
        size="10"
        :id="inputId"
        :value="open ? entry : displayValue"
        :aria-label="label"
        :disabled="disabled"
        :placeholder="disabled ? '—' : 'jj/mm/aaaa'"
        inputmode="numeric"
        autocomplete="off"
        class="min-w-0 flex-1 bg-transparent outline-none placeholder:text-fg-tertiary disabled:text-fg-secondary"
        @focus="onFocus"
        @input="entry = ($event.target as HTMLInputElement).value"
        @keydown.enter.prevent="parseEntry"
        @keydown.esc="onEscape"
        @blur="onBlur"
      />
      <button
        v-if="!disabled"
        type="button"
        class="rounded p-1 text-fg-secondary hover:bg-hover"
        :aria-label="`Ouvrir le calendrier : ${label}`"
        @mousedown.prevent
        @click="open = true"
      >
        <CalendarDays class="size-4" aria-hidden="true" />
      </button>
    </div>
    <div
      v-if="open && !disabled"
      class="absolute left-0 top-full z-50 mt-1 w-72 rounded-lg border border-line-subtle bg-background p-3 shadow-lg"
      role="dialog"
      :aria-label="`Calendrier : ${label}`"
      @mousedown.prevent
    >
      <div class="mb-2 flex items-center justify-between">
        <button
          type="button"
          class="rounded p-1 hover:bg-hover"
          aria-label="Mois précédent"
          @click="moveMonth(-1)"
        >
          <ChevronLeft class="size-4" aria-hidden="true" />
        </button>
        <span class="font-medium capitalize">{{ monthLabel }}</span>
        <button
          type="button"
          class="rounded p-1 hover:bg-hover"
          aria-label="Mois suivant"
          @click="moveMonth(1)"
        >
          <ChevronRight class="size-4" aria-hidden="true" />
        </button>
      </div>
      <div class="grid grid-cols-7 text-center text-xs text-fg-secondary">
        <span v-for="(weekday, index) in weekdays" :key="index">
          {{ weekday }}
        </span>
        <button
          v-for="cell in calendarDays"
          :key="cell.value"
          type="button"
          class="mx-auto size-8 rounded-full text-sm hover:bg-hover focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary"
          :class="[
            !cell.inMonth && 'text-fg-tertiary',
            cell.value === modelValue.slice(0, 10) && 'bg-primary text-primary-foreground',
          ]"
          :aria-label="cell.day.toLocaleDateString('fr-FR', { dateStyle: 'full' })"
          :aria-pressed="cell.value === modelValue.slice(0, 10)"
          @click="select(cell.value)"
        >
          {{ cell.day.getDate() }}
        </button>
      </div>
      <div class="mt-3 flex flex-wrap gap-1 border-t border-line-subtle pt-2">
        <button
          v-for="shortcut in shortcuts"
          :key="shortcut.label"
          type="button"
          class="rounded px-2 py-1 text-xs text-fg-secondary hover:bg-hover"
          @click="select(shortcut.value)"
        >
          {{ shortcut.label }}
        </button>
      </div>
    </div>
  </div>
</template>
