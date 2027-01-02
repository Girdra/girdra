<script setup lang="ts">
import { externalUrl } from '@/lib/externalUrl'
import { ExternalLink, GitPullRequest } from '@/components/icons'
import type { ItemPullRequest } from '@/lib/api'
import { t } from '@/i18n'

const props = withDefaults(defineProps<{ pull: ItemPullRequest; compact?: boolean }>(), {
  compact: false,
})

function stateLabel() {
  if (props.pull.merged) return t('links.state.merged')
  if (props.pull.state === 'closed') return t('links.state.closed')
  return props.pull.draft ? t('pullRequests.draft') : t('links.state.open')
}
</script>

<template>
  <a
    :href="externalUrl(pull.url)"
    target="_blank"
    rel="noopener noreferrer"
    :aria-label="
      t('pullRequests.badge', {
        number: pull.number,
        title: pull.title,
        state: stateLabel(),
        repository: pull.repository,
      })
    "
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
