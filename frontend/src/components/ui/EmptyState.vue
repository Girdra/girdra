<script setup lang="ts">
import { computed } from 'vue'
import { Inbox, Sparkles, TriangleAlert, Unlink } from '@lucide/vue'
import { cn } from '@/lib/utils'

/**
 * `empty` : rien à afficher ; `first-use` : première utilisation ; `error` : chargement en échec ;
 * `source-missing` : la source legacy d'un item n'existe plus.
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
    class="grid min-w-0 place-items-center rounded-xl border border-dashed p-10 text-center"
  >
    <component :is="meta.icon" :class="cn('mb-3 size-8', meta.tone)" aria-hidden="true" />
    <p class="max-w-full font-semibold break-words">{{ title }}</p>
    <p class="mt-1 max-w-md text-sm break-words text-muted-foreground">{{ description }}</p>
    <div class="mt-4 flex flex-wrap justify-center gap-2"><slot /></div>
  </div>
</template>
