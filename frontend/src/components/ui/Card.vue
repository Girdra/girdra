<script setup lang="ts">
import { Card as BaseCard } from '@/components/ui/card'
import { cn } from '@/lib/utils'
defineProps<{ class?: string }>()
</script>
<template>
  <BaseCard as="section" :class="cn('block gap-0 py-0', $props.class)">
    <slot />
  </BaseCard>
</template>
