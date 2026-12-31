<script setup lang="ts">
import { computed } from 'vue'
import { Flag } from '@lucide/vue'
import { cn } from '@/lib/utils'
import { TEXT_TONE, type Tone } from '@/lib/tones'

export type Priority =
  'urgent' | 'high' | 'normal' | 'low' | 'Urgente' | 'Haute' | 'Normale' | 'Basse'

const META: Record<Priority, { label: string; tone: Tone }> = {
  urgent: { label: 'Urgente', tone: 'red' },
  high: { label: 'Haute', tone: 'orange' },
  normal: { label: 'Normale', tone: 'blue' },
  low: { label: 'Basse', tone: 'slate' },
  Urgente: { label: 'Urgente', tone: 'red' },
  Haute: { label: 'Haute', tone: 'orange' },
  Normale: { label: 'Normale', tone: 'blue' },
  Basse: { label: 'Basse', tone: 'slate' },
}

/** Le niveau est écrit en toutes lettres ; le drapeau plein distingue l'urgence sans la couleur. */
const props = defineProps<{ level: Priority; compact?: boolean }>()
const meta = computed(() => META[props.level])
</script>

<template>
  <span
    :title="`Priorité ${meta.label.toLowerCase()}`"
    :class="cn('ds-caption inline-flex max-w-32 min-w-0 items-center gap-1', TEXT_TONE[meta.tone])"
  >
    <Flag
      :class="cn('size-3.5 shrink-0', level === 'urgent' && 'fill-current')"
      aria-hidden="true"
    />
    <span :class="compact ? 'sr-only' : 'min-w-0 truncate'">{{
      compact ? `Priorité ${meta.label.toLowerCase()}` : meta.label
    }}</span>
  </span>
</template>
