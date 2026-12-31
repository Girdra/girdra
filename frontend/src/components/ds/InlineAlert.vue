<script setup lang="ts">
import { computed } from 'vue'
import { CircleCheck, CircleX, Info, RefreshCw, TriangleAlert, X } from '@lucide/vue'

/** `conflict` : conflit de version (409), l'élément a été modifié ailleurs. */
const props = defineProps<{
  variant: 'info' | 'success' | 'warning' | 'error' | 'conflict'
  title?: string
  dismissible?: boolean
}>()
const emit = defineEmits<{ dismiss: [] }>()

// Une icône différente par variante : la couleur ne porte pas le sens seule.
const META = {
  info: { icon: Info, box: 'border-line-subtle bg-info-subtle', tone: 'text-fg-info' },
  success: {
    icon: CircleCheck,
    box: 'border-line-subtle bg-success-subtle',
    tone: 'text-fg-success',
  },
  warning: {
    icon: TriangleAlert,
    box: 'border-line-subtle bg-warning-subtle',
    tone: 'text-fg-warning',
  },
  error: { icon: CircleX, box: 'border-line-danger bg-danger-subtle', tone: 'text-fg-danger' },
  conflict: {
    icon: RefreshCw,
    box: 'border-line-subtle bg-warning-subtle',
    tone: 'text-fg-warning',
  },
} as const

const meta = computed(() => META[props.variant])
const urgent = computed(() => props.variant === 'error' || props.variant === 'conflict')
</script>

<template>
  <div
    :role="urgent ? 'alert' : 'status'"
    :data-variant="variant"
    :class="['flex min-w-0 items-start gap-3 rounded-lg border px-3 py-2.5', meta.box]"
  >
    <component :is="meta.icon" :class="['mt-0.5 size-4 shrink-0', meta.tone]" aria-hidden="true" />
    <div class="ds-body-sm min-w-0 flex-1 break-words">
      <p v-if="title" :class="['ds-body-sm-strong', meta.tone]">{{ title }}</p>
      <div class="text-foreground"><slot /></div>
      <div v-if="$slots.action" class="mt-2 flex flex-wrap gap-2"><slot name="action" /></div>
    </div>
    <button
      v-if="dismissible"
      type="button"
      aria-label="Fermer le message"
      class="grid size-6 shrink-0 place-items-center rounded text-fg-secondary hover:bg-hover focus-visible:outline-2 focus-visible:outline-ring"
      @click="emit('dismiss')"
    >
      <X class="size-4" aria-hidden="true" />
    </button>
  </div>
</template>
