<script setup lang="ts">
import { externalUrl } from '@/lib/externalUrl'
import { ExternalLink, GitPullRequest } from '@lucide/vue'
import type { ItemPullRequest } from '@/lib/api'

const props = withDefaults(defineProps<{ pull: ItemPullRequest; compact?: boolean }>(), {
  compact: false,
})

function stateLabel() {
  if (props.pull.merged) return 'Fusionnée'
  if (props.pull.state === 'closed') return 'Fermée'
  return props.pull.draft ? 'Brouillon' : 'Ouverte'
}
</script>

<template>
  <a
    :href="externalUrl(pull.url)"
    target="_blank"
    rel="noopener noreferrer"
    :aria-label="`Pull Request #${pull.number} ${pull.title} — ${stateLabel()} — Ouvrir dans ${pull.repository}`"
    :title="`${pull.title} · ${pull.repository} · ${stateLabel()}`"
    class="ds-caption inline-flex max-w-full min-w-0 items-center gap-1 rounded-full border border-line-subtle bg-surface px-2 py-0.5 text-fg-secondary hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
    @click.stop
  >
    <GitPullRequest class="size-3 shrink-0" aria-hidden="true" />
    <span class="min-w-0 truncate"
      >#{{ pull.number }}<template v-if="!compact"> {{ pull.title }}</template></span
    >
    <span class="shrink-0">{{ stateLabel() }}</span>
    <ExternalLink class="size-2.5 shrink-0 text-fg-tertiary" aria-hidden="true" />
  </a>
</template>
