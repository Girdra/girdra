<script setup lang="ts">
import { computed } from 'vue'
import { Check, RotateCcw, Trash2 } from '@/components/icons'
import ItemActionsMenu from '@/components/menu/ItemActionsMenu.vue'
import ItemContextMenu from '@/components/menu/ItemContextMenu.vue'
import { eventMeta, notificationMenu, relativeTime, snoozeChoices } from '@/lib/inbox'
import { cn } from '@/lib/utils'
import type { GirdraNotification, InboxTab } from '@/types/api'
import { t } from '@/i18n'
import { notificationText } from '@/lib/api/messages'

/**
 * An Inbox notification: unread in bold with a dot, event, context, time and quick actions. It
 * points to the item by its id, without copying its data.
 */
const props = defineProps<{ notification: GirdraNotification; tab: InboxTab; selected: boolean }>()
const emit = defineEmits<{
  open: []
  toggleRead: []
  snooze: [until: string]
  archive: []
  restore: []
}>()

const meta = computed(() => eventMeta(props.notification.type))
const title = computed(() =>
  notificationText(
    props.notification.code,
    'title',
    props.notification.params,
    props.notification.title,
  ),
)
const body = computed(() =>
  notificationText(
    props.notification.code,
    'body',
    props.notification.params,
    props.notification.body,
  ),
)
const unread = computed(() => !props.notification.readAt)
const context = computed(
  () =>
    props.notification.context?.itemTitle ||
    (props.notification.itemId ? t('inbox.linkedItem') : ''),
)
const entries = computed(() => notificationMenu(props.notification, props.tab))
const cleared = computed(() => props.tab === 'cleared')

function run(id: string) {
  if (id === 'open') return emit('open')
  if (id === 'toggle-read') return emit('toggleRead')
  if (id === 'archive') return emit('archive')
  if (id === 'restore') return emit('restore')
  if (id.startsWith('snooze:')) {
    const choice = snoozeChoices().find((entry) => entry.id === id.slice('snooze:'.length))
    if (choice) emit('snooze', choice.until)
  }
}
const quick =
  'grid size-7 shrink-0 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none pointer-coarse:hidden pointer-fine:opacity-0 pointer-fine:group-hover:opacity-100 pointer-fine:group-focus-within:opacity-100'
</script>

<template>
  <ItemContextMenu
    :label="t('inbox.row.actions', { title: title })"
    :entries="entries"
    @select="run"
  >
    <li
      :data-unread="unread"
      :class="
        cn(
          'group flex min-w-0 items-start gap-2 rounded-lg border border-transparent px-2 py-2 hover:bg-hover',
          selected && 'border-line-brand bg-selected',
        )
      "
    >
      <span class="mt-1.5 grid size-2 shrink-0 place-items-center" aria-hidden="true">
        <span v-if="unread" class="size-2 rounded-full bg-brand" />
      </span>
      <button
        type="button"
        data-inbox-open
        class="flex min-w-0 flex-1 items-start gap-2 rounded-md text-left focus-visible:shadow-focus focus-visible:outline-none"
        :aria-current="selected ? 'true' : undefined"
        @click="emit('open')"
      >
        <component
          :is="meta.icon"
          class="mt-0.5 size-4 shrink-0 text-ic-secondary"
          aria-hidden="true"
        />
        <span class="min-w-0 flex-1">
          <span class="flex min-w-0 flex-wrap items-baseline gap-x-2">
            <span
              class="ds-body-sm min-w-0 flex-1 truncate max-sm:line-clamp-2 max-sm:whitespace-normal"
              :class="unread ? 'font-semibold text-foreground' : 'text-fg-secondary'"
              :title="title"
              >{{ title }}</span
            >
            <time class="ds-caption shrink-0 text-fg-tertiary" :datetime="notification.createdAt">{{
              relativeTime(notification.createdAt)
            }}</time>
          </span>
          <span v-if="body" class="ds-caption line-clamp-2 break-words text-fg-secondary">{{
            body
          }}</span>
          <span class="ds-caption mt-0.5 flex min-w-0 items-center gap-1.5 text-fg-tertiary">
            <span class="shrink-0">{{ meta.label }}</span>
            <template v-if="context">
              <span aria-hidden="true">·</span>
              <span class="min-w-0 truncate" :title="context">{{ context }}</span>
            </template>
            <span v-if="unread" class="sr-only">{{ t('inbox.row.unread') }}</span>
          </span>
        </span>
      </button>
      <!-- On a touch screen, the quick actions are in the menu: a single target per row. -->
      <div class="flex shrink-0 items-center gap-0.5">
        <button
          type="button"
          :class="quick"
          :aria-label="
            notification.readAt
              ? t('inbox.row.markUnreadNamed', { title: title })
              : t('inbox.row.markReadNamed', { title: title })
          "
          @click.stop="emit('toggleRead')"
        >
          <Check class="size-4" aria-hidden="true" />
        </button>
        <button
          v-if="cleared"
          type="button"
          :class="quick"
          :aria-label="t('inbox.row.restore', { title: title })"
          @click.stop="emit('restore')"
        >
          <RotateCcw class="size-4" aria-hidden="true" />
        </button>
        <button
          v-else
          type="button"
          :class="quick"
          :aria-label="t('inbox.row.clear', { title: title })"
          @click.stop="emit('archive')"
        >
          <Trash2 class="size-4" aria-hidden="true" />
        </button>
        <ItemActionsMenu
          :label="t('inbox.row.actions', { title: title })"
          :entries="entries"
          @select="run"
        />
      </div>
    </li>
  </ItemContextMenu>
</template>
