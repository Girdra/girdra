<script setup lang="ts">
import { compareText } from '@/i18n/format'

defineProps<{ tags?: string[]; label?: string }>()
</script>

<template>
  <span v-if="tags?.length" class="inline-flex min-w-0 flex-wrap gap-1" :aria-label="label">
    <span
      v-for="tag in [...new Set(tags)].sort(compareText)"
      :key="tag"
      class="ds-caption max-w-full truncate rounded-full border border-line-subtle bg-subtle px-2 py-0.5 text-fg-secondary"
      :title="tag"
    >
      {{ tag }}
    </span>
  </span>
</template>
