<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import DateField from '@/components/views/lists/DateField.vue'

const props = defineProps<{
  modelValue: string
  label: string
  readonly?: boolean
  /** Ouvre le sélecteur de date quand la valeur devient vraie (choisir une date depuis le menu). */
  start?: boolean
}>()
const emit = defineEmits<{ change: [day: string]; done: [] }>()
const input = ref<{ focus: () => void }>()
watch(
  () => props.start,
  async (start) => {
    if (!start) return
    await nextTick()
    input.value?.focus()
  },
  { immediate: true },
)

const day = computed(() => {
  const parsed = new Date(props.modelValue)
  return Number.isNaN(parsed.getTime()) ? '' : parsed.toISOString().slice(0, 10)
})
const overdue = computed(
  () => Boolean(day.value) && day.value < new Date().toISOString().slice(0, 10),
)
</script>

<template>
  <span v-if="readonly" class="text-xs text-muted-foreground">
    {{ day ? new Date(`${day}T00:00:00Z`).toLocaleDateString('fr-FR', { timeZone: 'UTC' }) : '—' }}
  </span>
  <DateField
    v-else
    ref="input"
    :model-value="day"
    :label="label"
    data-no-drag
    class="h-6 rounded-md border border-transparent bg-transparent px-1 text-xs hover:border-line-input focus-visible:border-line-input focus-visible:outline-none"
    :class="[
      overdue ? 'text-destructive' : 'text-muted-foreground',
      !day &&
        'focus:opacity-100 group-focus-within/card:opacity-100 group-hover/card:opacity-100 [@media(hover:hover)]:opacity-0',
    ]"
    @click.stop
    @change="emit('change', ($event.target as HTMLInputElement).value)"
    @done="start && emit('done')"
  />
</template>
