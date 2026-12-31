<script setup lang="ts">
import { Skeleton } from '@/components/ui/skeleton'
import { t } from '@/i18n'

/** Skeleton of a list row while loading; the container announces the wait. */
withDefaults(defineProps<{ count?: number }>(), { count: 1 })
</script>

<template>
  <div role="status" aria-busy="true" class="grid gap-1">
    <span class="sr-only">{{ t('common.loading') }}</span>
    <div v-for="n in count" :key="n" aria-hidden="true" class="flex h-10 items-center gap-3 px-2">
      <Skeleton class="size-4 shrink-0 rounded-full" />
      <Skeleton class="h-3.5 min-w-0 flex-1" />
      <Skeleton class="h-5 w-16 shrink-0 rounded-full" />
    </div>
  </div>
</template>
