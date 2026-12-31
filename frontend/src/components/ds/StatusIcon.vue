<script setup lang="ts">
import { computed } from 'vue'
import { STATUS_KIND_LABEL, type StatusKind } from '@/lib/statusKind'
import { cn } from '@/lib/utils'
import { TEXT_TONE, type Tone } from '@/lib/tones'

/**
 * Chaque statut a sa propre forme (cercle vide, demi, trois quarts, coche, barre, pointillé) :
 * la couleur ne porte jamais l'information seule.
 */
const props = defineProps<{ kind: StatusKind; tone?: Tone; label?: string; decorative?: boolean }>()
const name = computed(() => props.label ?? STATUS_KIND_LABEL[props.kind])
</script>

<template>
  <svg
    viewBox="0 0 16 16"
    fill="none"
    :class="cn('size-4 shrink-0', TEXT_TONE[props.tone ?? 'slate'])"
    :role="decorative ? undefined : 'img'"
    :aria-label="decorative ? undefined : name"
    :aria-hidden="decorative ? 'true' : undefined"
    :data-kind="kind"
  >
    <circle
      v-if="kind !== 'done'"
      cx="8"
      cy="8"
      r="6"
      stroke="currentColor"
      stroke-width="1.5"
      :stroke-dasharray="kind === 'later' ? '2.4 2.4' : undefined"
    />
    <path v-if="kind === 'doing'" d="M8 2a6 6 0 0 1 0 12z" fill="currentColor" />
    <path v-if="kind === 'review'" d="M8 8V2a6 6 0 1 1-6 6z" fill="currentColor" />
    <path
      v-if="kind === 'blocked'"
      d="M5 8h6"
      stroke="currentColor"
      stroke-width="1.8"
      stroke-linecap="round"
    />
    <template v-if="kind === 'done'">
      <circle cx="8" cy="8" r="7" fill="currentColor" />
      <path
        d="M5 8.2l2 2 4-4.4"
        class="stroke-surface"
        stroke-width="1.6"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </template>
  </svg>
</template>
