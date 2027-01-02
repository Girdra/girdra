<script setup lang="ts">
import type { Component } from 'vue'
import { Tag } from '@/components/icons'
import { cn } from '@/lib/utils'
import { SOFT_TONE, type Tone } from '@/lib/tones'

/** Item type: icon, name and tone come from the configuration of the type. */
const props = defineProps<{ name: string; icon?: Component; tone?: Tone; compact?: boolean }>()
</script>

<template>
  <span
    :title="name"
    :class="
      cn(
        'ds-caption inline-flex h-6 max-w-48 min-w-0 items-center gap-1 rounded-md px-1.5',
        SOFT_TONE[props.tone ?? 'slate'],
      )
    "
  >
    <component :is="icon ?? Tag" class="size-3.5 shrink-0" aria-hidden="true" />
    <span :class="compact ? 'sr-only' : 'min-w-0 truncate'">{{ name }}</span>
  </span>
</template>
