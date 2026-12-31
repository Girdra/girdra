<script setup lang="ts">
import StatusIcon from '@/components/ds/StatusIcon.vue'
import TagChips from '@/components/ds/TagChips.vue'
import PublicIdCopy from '@/components/ds/PublicIdCopy.vue'
import ItemActionsMenu from '@/components/menu/ItemActionsMenu.vue'
import ItemContextMenu from '@/components/menu/ItemContextMenu.vue'
import { useListContext } from '@/composables/useListContext'
import type { OrganizationItem } from '@/lib/api'
import { itemTitle } from '@/lib/listViews'
import { sourcePath } from '@/lib/sourceLinks'
import type { StatusKind } from '@/lib/statusKind'
import type { Tone } from '@/lib/tones'

/** Un élément du calendrier : s'ouvre au clic, ou mène à son écran métier quand il en reflète un. */
defineProps<{
  item: OrganizationItem
  kind: StatusKind
  tone?: Tone | undefined
  tagFieldId?: string
}>()
const emit = defineEmits<{ open: [] }>()
const { menuFor, runMenu } = useListContext()
</script>

<template>
  <ItemContextMenu
    :label="`Actions de l’élément ${itemTitle(item)}`"
    :entries="menuFor(item)"
    @select="runMenu(item, $event)"
  >
    <div class="group flex min-w-0 flex-wrap items-center gap-1.5">
      <StatusIcon :kind="kind" :tone="tone" class="size-3.5 shrink-0" decorative />
      <PublicIdCopy v-if="item.publicId" :public-id="item.publicId" />
      <RouterLink
        v-if="sourcePath(item)"
        :to="sourcePath(item)!"
        class="min-w-0 truncate text-fg-brand hover:underline focus-visible:shadow-focus focus-visible:outline-none"
        :title="itemTitle(item)"
        @click.stop
      >
        {{ itemTitle(item) }}
      </RouterLink>
      <button
        v-else
        type="button"
        class="min-w-0 truncate text-left focus-visible:shadow-focus focus-visible:outline-none"
        :title="itemTitle(item)"
        @click="emit('open')"
      >
        {{ itemTitle(item) }}
      </button>
      <TagChips
        v-if="tagFieldId"
        :tags="item.fields?.[tagFieldId]?.type === 'tags' ? item.fields[tagFieldId]?.options : []"
        :label="`Tags de ${itemTitle(item)}`"
      />
      <ItemActionsMenu
        :label="`Actions de l’élément ${itemTitle(item)}`"
        :entries="menuFor(item)"
        @select="runMenu(item, $event)"
      />
    </div>
  </ItemContextMenu>
</template>
