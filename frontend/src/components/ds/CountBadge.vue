<script setup lang="ts">
import { computed } from 'vue'
import { cn } from '@/lib/utils'
import { SOFT_TONE, type Tone } from '@/lib/tones'

const props = withDefaults(
  defineProps<{ count: number; max?: number; tone?: Tone; showZero?: boolean }>(),
  { max: 99, tone: 'slate' },
)
const visible = computed(() => props.count > 0 || props.showZero)
const text = computed(() => (props.count > props.max ? `${props.max}+` : String(props.count)))
</script>

<template>
  <span
    v-if="visible"
    :aria-label="`${count}`"
    :class="
      cn(
        'ds-caption inline-grid h-5 min-w-5 shrink-0 place-items-center rounded-full px-1.5 tabular-nums',
        SOFT_TONE[tone],
      )
    "
    >{{ text }}</span
  >
</template>
