<script setup lang="ts">
import { computed } from 'vue'
import { Inbox, Sparkles, TriangleAlert, Unlink } from '@/components/icons'
import { cn } from '@/lib/utils'

/**
 * `empty`: nothing to show; `first-use`: first use; `error`: loading failed; `source-missing`: the
 * legacy source of an item no longer exists.
 */
const props = withDefaults(
  defineProps<{
    title: string
    description: string
    kind?: 'empty' | 'first-use' | 'error' | 'source-missing'
  }>(),
  { kind: 'empty' },
)
const META = {
  empty: { icon: Inbox, tone: 'text-ic-secondary' },
  'first-use': { icon: Sparkles, tone: 'text-ic-brand' },
  error: { icon: TriangleAlert, tone: 'text-fg-danger' },
  'source-missing': { icon: Unlink, tone: 'text-fg-warning' },
} as const
const meta = computed(() => META[props.kind])
</script>
<template>
  <div
    :role="kind === 'error' ? 'alert' : undefined"
    :data-kind="kind"
    class="grid min-w-0 place-items-center rounded-lg border border-dashed p-10 text-center"
  >
    <component :is="meta.icon" :class="cn('mb-3 size-8', meta.tone)" aria-hidden="true" />
    <p class="max-w-full font-semibold break-words">{{ title }}</p>
    <p class="mt-1 max-w-md text-sm break-words text-muted-foreground">{{ description }}</p>
    <div class="mt-4 flex flex-wrap justify-center gap-2"><slot /></div>
  </div>
</template>
