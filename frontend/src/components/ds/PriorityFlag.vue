<script setup lang="ts">
import { computed } from 'vue'
import { Flag } from '@/components/icons'
import { cn } from '@/lib/utils'
import type { PriorityLevel } from '@/lib/priority'
import { TEXT_TONE, type Tone } from '@/lib/tones'
import { t } from '@/i18n'

const LEVEL_TONE: Record<PriorityLevel, Tone> = {
  urgent: 'red',
  high: 'orange',
  normal: 'blue',
  low: 'slate',
}

/**
 * The label is always written; the filled flag tells urgency apart without the color.
 * A label without a level (an option removed from the list) stays neutral.
 */
const props = defineProps<{ label: string; level?: PriorityLevel; compact?: boolean }>()
const tone = computed(() => (props.level ? LEVEL_TONE[props.level] : 'slate'))
</script>

<template>
  <span
    :title="t('priority.label', { level: label.toLowerCase() })"
    :class="cn('ds-caption inline-flex max-w-32 min-w-0 items-center gap-1', TEXT_TONE[tone])"
  >
    <Flag
      class="size-3.5 shrink-0"
      :weight="level === 'urgent' ? 'fill' : 'light'"
      aria-hidden="true"
    />
    <span :class="compact ? 'sr-only' : 'min-w-0 truncate'">{{
      compact ? t('priority.label', { level: label.toLowerCase() }) : label
    }}</span>
  </span>
</template>
