<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Button from './Button.vue'
import Modal from './Modal.vue'
import { t } from '@/i18n'

const props = defineProps<{
  open: boolean
  title: string
  label: string
  initial?: string
  confirmLabel?: string
  description?: string
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: []; submit: [name: string] }>()

const name = ref('')
const trimmed = computed(() => name.value.trim())

watch(
  () => props.open,
  (open) => {
    if (open) name.value = props.initial ?? ''
  },
  { immediate: true },
)

function submit() {
  if (trimmed.value && !props.busy) emit('submit', trimmed.value)
}
</script>

<template>
  <Modal :open="open" :title="title" :description="description" @close="emit('close')">
    <form class="space-y-4" @submit.prevent="submit">
      <label class="grid gap-1 text-sm">
        {{ label }}
        <input
          v-model="name"
          autofocus
          required
          maxlength="120"
          class="rounded-md border bg-background px-3 py-2"
          @focus="($event.target as HTMLInputElement).select()"
        />
      </label>
      <!-- Details below the field, for example what the save will keep. -->
      <slot />
      <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="busy || !trimmed">
          {{ busy ? t('common.saving') : (confirmLabel ?? t('common.save')) }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
