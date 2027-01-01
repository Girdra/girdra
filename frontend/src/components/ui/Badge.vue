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
        'rounded-md px-2 py-0.5 text-xs font-medium',
        (props.variant ?? 'default') === 'default' && 'border-transparent bg-secondary',
        props.variant === 'success' && 'border-transparent bg-tag-green text-tag-green-fg',
        props.class,
      )
    "
    ><slot
  /></BaseBadge>
</template>
