<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import Button from '@/components/ui/Button.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import { activeWorkspaceId } from '@/lib/workspaceScope'
import {
  api,
  type OrganizationList,
  type OrganizationSpace,
  type WorkflowDefinition,
  type WorkflowValue,
} from '@/lib/api'
import { t } from '@/i18n'

const lists = ref<OrganizationList[]>([])
const spaces = ref<OrganizationSpace[]>([])
const selectedWorkspaceId = ref('')
const workflows = ref<WorkflowDefinition[]>([])
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const success = ref('')

const form = reactive({
  name: '',
  listId: '',
  status: '',
  days: 3,
  conditionField: '',
  conditionEquals: '',
  action: 'status' as 'status' | 'notification',
  nextStatus: '',
  notificationTitle: '',
  notificationBody: '',
})

const availableLists = computed(() =>
  lists.value.filter((list) => list.spaceId === selectedWorkspaceId.value && !list.archivedAt),
)
const selectedList = computed(() => availableLists.value.find((list) => list.id === form.listId))
const statuses = computed(() => selectedList.value?.statuses ?? [])

watch(
  availableLists,
  (values) => {
    if (!values.some((list) => list.id === form.listId)) {
      form.listId = values[0]?.id ?? ''
    }
  },
  { immediate: true },
)
watch(
  statuses,
  (values) => {
    if (!values.some((status) => status.name === form.status)) form.status = values[0]?.name ?? ''
    if (!values.some((status) => status.name === form.nextStatus))
      form.nextStatus = values[0]?.name ?? ''
  },
  { immediate: true },
)

/** Number of the last request: the answer of an older one is ignored. */
let request = 0

async function load() {
  const current = ++request
  workflows.value = []
  loading.value = true
  error.value = ''
  try {
    const [nextLists, nextWorkflows] = await Promise.all([
      api.listOrganizationLists(false),
      api.listWorkflows(selectedWorkspaceId.value),
    ])
    if (current !== request) return
    lists.value = nextLists
    workflows.value = nextWorkflows
  } catch {
    if (current === request) error.value = t('automation.loadFailed')
  } finally {
    if (current === request) loading.value = false
  }
}

// Choosing the first space also loads its automations.
watch(selectedWorkspaceId, () => void load())
onMounted(async () => {
  loading.value = true
  try {
    spaces.value = await api.listOrganizationSpaces(false)
    selectedWorkspaceId.value =
      spaces.value.find((space) => space.id === activeWorkspaceId.value)?.id ??
      spaces.value[0]?.id ??
      ''
  } catch {
    error.value = t('automation.loadFailed')
  }
  if (!selectedWorkspaceId.value) loading.value = false
})

function reference(name: string): WorkflowValue {
  return { type: 'string', reference: `$${name}` }
}

function numberReference(name: string): WorkflowValue {
  return { type: 'number', reference: `$${name}` }
}

async function create() {
  error.value = ''
  success.value = ''
  if (
    !selectedWorkspaceId.value ||
    !form.name.trim() ||
    !form.listId ||
    !form.status ||
    form.days < 1
  ) {
    error.value = t('automation.required')
    return
  }
  if (form.action === 'status' && !form.nextStatus) {
    error.value = t('automation.statusRequired')
    return
  }
  if (
    form.action === 'notification' &&
    (!form.notificationTitle.trim() || !form.notificationBody.trim())
  ) {
    error.value = t('automation.notificationRequired')
    return
  }

  saving.value = true
  try {
    const variables = [
      { name: 'itemId', type: 'string' as const },
      { name: 'itemVersion', type: 'number' as const },
      { name: 'title', type: 'string' as const },
    ]
    const parameters: Record<string, WorkflowValue> =
      form.action === 'status'
        ? {
            itemId: reference('itemId'),
            status: { type: 'string', literal: form.nextStatus },
            version: numberReference('itemVersion'),
          }
        : {
            title: { type: 'string', literal: form.notificationTitle.trim() },
            body: { type: 'string', literal: form.notificationBody.trim() },
          }

    const created = await api.createWorkflow({
      workspaceId: selectedWorkspaceId.value,
      name: form.name.trim(),
      version: 1,
      triggers: [
        {
          kind: 'status_age',
          source: 'productivity',
          event: 'status_age',
          status: form.status,
          days: Math.floor(form.days),
          locationId: form.listId,
          conditions: form.conditionField.trim()
            ? [{ field: form.conditionField.trim(), equals: form.conditionEquals }]
            : [],
        },
      ],
      variables,
      actions: [
        {
          tool: form.action === 'status' ? 'item.status.change' : 'inbox.notify',
          parameters,
        },
      ],
      retry: { maxAttempts: 1, initialDelay: 0, maxDelay: 0 },
    })
    const active = await api.setWorkflowActive(created, true)
    if (active.workspaceId === selectedWorkspaceId.value)
      workflows.value = [active, ...workflows.value]
    success.value = t('automation.created')
    form.name = ''
    form.conditionField = ''
    form.conditionEquals = ''
    form.notificationTitle = ''
    form.notificationBody = ''
  } catch {
    await load()
    error.value = t('automation.createFailed')
  } finally {
    saving.value = false
  }
}

async function toggle(value: WorkflowDefinition) {
  error.value = ''
  success.value = ''
  try {
    const updated = await api.setWorkflowActive(value, !value.active)
    workflows.value = workflows.value.map((item) => (item.id === value.id ? updated : item))
  } catch {
    error.value = t('automation.updateFailed')
  }
}
</script>

<template>
  <div class="mx-auto grid w-full max-w-5xl gap-6 p-4 sm:p-6">
    <header class="grid gap-1">
      <h2 class="text-2xl font-semibold">{{ t('automation.title') }}</h2>
      <p class="text-sm text-muted-foreground">
        {{ t('automation.hint') }}
      </p>
    </header>

    <InlineAlert v-if="error" variant="error" :title="t('common.actionFailedTitle')">{{
      error
    }}</InlineAlert>
    <InlineAlert v-if="success" variant="success" :title="t('automation.saved')">
      {{ success }}
    </InlineAlert>

    <label class="grid max-w-sm gap-1 text-sm">
      {{ t('common.space') }}
      <SelectField
        v-model="selectedWorkspaceId"
        :aria-label="t('hierarchy.space.placeholder')"
        :options="spaces.map((space) => ({ value: space.id, label: space.name }))"
      />
    </label>

    <section class="grid gap-4 rounded-xl border p-4 sm:p-5">
      <h2 class="text-lg font-semibold">{{ t('automation.new') }}</h2>
      <label class="grid gap-1 text-sm">
        {{ t('common.name') }}
        <input v-model="form.name" class="input" maxlength="120" required />
      </label>
      <div class="grid gap-4 sm:grid-cols-2">
        <label class="grid gap-1 text-sm">
          {{ t('common.list') }}
          <SelectField
            v-model="form.listId"
            :aria-label="t('common.list')"
            :options="[
              { value: '', label: t('automation.chooseList'), disabled: true },
              ...availableLists.map((list) => ({ value: list.id, label: list.name })),
            ]"
          />
        </label>
        <label class="grid gap-1 text-sm">
          {{ t('automation.watchedStatus') }}
          <SelectField
            v-model="form.status"
            :aria-label="t('automation.watchedStatus')"
            :options="[
              { value: '', label: t('githubMapping.chooseStatus'), disabled: true },
              ...statuses.map((status) => ({ value: status.name, label: status.name })),
            ]"
          />
        </label>
      </div>
      <label class="grid max-w-xs gap-1 text-sm">
        {{ t('automation.delay') }}
        <input v-model.number="form.days" class="input" type="number" min="1" max="3650" required />
      </label>

      <fieldset class="grid gap-3 rounded-lg border p-3">
        <legend class="px-1 text-sm font-medium">{{ t('automation.condition') }}</legend>
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="grid gap-1 text-sm">
            {{ t('automation.conditionField') }}
            <input v-model="form.conditionField" class="input" />
          </label>
          <label class="grid gap-1 text-sm">
            {{ t('automation.conditionValue') }}
            <input v-model="form.conditionEquals" class="input" />
          </label>
        </div>
      </fieldset>

      <fieldset class="grid gap-3 rounded-lg border p-3">
        <legend class="px-1 text-sm font-medium">{{ t('common.action') }}</legend>
        <label class="grid max-w-sm gap-1 text-sm">
          {{ t('automation.actionType') }}
          <SelectField
            v-model="form.action"
            class="input"
            :options="[
              { value: 'status', label: t('automation.changeStatus') },
              { value: 'notification', label: t('automation.sendNotification') },
            ]"
          />
        </label>
        <label v-if="form.action === 'status'" class="grid max-w-sm gap-1 text-sm">
          {{ t('bulk.newStatus') }}
          <SelectField
            v-model="form.nextStatus"
            :aria-label="t('bulk.newStatus')"
            :options="statuses.map((status) => ({ value: status.name, label: status.name }))"
          />
        </label>
        <template v-else>
          <label class="grid gap-1 text-sm">
            {{ t('automation.notificationTitle') }}
            <input v-model="form.notificationTitle" class="input" maxlength="120" />
          </label>
          <label class="grid gap-1 text-sm">
            {{ t('automation.notificationBody') }}
            <textarea v-model="form.notificationBody" class="input min-h-24" maxlength="1000" />
          </label>
        </template>
      </fieldset>

      <div class="flex justify-end">
        <Button :disabled="saving || loading || !availableLists.length" @click="create">
          {{ saving ? t('common.saving') : t('automation.submit') }}
        </Button>
      </div>
      <p v-if="!loading && !availableLists.length" class="text-sm text-muted-foreground">
        {{ t('automation.noLists') }}
      </p>
    </section>

    <section class="grid gap-3">
      <h2 class="text-lg font-semibold">{{ t('automation.rules') }}</h2>
      <p v-if="loading" role="status" class="text-sm text-muted-foreground">
        {{ t('common.loading') }}
      </p>
      <p v-else-if="!workflows.length" class="text-sm text-muted-foreground">
        {{ t('automation.empty') }}
      </p>
      <article
        v-for="value in workflows"
        :key="value.id"
        class="flex flex-wrap items-center justify-between gap-3 rounded-xl border p-4"
      >
        <div>
          <h3 class="font-medium">{{ value.name }}</h3>
          <p class="text-sm text-muted-foreground">
            {{
              t('automation.summary', {
                count: value.triggers.find((trigger) => trigger.kind === 'status_age')?.days,
                state: value.active ? t('automation.on') : t('recurrence.state.paused'),
              })
            }}
          </p>
        </div>
        <Button variant="outline" @click="toggle(value)">
          {{ value.active ? t('recurrence.pause') : t('common.enable') }}
        </Button>
      </article>
    </section>
  </div>
</template>
