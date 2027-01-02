<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { Bell, Check, RefreshCw, SlidersHorizontal } from '@/components/icons'
import InboxDevices from '@/components/inbox/InboxDevices.vue'
import InboxItemPane from '@/components/inbox/InboxItemPane.vue'
import InboxRow from '@/components/inbox/InboxRow.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import Button from '@/components/ui/Button.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import Modal from '@/components/ui/Modal.vue'
import Popover from '@/components/ui/Popover.vue'
import { useInboxBadge } from '@/composables/useInboxBadge'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import { useMediaQuery } from '@/composables/useMediaQuery'
import { useNotifications } from '@/composables/useNotifications'
import { groupNotifications, INBOX_TABS, neighbourOf, orderNotifications } from '@/lib/inbox'
import type { GirdraNotification, InboxPreferences, InboxTab } from '@/types/api'
import { t } from '@/i18n'

/**
 * Inbox: a place to process things. Notifications point to their items without copying them; the
 * item opens next to the list, and processing a notification keeps the context (the next one is
 * selected).
 */
const notifier = useNotifications()
const {
  notifications,
  subscriptions,
  unreadCount,
  loading,
  error,
  inboxPreferences,
  saveInboxPreferences,
} = notifier
const badge = useInboxBadge()

const tab = ref<InboxTab>('primary')
const selectedId = ref('')
/** Notifications processed in this tab: they leave the list without waiting for a reload. */
const gone = ref(new Set<string>())
const wide = useMediaQuery('(min-width: 1280px)')

const preferences = computed(() => inboxPreferences.value)
const visibleTabs = computed(() =>
  INBOX_TABS.filter((entry) => entry.id !== 'all' || preferences.value.showAll),
)
const ordered = computed(() =>
  orderNotifications(
    notifications.value.filter((entry) => !gone.value.has(entry.id)),
    preferences.value.sort,
  ),
)
const groups = computed(() => groupNotifications(ordered.value, preferences.value.groupBy))
const displayOrder = computed(() => groups.value.flatMap((group) => group.items))
const selected = computed(() => displayOrder.value.find((entry) => entry.id === selectedId.value))
// Next to the list on a large screen; otherwise, or in full screen, in a dialog.
const paneInline = computed(() => wide.value && preferences.value.openMode === 'inline')

const preferencesModel = ref<InboxPreferences>({ ...inboxPreferences.value })
watch(preferencesModel, (value) => saveInboxPreferences(value), { deep: true })

async function reload() {
  gone.value = new Set()
  await notifier.loadInbox(tab.value)
  if (selectedId.value && !notifications.value.some((entry) => entry.id === selectedId.value))
    selectedId.value = ''
}
useLiveRefresh(() => void reload())
function chooseTab(next: InboxTab) {
  tab.value = next
  selectedId.value = ''
}
watch(tab, () => void reload())
onMounted(() => {
  void reload()
  void notifier.loadSubscriptions()
})

function open(notification: GirdraNotification) {
  selectedId.value = notification.id
  if (!notification.readAt) void notifier.markRead(notification).then(() => badge.refresh())
}

/** Processes a notification: the next one takes its place in the pane, nothing is lost. */
async function process(
  notification: GirdraNotification,
  action: () => Promise<void>,
  leaves = true,
) {
  const next = neighbourOf(displayOrder.value, notification.id)
  notifier.clearError()
  await action()
  if (error.value) return
  if (leaves) gone.value = new Set([...gone.value, notification.id])
  if (selectedId.value === notification.id)
    selectedId.value = leaves ? (next ?? '') : selectedId.value
  void badge.refresh()
}
const toggleRead = (n: GirdraNotification) =>
  process(n, () => notifier.setRead(n, !n.readAt), false)
const snoozeUntil = (n: GirdraNotification, until: string) =>
  process(n, () => notifier.snooze(n, until), tab.value !== 'all')
const clear = (n: GirdraNotification) => process(n, () => notifier.archive(n))
const bringBack = (n: GirdraNotification) => process(n, () => notifier.restore(n))
async function readAll() {
  await notifier.markAllRead()
  void badge.refresh()
}

/** Up and down arrows: from one notification to another without leaving the keyboard. */
function moveFocus(event: KeyboardEvent) {
  if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
  const target = event.target as HTMLElement
  if (!target.matches('[data-inbox-open]')) return
  const buttons = [
    ...(event.currentTarget as HTMLElement).querySelectorAll<HTMLElement>('[data-inbox-open]'),
  ]
  const next = buttons[buttons.indexOf(target) + (event.key === 'ArrowDown' ? 1 : -1)]
  if (!next) return
  event.preventDefault()
  next.focus()
}
function moveTab(event: KeyboardEvent, index: number) {
  const delta = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
  if (!delta) return
  const next =
    visibleTabs.value[(index + delta + visibleTabs.value.length) % visibleTabs.value.length]!
  event.preventDefault()
  chooseTab(next.id)
  void nextTick(() => document.getElementById(`inbox-tab-${next.id}`)?.focus())
}

const EMPTY: Record<InboxTab, string> = {
  primary: t('inbox.empty.primary'),
  other: t('inbox.empty.other'),
  later: t('inbox.empty.later'),
  cleared: t('inbox.empty.cleared'),
  all: t('inbox.empty.all'),
}
const select = 'rounded-md border border-line-input bg-surface px-2 py-1'
</script>

<template>
  <div class="space-y-4">
    <header class="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end sm:justify-between">
      <div>
        <p class="ds-caption text-fg-secondary" aria-live="polite">
          {{ t('inbox.unreadCount', { count: unreadCount }) }}
        </p>
        <h2 class="ds-title-md">{{ t('nav.inbox.title') }}</h2>
      </div>
      <div class="flex flex-wrap items-center gap-2 [&>button]:min-h-11 [&>button]:sm:min-h-9">
        <Button
          variant="outline"
          size="sm"
          class="max-sm:size-11 max-sm:justify-center max-sm:px-0"
          :disabled="loading"
          @click="reload"
        >
          <RefreshCw class="size-4" aria-hidden="true" /><span class="max-sm:sr-only">{{
            t('common.refresh')
          }}</span>
        </Button>
        <Button
          v-if="unreadCount && tab !== 'cleared'"
          variant="outline"
          size="sm"
          class="max-sm:size-11 max-sm:justify-center max-sm:px-0"
          @click="readAll"
        >
          <Check class="size-4" aria-hidden="true" /><span class="max-sm:sr-only">{{
            t('inbox.markAllRead')
          }}</span>
        </Button>
        <Popover
          :label="t('inbox.display')"
          align="end"
          panel-class="w-72"
          trigger-class="max-sm:size-11 max-sm:justify-center max-sm:px-0"
        >
          <template #trigger
            ><SlidersHorizontal class="size-3.5" aria-hidden="true" /><span
              class="max-sm:sr-only"
              >{{ t('inbox.display') }}</span
            ></template
          >
          <div class="grid gap-3 text-sm">
            <label class="flex items-center gap-2"
              ><input v-model="preferencesModel.showAll" type="checkbox" />{{
                t('inbox.showAllTab')
              }}</label
            >
            <label class="grid gap-1"
              >{{ t('viewBar.sort') }}
              <SelectField
                v-model="preferencesModel.sort"
                :class="select"
                :options="[
                  { value: 'newest', label: t('inbox.newestFirst') },
                  { value: 'oldest', label: t('inbox.oldestFirst') },
                ]"
              />
            </label>
            <label class="grid gap-1"
              >{{ t('viewBar.group') }}
              <SelectField
                v-model="preferencesModel.groupBy"
                :class="select"
                :options="[
                  { value: 'date', label: t('inbox.byDate') },
                  { value: 'context', label: t('inbox.byItem') },
                  { value: 'none', label: t('inbox.noGroup') },
                ]"
              />
            </label>
            <label class="grid gap-1"
              >{{ t('inbox.openMode') }}
              <SelectField
                v-model="preferencesModel.openMode"
                :class="select"
                :options="[
                  { value: 'inline', label: t('inbox.openAside') },
                  { value: 'fullscreen', label: t('hierarchy.openMode.fullscreen') },
                ]"
              />
            </label>
          </div>
        </Popover>
        <Popover
          :label="t('inbox.thisDevice')"
          align="end"
          panel-class="w-auto"
          trigger-class="max-sm:size-11 max-sm:justify-center max-sm:px-0"
        >
          <template #trigger
            ><Bell class="size-3.5" aria-hidden="true" /><span class="max-sm:sr-only">{{
              t('inbox.device')
            }}</span></template
          >
          <InboxDevices
            :subscriptions="subscriptions"
            @enable="notifier.enablePush"
            @test="notifier.testNotification"
            @revoke="notifier.revokePush"
          />
        </Popover>
      </div>
    </header>

    <InlineAlert v-if="error" variant="error" :title="t('common.actionFailedTitle')">
      {{ error }}
      <template #action>
        <Button size="sm" variant="outline" @click="reload">{{ t('common.retry') }}</Button>
      </template>
    </InlineAlert>

    <div
      role="tablist"
      :aria-label="t('inbox.tabs')"
      class="flex gap-0.5 overflow-x-auto border-b border-line-subtle [scrollbar-width:none] sm:flex-wrap sm:gap-1 sm:overflow-visible [&::-webkit-scrollbar]:hidden"
    >
      <button
        v-for="(entry, index) in visibleTabs"
        :id="`inbox-tab-${entry.id}`"
        :key="entry.id"
        type="button"
        role="tab"
        :aria-selected="tab === entry.id"
        aria-controls="inbox-panel"
        :tabindex="tab === entry.id ? 0 : -1"
        class="ds-body-sm -mb-px shrink-0 border-b-2 px-1.5 py-2 focus-visible:shadow-focus focus-visible:outline-none sm:px-3"
        :class="
          tab === entry.id
            ? 'border-brand font-semibold text-foreground'
            : 'border-transparent text-fg-secondary hover:text-foreground'
        "
        @click="chooseTab(entry.id)"
        @keydown="moveTab($event, index)"
      >
        {{ entry.label }}
      </button>
    </div>

    <div
      id="inbox-panel"
      role="tabpanel"
      :aria-labelledby="`inbox-tab-${tab}`"
      class="grid items-start gap-4"
      :class="paneInline && 'xl:grid-cols-[minmax(22rem,36rem)_minmax(0,1fr)]'"
    >
      <div class="min-w-0">
        <SkeletonRow v-if="loading && !notifications.length" :count="5" />
        <EmptyState
          v-else-if="!displayOrder.length"
          :kind="tab === 'primary' ? 'first-use' : 'empty'"
          :title="tab === 'primary' ? t('inbox.nothingToDo') : t('inbox.none')"
          :description="EMPTY[tab]"
        />
        <div v-else class="space-y-4" @keydown="moveFocus">
          <section
            v-for="group in groups"
            :key="group.key"
            :aria-label="group.label || t('inbox.title')"
          >
            <h3 v-if="group.label" class="ds-overline mb-1 px-2 text-fg-tertiary">
              {{ group.label }}
            </h3>
            <ul class="grid gap-0.5">
              <InboxRow
                v-for="notification in group.items"
                :key="notification.id"
                :notification="notification"
                :tab="tab"
                :selected="notification.id === selectedId"
                @open="open(notification)"
                @toggle-read="toggleRead(notification)"
                @snooze="snoozeUntil(notification, $event)"
                @archive="clear(notification)"
                @restore="bringBack(notification)"
              />
            </ul>
          </section>
        </div>
      </div>

      <aside
        v-if="paneInline"
        class="sticky top-4 hidden min-h-[calc(100dvh-8rem)] rounded-xl border border-line-subtle bg-surface xl:block xl:max-h-[calc(100dvh-8rem)]"
      >
        <InboxItemPane v-if="selected" :notification="selected" @close="selectedId = ''" />
        <EmptyState
          v-else
          class="m-4 border-0"
          :title="t('inbox.selectOne')"
          :description="t('inbox.selectOneHint')"
        />
      </aside>
    </div>

    <Modal
      :open="!paneInline && Boolean(selected)"
      :title="t('inbox.pane.title')"
      bare
      :size="preferences.openMode === 'fullscreen' ? 'fullscreen' : 'default'"
      :placement="preferences.openMode === 'fullscreen' ? 'center' : 'right'"
      @close="selectedId = ''"
    >
      <InboxItemPane v-if="selected" :notification="selected" @close="selectedId = ''" />
    </Modal>
  </div>
</template>
