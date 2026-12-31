<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, ref, watch } from 'vue'
import Modal from '@/components/ui/Modal.vue'
import FieldsManager from '@/components/views/lists/FieldsManager.vue'
import StatusesEditor from '@/components/views/lists/StatusesEditor.vue'
import { useListSettings } from '@/composables/useListSettings'
import { api, ApiError, createItemPrefix, listItemPrefixes } from '@/lib/api'
import type { ItemOpenMode, OrganizationField, OrganizationItem, OrganizationList } from '@/lib/api'
import type { SavedView } from '@/types/api'
import { t } from '@/i18n'

/** Settings of a list: how items open, statuses, commands and shortcuts. */
const props = defineProps<{
  open: boolean
  list: OrganizationList | undefined
  readonly: boolean
  savedViews: SavedView[]
  dashboards: Awaited<ReturnType<typeof api.listProductivityDashboards>>
  reload: (silent?: boolean) => Promise<void>
}>()
const lists = defineModel<OrganizationList[]>('lists', { required: true })
const items = defineModel<Record<string, OrganizationItem[]>>('items', { required: true })
const fields = defineModel<OrganizationField[]>('fields', { required: true })
const emit = defineEmits<{ close: []; openMode: [mode: ItemOpenMode] }>()

const statuses = computed(() => props.list?.statuses ?? [])
const visibleCommands = computed(() => props.list?.commands ?? [])
const prefixes = ref<string[]>([])
const prefixDraft = ref('')
const prefixError = ref('')
const prefixBusy = ref(false)
watch(
  () => props.open,
  async (open) => {
    if (open) prefixes.value = await listItemPrefixes().catch(() => [])
  },
)
async function addPrefix() {
  if (prefixBusy.value) return
  prefixBusy.value = true
  prefixError.value = ''
  try {
    prefixes.value = await createItemPrefix(prefixDraft.value.trim().toUpperCase())
    prefixDraft.value = ''
  } catch (error) {
    prefixError.value = error instanceof ApiError ? error.message : t('listSettings.prefixFailed')
  } finally {
    prefixBusy.value = false
  }
}
async function savePrefix(prefix: string) {
  if (!props.list || prefixBusy.value) return
  prefixBusy.value = true
  prefixError.value = ''
  try {
    const saved = await api.updateOrganizationList(props.list, props.list.commands ?? [], {
      itemPrefix: prefix,
    })
    lists.value = lists.value.map((list) => (list.id === saved.id ? saved : list))
  } catch (error) {
    prefixError.value = error instanceof ApiError ? error.message : t('listSettings.prefixFailed')
    if (error instanceof ApiError && error.status === 409) await props.reload(true)
  } finally {
    prefixBusy.value = false
  }
}
// Sets are stored on the list they were saved from; offer them on every other list.
const otherStatusSets = computed(() =>
  lists.value
    .filter((other) => other.id !== props.list?.id)
    .flatMap((other) =>
      (other.statusSets ?? []).map((set) => ({ listId: other.id, listName: other.name, set })),
    ),
)
const {
  commandDraft,
  savingCommands,
  commandError,
  commandFormOpen,
  commandShortcutError,
  commandKindLabel,
  beginCommandEdit,
  saveCommand,
  toggleCommand,
  removeCommand,
  statusesBusy,
  statusesError,
  saveStatuses,
  closingStatusBusy,
  closingStatusError,
  saveClosingStatus,
} = useListSettings({
  list: () => props.list,
  lists,
  items,
  reload: (silent) => props.reload(silent),
})
</script>

<template>
  <Modal
    :open="open"
    :title="t('listSettings.title')"
    :description="list?.name"
    size="wide"
    @close="emit('close')"
  >
    <div v-if="list" class="space-y-6">
      <section class="space-y-2">
        <h3 class="font-semibold">{{ t('listSettings.openMode') }}</h3>
        <SelectField
          :model-value="list.itemOpenMode ?? 'panel'"
          :aria-label="t('hierarchy.openMode')"
          :options="[
            { value: 'panel', label: t('hierarchy.openMode.panel') },
            { value: 'modal', label: t('hierarchy.openMode.modal') },
            { value: 'fullscreen', label: t('hierarchy.openMode.fullscreen') },
          ]"
          @update:model-value="emit('openMode', $event as ItemOpenMode)"
        />
      </section>
      <section v-if="!readonly" class="space-y-2">
        <h3 class="font-semibold">{{ t('listSettings.prefixes') }}</h3>
        <p class="text-sm text-muted-foreground">
          {{ t('listSettings.prefixesHint') }}
        </p>
        <SelectField
          :model-value="list.itemPrefix ?? ''"
          :disabled="prefixBusy"
          :aria-label="t('listSettings.defaultPrefix')"
          :options="prefixes.map((prefix) => ({ value: prefix, label: prefix }))"
          @update:model-value="savePrefix"
        />
        <form class="flex gap-2" @submit.prevent="addPrefix">
          <input
            v-model="prefixDraft"
            :aria-label="t('listSettings.newPrefix')"
            :placeholder="t('listSettings.prefixExample')"
            class="w-full min-w-0 rounded-md border bg-background px-3 py-2"
          />
          <button
            type="submit"
            :disabled="prefixBusy || !prefixDraft.trim()"
            class="shrink-0 rounded-md bg-primary px-3 py-2 text-primary-foreground"
          >
            {{ t('common.create') }}
          </button>
        </form>
        <p v-if="prefixError" role="alert" class="text-sm text-destructive">{{ prefixError }}</p>
      </section>
      <section v-if="!readonly" class="space-y-2">
        <h3 class="font-semibold">{{ t('common.statuses') }}</h3>
        <StatusesEditor
          :statuses="statuses"
          :status-sets="list.statusSets"
          :other-status-sets="otherStatusSets"
          :busy="statusesBusy"
          :error="statusesError"
          @save="saveStatuses"
        />
      </section>
      <section v-if="!readonly" class="space-y-2">
        <h3 class="font-semibold">{{ t('listSettings.pullRequestClose') }}</h3>
        <p class="text-sm text-muted-foreground">
          {{ t('listSettings.pullRequestCloseHint') }}
        </p>
        <SelectField
          :model-value="list.pullRequestClosingStatusId ?? ''"
          :disabled="closingStatusBusy"
          :aria-label="t('listSettings.pullRequestCloseStatus')"
          :options="[
            { value: '', label: t('listSettings.pullRequestCloseDefault') },
            ...statuses.map((status) => ({ value: status.id, label: status.name })),
          ]"
          @update:model-value="saveClosingStatus"
        />
        <p v-if="closingStatusError" role="alert" class="text-sm text-destructive">
          {{ closingStatusError }}
        </p>
      </section>
      <FieldsManager v-model:fields="fields" :list-id="list.id" :readonly="readonly" />
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 class="font-semibold">{{ t('listSettings.commands') }}</h3>
          <p class="mt-1 text-sm text-muted-foreground">
            {{ t('listSettings.commandsHint', { name: list.name }) }}
          </p>
        </div>
        <button
          type="button"
          class="rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground focus-visible:outline-2 focus-visible:outline-offset-2"
          @click="beginCommandEdit()"
        >
          {{ t('listSettings.addCommand') }}
        </button>
      </div>
      <p v-if="commandError" role="alert" class="text-sm text-destructive" aria-live="assertive">
        {{ commandError }}
      </p>
      <ul class="space-y-2">
        <li
          v-for="command in visibleCommands"
          :key="command.id"
          class="flex flex-col gap-3 rounded-md border p-3 sm:flex-row sm:items-center sm:justify-between"
        >
          <div class="min-w-0">
            <p class="font-medium">{{ command.label }}</p>
            <p class="text-sm text-muted-foreground">
              {{ commandKindLabel(command.kind) }}
              <span v-if="command.shortcut"> · {{ command.shortcut }}</span>
              <span v-if="command.archived"> {{ t('listSettings.commandDisabled') }}</span>
            </p>
          </div>
          <div class="flex flex-wrap gap-2">
            <button
              type="button"
              class="rounded-md border px-3 py-2 text-sm focus-visible:outline-2 focus-visible:outline-offset-2"
              :disabled="savingCommands"
              @click="beginCommandEdit(command)"
            >
              {{ t('common.edit') }}
            </button>
            <button
              type="button"
              class="rounded-md border px-3 py-2 text-sm focus-visible:outline-2 focus-visible:outline-offset-2"
              :disabled="savingCommands"
              @click="toggleCommand(command)"
            >
              {{ command.archived ? t('common.enable') : t('common.disable') }}
            </button>
            <button
              v-if="!command.archived"
              type="button"
              class="rounded-md border px-3 py-2 text-sm text-destructive focus-visible:outline-2 focus-visible:outline-offset-2"
              :disabled="savingCommands"
              @click="removeCommand(command)"
            >
              {{ t('common.delete') }}
            </button>
          </div>
        </li>
        <li
          v-if="!visibleCommands.length"
          class="rounded-md border border-dashed p-4 text-sm text-muted-foreground"
        >
          {{ t('listSettings.noCommands') }}
        </li>
      </ul>
      <form
        v-if="commandFormOpen"
        class="grid gap-3 rounded-lg border bg-muted/20 p-4 sm:grid-cols-2"
        :aria-label="t('listSettings.configureCommand')"
        @submit.prevent="saveCommand"
      >
        <label class="grid gap-1 text-sm">
          {{ t('listSettings.commandName') }}
          <input
            v-model="commandDraft.label"
            required
            class="min-w-0 rounded-md border bg-background px-3 py-2"
          />
        </label>
        <label class="grid gap-1 text-sm">
          {{ t('listSettings.allowedAction') }}
          <SelectField
            v-model="commandDraft.kind"
            :aria-label="t('listSettings.allowedAction')"
            :options="[
              { value: 'open-list', label: t('listSettings.action.openList') },
              { value: 'create-item', label: t('listSettings.action.createItem') },
              { value: 'apply-view', label: t('listSettings.action.applyView') },
              { value: 'open-dashboard', label: t('listSettings.action.openDashboard') },
            ]"
          />
        </label>
        <label v-if="commandDraft.kind === 'create-item'" class="grid gap-1 text-sm">
          {{ t('item.type') }}
          <input
            v-model="commandDraft.itemType"
            required
            :placeholder="t('listSettings.typePlaceholder')"
            class="min-w-0 rounded-md border bg-background px-3 py-2"
          />
        </label>
        <label v-else-if="commandDraft.kind === 'apply-view'" class="grid gap-1 text-sm">
          {{ t('listSettings.savedView') }}
          <SelectField
            v-model="commandDraft.targetId"
            :aria-label="t('listSettings.savedView')"
            :options="[
              { value: '', label: t('listSettings.chooseView') },
              ...savedViews.map((view) => ({ value: view.id, label: view.name })),
            ]"
          />
        </label>
        <label v-else-if="commandDraft.kind === 'open-dashboard'" class="grid gap-1 text-sm">
          {{ t('listSettings.dashboard') }}
          <SelectField
            v-model="commandDraft.targetId"
            :aria-label="t('listSettings.dashboard')"
            :options="[
              { value: '', label: t('listSettings.chooseDashboard') },
              ...dashboards.map((dashboard) => ({ value: dashboard.id, label: dashboard.name })),
            ]"
          />
        </label>
        <label class="grid gap-1 text-sm">
          {{ t('listSettings.shortcut') }}
          <input
            v-model="commandDraft.shortcut"
            aria-describedby="command-shortcut-help command-shortcut-error"
            placeholder="Alt+N"
            class="min-w-0 rounded-md border bg-background px-3 py-2"
          />
          <span id="command-shortcut-help" class="text-xs text-muted-foreground">
            {{ t('listSettings.shortcutHint') }}
          </span>
          <span
            v-if="commandShortcutError"
            id="command-shortcut-error"
            role="alert"
            class="text-xs text-destructive"
          >
            {{ commandShortcutError }}
          </span>
        </label>
        <p v-if="commandError" role="alert" class="text-sm text-destructive sm:col-span-2">
          {{ commandError }}
        </p>
        <div class="flex flex-wrap gap-2 sm:col-span-2">
          <button
            type="submit"
            :disabled="savingCommands || !!commandShortcutError"
            class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2"
          >
            {{ savingCommands ? t('common.saving') : t('listSettings.saveCommand') }}
          </button>
          <button
            type="button"
            class="rounded-md border px-4 py-2 text-sm focus-visible:outline-2 focus-visible:outline-offset-2"
            @click="commandFormOpen = false"
          >
            {{ t('common.cancel') }}
          </button>
        </div>
      </form>
    </div>
  </Modal>
</template>
