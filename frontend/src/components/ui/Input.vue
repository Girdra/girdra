<script setup lang="ts">
import { ref } from 'vue'
import { Input as BaseInput } from '@/components/ui/input'
import { cn } from '@/lib/utils'

defineProps<{
  modelValue?: string | number
  type?: string
  placeholder?: string
  required?: boolean
  min?: string
  class?: string
}>()
defineEmits<{ 'update:modelValue': [value: string] }>()

const input = ref<InstanceType<typeof BaseInput> | null>(null)

defineExpose({
  focus: () => (input.value?.$el as HTMLElement | undefined)?.focus(),
})
</script>

<template>
  <BaseInput
    ref="input"
    :model-value="modelValue"
    :type="type ?? 'text'"
    :placeholder="placeholder"
    :required="required"
    :min="min"
    :class="cn('h-10 rounded-lg bg-background px-3 py-2 text-base md:text-sm', $props.class)"
    @input="$emit('update:modelValue', ($event.target as HTMLInputElement).value)"
  />
</template>
