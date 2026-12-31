<script setup lang="ts">
import { cn } from '@/lib/utils'
import { SOFT_TONE, SOLID_TONE, type Tone } from '@/lib/tones'
import type { StatusKind } from '@/lib/statusKind'
import StatusIcon from './StatusIcon.vue'

/**
 * Statut d'un item. `soft` : pastille teintée avec l'icône du statut ;
 * `dot` : texte neutre précédé d'un point teinté (listes denses).
 */
const props = withDefaults(
  defineProps<{ label: string; kind: StatusKind; tone?: Tone; variant?: 'soft' | 'dot' }>(),
  { variant: 'soft' },
)
</script>

<template>
  <span
    :title="label"
    :class="
      cn(
        'ds-caption inline-flex h-6 max-w-48 min-w-0 items-center gap-1.5 rounded-full px-2',
        props.variant === 'soft' ? SOFT_TONE[props.tone ?? 'slate'] : 'text-fg-secondary',
      )
    "
  >
    <StatusIcon v-if="variant === 'soft'" :kind="kind" decorative />
    <span
      v-else
      aria-hidden="true"
      :class="cn('size-2 shrink-0 rounded-full', SOLID_TONE[props.tone ?? 'slate'])"
    />
    <span class="min-w-0 truncate">{{ label }}</span>
  </span>
</template>
