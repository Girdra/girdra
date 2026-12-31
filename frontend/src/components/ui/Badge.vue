<script setup lang="ts">
import { Badge as BaseBadge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

const props = defineProps<{ class?: string; variant?: 'default' | 'outline' | 'success' }>()
</script>
<template>
  <BaseBadge
    :variant="props.variant === 'outline' ? 'outline' : 'secondary'"
    :class="
      cn(
        'rounded-full px-2.5 py-0.5 text-xs font-semibold',
        (props.variant ?? 'default') === 'default' && 'border-transparent bg-secondary',
        props.variant === 'success' &&
          'border-transparent bg-emerald-500/15 text-emerald-700 dark:text-emerald-300',
        props.class,
      )
    "
    ><slot
  /></BaseBadge>
</template>
