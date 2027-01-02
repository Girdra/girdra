<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Check, Copy, Pin, PinOff, RefreshCw, ShieldOff } from '@/components/icons'
import { RouterLink } from 'vue-router'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Modal from '@/components/ui/Modal.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { useAppPins } from '@/composables/useAppPins'
import { useToast } from '@/composables/useToast'
import { findApp } from '@/lib/apps'
import {
  api,
  ApiError,
  type CalendarAllDayReminder,
  type CalendarFeed,
  type CalendarTimedReminder,
  type OrganizationFolder,
  type OrganizationList,
  type OrganizationSpace,
} from '@/lib/api'
import {
  ALL_DAY_REMINDER_OPTIONS,
  TIMED_REMINDER_OPTIONS,
  calendarGroups,
  subscriptionLinks,
} from '@/lib/calendarApp'
import { t } from '@/i18n'
import { MessageText } from '@/i18n/MessageText'
import { formatDate } from '@/i18n/format'

/**
 * Calendar app: a global iCal subscription to the due dates of Girdra. The included lists and the
 * reminders are chosen here, then a private address that can be revoked is published, and the
 * calendar (Apple, Google, Outlook) queries it by itself. Girdra only keeps the hash of the token:
 * the full address is only shown when it is created.
 */
const app = findApp('calendrier')!
const pins = useAppPins()
const toast = useToast()

const feed = ref<CalendarFeed | null>(null)
const lists = ref<OrganizationList[]>([])
const spaces = ref<OrganizationSpace[]>([])
const folders = ref<OrganizationFolder[]>([])
const loading = ref(true)
const error = ref('')
const saving = ref(false)

const selected = ref<string[]>([])
const allDayReminder = ref<CalendarAllDayReminder>('day-before-9h')
const timedReminder = ref<CalendarTimedReminder>('30m')

/** Address published during this visit: the only time it is known. */
const subscriptionURL = ref('')
const copied = ref(false)
const confirming = ref<'rotate' | 'revoke' | null>(null)

const groups = computed(() => calendarGroups(lists.value, spaces.value, folders.value))
const links = computed(() =>
  subscriptionURL.value ? subscriptionLinks(subscriptionURL.value) : null,
)
/** Saved lists that still exist: a list archived since then does not mark the page as changed. */
const savedSelection = ref<string[]>([])
const dirty = computed(() => {
  const current = feed.value
  if (!current) return false
  return (
    current.allDayReminder !== allDayReminder.value ||
    current.timedReminder !== timedReminder.value ||
    [...savedSelection.value].sort().join('\n') !== [...selected.value].sort().join('\n')
  )
})

function applyFeed(value: CalendarFeed) {
  feed.value = value
  const known = new Set(lists.value.map((list) => list.id))
  savedSelection.value = value.listIds.filter((id) => known.has(id))
  selected.value = [...savedSelection.value]
  allDayReminder.value = value.allDayReminder
  timedReminder.value = value.timedReminder
}

function message(cause: unknown, fallback: string) {
  if (cause instanceof ApiError && cause.status === 409) return t('calendarApp.conflict')
  return fallback
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [loadedLists, loadedSpaces, loadedFolders, loadedFeed] = await Promise.all([
      api.listOrganizationLists(),
      api.listOrganizationSpaces(),
      api.listOrganizationFolders(),
      api.calendarFeed(),
    ])
    lists.value = loadedLists
    spaces.value = loadedSpaces
    folders.value = loadedFolders
    applyFeed(loadedFeed)
  } catch {
    error.value = t('calendarApp.loadFailed')
  } finally {
    loading.value = false
  }
}

function toggleList(id: string, checked: boolean) {
  selected.value = checked
    ? [...new Set([...selected.value, id])]
    : selected.value.filter((value) => value !== id)
}

function toggleGroup(ids: string[], checked: boolean) {
  const next = new Set(selected.value)
  for (const id of ids) {
    if (checked) next.add(id)
    else next.delete(id)
  }
  selected.value = [...next]
}

async function save() {
  if (!feed.value || saving.value) return
  saving.value = true
  try {
    const updated = await toast.trackSave(
      api.updateCalendarFeed({
        version: feed.value.version,
        listIds: selected.value,
        allDayReminder: allDayReminder.value,
        timedReminder: timedReminder.value,
      }),
      { success: t('calendarApp.saved') },
    )
    if (updated) applyFeed(updated)
    else await load()
  } finally {
    saving.value = false
  }
}

async function confirmToken() {
  const action = confirming.value
  if (!feed.value || !action) return
  saving.value = true
  try {
    if (action === 'rotate') {
      const result = await api.rotateCalendarToken(feed.value.version)
      applyFeed(result.feed)
      subscriptionURL.value = new URL(result.path, window.location.origin).toString()
      copied.value = false
    } else {
      applyFeed(await api.revokeCalendarToken(feed.value.version))
      subscriptionURL.value = ''
      toast.success(t('calendarApp.revoked'))
    }
    confirming.value = null
  } catch (cause) {
    confirming.value = null
    toast.error(message(cause, t('calendarApp.updateFailed')))
    await load()
  } finally {
    saving.value = false
  }
}

/**
 * A first address is created without confirmation; replacing an active address must be confirmed.
 */
function requestRotate() {
  confirming.value = 'rotate'
  if (!feed.value?.active) void confirmToken()
}

async function copy() {
  try {
    await navigator.clipboard.writeText(subscriptionURL.value)
    copied.value = true
  } catch {
    toast.error(t('calendarApp.copyFailed'))
  }
}

const createdAt = computed(() =>
  feed.value?.tokenCreatedAt
    ? formatDate(feed.value.tokenCreatedAt, { dateStyle: 'long', timeStyle: 'short' })
    : '',
)

onMounted(load)
</script>

<template>
  <div class="mx-auto grid w-full max-w-4xl gap-4">
    <header class="flex flex-wrap items-end justify-between gap-3">
      <div class="flex min-w-0 items-center gap-3">
        <span
          class="grid size-10 shrink-0 place-items-center rounded-lg bg-hover text-ic-secondary"
          aria-hidden="true"
        >
          <component :is="app.icon" class="size-5" />
        </span>
        <div class="min-w-0">
          <nav :aria-label="t('topbar.breadcrumb')" class="text-sm text-muted-foreground">
            <RouterLink to="/apps" class="hover:underline">{{ t('nav.apps.title') }}</RouterLink>
          </nav>
          <h2 class="text-2xl font-semibold">{{ app.name }}</h2>
          <p class="text-sm text-muted-foreground">{{ app.description }}</p>
        </div>
      </div>
      <Button
        type="button"
        variant="outline"
        :aria-pressed="pins.isPinned(app.id)"
        :disabled="pins.saving.value"
        @click="pins.toggle(app.id)"
      >
        <PinOff v-if="pins.isPinned(app.id)" class="size-4" aria-hidden="true" />
        <Pin v-else class="size-4" aria-hidden="true" />
        {{ pins.isPinned(app.id) ? t('common.unpin') : t('calendarApp.pin') }}
      </Button>
    </header>

    <InlineAlert v-if="error" variant="error" :title="t('apps.calendar.title')">{{
      error
    }}</InlineAlert>
    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>

    <template v-else-if="feed">
      <Card class="grid gap-3 p-4" aria-labelledby="calendar-subscription-title">
        <div>
          <h2 id="calendar-subscription-title" class="font-semibold">
            {{ t('calendarApp.address') }}
          </h2>
          <p class="text-sm text-muted-foreground">
            {{ t('calendarApp.addressHint') }}
          </p>
        </div>

        <div v-if="subscriptionURL" class="grid gap-3" data-testid="calendar-url">
          <InlineAlert variant="info" :title="t('calendarApp.copyNow')">
            {{ t('calendarApp.copyNowHint') }}
          </InlineAlert>
          <div class="flex flex-wrap items-center gap-2">
            <code
              class="min-w-0 flex-1 rounded-md border border-line-subtle bg-hover px-3 py-2 text-xs break-all select-all"
              >{{ subscriptionURL }}</code
            >
            <Button type="button" variant="outline" size="sm" @click="copy">
              <Check v-if="copied" class="size-4" aria-hidden="true" />
              <Copy v-else class="size-4" aria-hidden="true" />
              {{ copied ? t('calendarApp.copied') : t('common.copy') }}
            </Button>
          </div>
          <div v-if="links" class="flex flex-wrap gap-2 text-sm">
            <a :href="links.webcal" class="font-medium underline">{{
              t('calendarApp.openApple')
            }}</a>
            <a :href="links.google" target="_blank" rel="noopener noreferrer" class="underline">{{
              t('calendarApp.addGoogle')
            }}</a>
            <a :href="links.outlook" target="_blank" rel="noopener noreferrer" class="underline">{{
              t('calendarApp.addOutlook')
            }}</a>
          </div>
        </div>
        <p v-else-if="feed.active" class="text-sm" data-testid="calendar-active">
          <MessageText message="calendarApp.active">
            <template #date>{{ createdAt }}</template>
            <template #token
              ><code>{{ `…${feed.tokenHint}.ics` }}</code></template
            >
          </MessageText>
        </p>
        <p v-else class="text-sm text-muted-foreground" data-testid="calendar-inactive">
          {{ t('calendarApp.noAddress') }}
        </p>

        <div class="flex flex-wrap gap-2">
          <Button type="button" :disabled="saving" @click="requestRotate">
            <RefreshCw class="size-4" aria-hidden="true" />
            {{ feed.active ? t('calendarApp.regenerate') : t('calendarApp.create') }}
          </Button>
          <Button
            v-if="feed.active"
            type="button"
            variant="outline"
            :disabled="saving"
            @click="confirming = 'revoke'"
          >
            <ShieldOff class="size-4" aria-hidden="true" />
            {{ t('common.revoke') }}
          </Button>
        </div>
      </Card>

      <Card class="grid gap-4 p-4" aria-labelledby="calendar-lists-title">
        <div>
          <h2 id="calendar-lists-title" class="font-semibold">
            {{ t('calendarApp.includedLists') }}
          </h2>
          <p class="text-sm text-muted-foreground">
            {{ t('calendarApp.includedHint') }}
          </p>
        </div>
        <p v-if="!groups.length" class="text-sm text-muted-foreground">
          {{ t('calendarApp.noLists') }}
        </p>
        <fieldset v-for="group in groups" :key="group.id" class="grid gap-2">
          <legend class="flex items-center gap-2 text-sm font-medium">
            <Checkbox
              :model-value="
                group.lists.every((list) => selected.includes(list.id))
                  ? true
                  : group.lists.some((list) => selected.includes(list.id))
                    ? 'indeterminate'
                    : false
              "
              :aria-label="t('calendarApp.allListsOf', { name: group.name })"
              @update:model-value="
                toggleGroup(
                  group.lists.map((list) => list.id),
                  $event === true,
                )
              "
            />
            {{ group.name }}
          </legend>
          <ul class="grid gap-1 pl-6 sm:grid-cols-2">
            <li v-for="list in group.lists" :key="list.id">
              <label class="flex items-center gap-2 text-sm">
                <Checkbox
                  :model-value="selected.includes(list.id)"
                  :aria-label="list.label"
                  @update:model-value="toggleList(list.id, $event === true)"
                />
                <span class="truncate">{{ list.label }}</span>
              </label>
            </li>
          </ul>
        </fieldset>
      </Card>

      <Card class="grid gap-4 p-4" aria-labelledby="calendar-reminders-title">
        <div>
          <h2 id="calendar-reminders-title" class="font-semibold">
            {{ t('calendarApp.reminders') }}
          </h2>
          <p class="text-sm text-muted-foreground">
            {{ t('calendarApp.remindersHint') }}
          </p>
        </div>
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="grid gap-1 text-sm">
            <span class="font-medium">{{ t('calendarApp.allDay') }}</span>
            <SelectField
              id="calendar-all-day-reminder"
              :model-value="allDayReminder"
              :options="ALL_DAY_REMINDER_OPTIONS"
              :aria-label="t('calendarApp.allDayReminder')"
              @update:model-value="allDayReminder = $event as CalendarAllDayReminder"
            />
          </label>
          <label class="grid gap-1 text-sm">
            <span class="font-medium">{{ t('calendarApp.timed') }}</span>
            <SelectField
              id="calendar-timed-reminder"
              :model-value="timedReminder"
              :options="TIMED_REMINDER_OPTIONS"
              :aria-label="t('calendarApp.timedReminder')"
              @update:model-value="timedReminder = $event as CalendarTimedReminder"
            />
          </label>
        </div>
      </Card>

      <div class="flex justify-end">
        <Button type="button" :disabled="!dirty || saving" @click="save">{{
          t('common.save')
        }}</Button>
      </div>
    </template>

    <Modal
      :open="confirming !== null && !(confirming === 'rotate' && !feed?.active)"
      :title="
        confirming === 'revoke'
          ? t('calendarApp.revokeConfirm')
          : t('calendarApp.regenerateConfirm')
      "
      :description="
        confirming === 'revoke' ? t('calendarApp.revokeHint') : t('calendarApp.regenerateHint')
      "
      @close="confirming = null"
    >
      <div class="flex justify-end gap-2">
        <Button type="button" variant="outline" @click="confirming = null">{{
          t('common.cancel')
        }}</Button>
        <Button type="button" :disabled="saving" @click="confirmToken">
          {{ confirming === 'revoke' ? t('common.revoke') : t('calendarApp.regenerateAction') }}
        </Button>
      </div>
    </Modal>
  </div>
</template>
