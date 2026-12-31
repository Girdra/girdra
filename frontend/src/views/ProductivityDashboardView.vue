<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import Card from '@/components/ui/Card.vue'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import {
  api,
  ApiError,
  type OrganizationField,
  type OrganizationList,
  type ProductivityDashboard,
  type ProductivityDashboardReadModel,
} from '@/lib/api'
import { t } from '@/i18n'
import { formatAmount, formatDate, formatNumber, formatPercent } from '@/i18n/format'

const { labelOf, load: loadTypes } = useTaskTypes()
const lists = ref<OrganizationList[]>([])
const dashboards = ref<ProductivityDashboard[]>([])
const model = ref<ProductivityDashboardReadModel>()
const name = ref(t('dashboard.defaultName'))
const listIds = ref<string[]>([])
const fields = ref<OrganizationField[]>([])
const numericFieldId = ref('')
const distributionFieldId = ref('status')
const selectedWidgets = ref(['count', 'progress', 'deadline'])
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const conflict = ref(false)
const widgetChoices = [
  { id: 'count', label: t('dashboard.widget.count') },
  { id: 'sum', label: t('dashboard.widget.sum') },
  { id: 'average', label: t('dashboard.widget.average') },
  { id: 'distribution', label: t('dashboard.widget.distribution') },
  { id: 'progress', label: t('dashboard.widget.progress') },
  { id: 'deadline', label: t('dashboard.widget.deadline') },
]
const numericFields = computed(() =>
  fields.value.filter(
    (field) =>
      (field.type === 'number' || field.type === 'amount') &&
      !listIds.value.some((id) => id.startsWith('system:') && field.id.startsWith(`${id}:`)),
  ),
)
/** Says why Sum and Average cannot be chosen. */
const numericUnavailable = computed(() => listIds.value.length > 0 && !numericFields.value.length)
const distributionFields = computed(() => [
  { id: 'status', name: t('common.status') },
  { id: 'type', name: t('common.type') },
  { id: 'owner', name: t('item.owner') },
  ...fields.value
    .filter(
      (field) =>
        ['text', 'select', 'multi-select', 'checkbox'].includes(field.type) &&
        !listIds.value.some((id) => id.startsWith('system:') && field.id.startsWith(`${id}:`)),
    )
    .map((field) => ({ id: field.id, name: field.name })),
])
const currentDashboard = computed(() => model.value?.dashboard)
const route = useRoute()

async function load() {
  loading.value = true
  error.value = ''
  conflict.value = false
  try {
    ;[lists.value, dashboards.value] = await Promise.all([
      api.listOrganizationLists(),
      api.listProductivityDashboards(),
    ])
    if (!listIds.value.length && lists.value.length) {
      listIds.value = [lists.value[0]!.id]
      await loadFields()
    }
    const requestedID = typeof route.query.id === 'string' ? route.query.id : ''
    const dashboard =
      dashboards.value.find((entry) => entry.id === requestedID) ?? dashboards.value[0]
    model.value = dashboard ? await api.getProductivityDashboard(dashboard.id) : undefined
  } catch (cause) {
    conflict.value = cause instanceof ApiError && cause.status === 409
    error.value = conflict.value ? t('dashboard.changed') : t('dashboard.loadFailed')
  } finally {
    loading.value = false
  }
}

async function loadFields() {
  if (!listIds.value.length) {
    fields.value = []
    return
  }
  const results = await Promise.all(listIds.value.map((id) => api.listOrganizationFields(id)))
  const first = results[0] ?? []
  fields.value = first.filter((field) =>
    results.every((listFields) =>
      listFields.some((candidate) => candidate.id === field.id && candidate.type === field.type),
    ),
  )
  if (!numericFields.value.some((field) => field.id === numericFieldId.value)) {
    numericFieldId.value = numericFields.value[0]?.id ?? ''
  }
  // A choice that is no longer possible would stay checked and disabled.
  if (!numericFields.value.length)
    selectedWidgets.value = selectedWidgets.value.filter(
      (kind) => !['sum', 'average'].includes(kind),
    )
  if (!distributionFields.value.some((field) => field.id === distributionFieldId.value)) {
    distributionFieldId.value = 'status'
  }
}

useLiveRefresh(() => void load())

async function createDashboard() {
  if (!listIds.value.length || !selectedWidgets.value.length) return
  if (
    selectedWidgets.value.some((kind) => ['sum', 'average'].includes(kind)) &&
    !numericFieldId.value
  )
    return
  saving.value = true
  error.value = ''
  try {
    const widgets = selectedWidgets.value.map((kind) => {
      const numeric = kind === 'sum' || kind === 'average'
      const distribution = kind === 'distribution'
      return {
        id: kind,
        title: widgetChoices.find((choice) => choice.id === kind)?.label ?? kind,
        kind: kind as 'count' | 'sum' | 'average' | 'distribution' | 'progress' | 'deadline',
        ...(numeric ? { field: numericFieldId.value } : {}),
        ...(distribution ? { field: distributionFieldId.value } : {}),
      }
    })
    const created = await api.createProductivityDashboard({
      name: name.value,
      listIds: listIds.value,
      widgets,
    })
    dashboards.value = [created, ...dashboards.value]
    model.value = await api.getProductivityDashboard(created.id)
  } catch (cause) {
    conflict.value = cause instanceof ApiError && cause.status === 409
    error.value = conflict.value ? t('dashboard.conflict') : t('dashboard.saveFailed')
  } finally {
    saving.value = false
  }
}

function displayWidget(widget: ProductivityDashboardReadModel['widgets'][number]) {
  if (widget.kind === 'count') return t('board.count', { count: widget.count ?? 0 })
  if (widget.kind === 'progress') return formatPercent((widget.progress ?? 0) / 100)
  if (widget.kind === 'deadline')
    return widget.dueAt ? formatDate(widget.dueAt) : t('calendarView.undated')
  if (widget.kind === 'distribution') {
    const byType =
      currentDashboard.value?.widgets.find((entry) => entry.id === widget.id)?.field === 'type'
    return (
      Object.entries(widget.byValue ?? {})
        .map(([value, count]) =>
          t('common.labelValue', {
            label: byType ? labelOf(value) : value,
            value: formatNumber(count),
          }),
        )
        .join(' · ') || t('dashboard.noData')
    )
  }
  if (widget.amount !== undefined) return formatAmount(BigInt(widget.amount))
  return formatNumber(widget.value ?? widget.count ?? 0, { maximumFractionDigits: 2 })
}

onMounted(() => {
  void loadTypes()
  return load()
})
</script>

<template>
  <div class="mx-auto w-full max-w-6xl space-y-6">
    <header>
      <p class="text-sm text-muted-foreground">{{ t('dashboard.eyebrow') }}</p>
      <h2 class="mt-1 text-2xl font-semibold sm:text-3xl">{{ t('dashboard.title') }}</h2>
      <p class="mt-2 text-sm text-muted-foreground">
        {{ t('dashboard.hint') }}
      </p>
    </header>

    <p v-if="loading" role="status" aria-live="polite" class="text-sm text-muted-foreground">
      {{ t('common.loading') }}
    </p>
    <section
      v-else-if="error"
      role="alert"
      class="flex min-h-64 flex-col items-start justify-center gap-3 rounded-lg border border-line-subtle bg-surface p-6 text-sm"
    >
      <p class="text-destructive">{{ error }}</p>
      <p class="max-w-prose text-fg-secondary">
        {{ t('dashboard.retryHint') }}
      </p>
      <button
        class="rounded-md border px-3 py-2 text-foreground focus-visible:outline-2 focus-visible:outline-offset-2"
        @click="load"
      >
        {{ conflict ? t('lists.reload') : t('common.retry') }}
      </button>
    </section>

    <template v-else>
      <section aria-labelledby="create-dashboard-heading">
        <Card class="space-y-4 p-4 sm:p-6">
          <h2 id="create-dashboard-heading" class="font-semibold">{{ t('dashboard.new') }}</h2>
          <div class="grid gap-4 sm:grid-cols-2">
            <label class="grid gap-1 text-sm">
              {{ t('common.name') }}
              <input v-model="name" class="rounded-md border bg-background px-3 py-2" />
            </label>
          </div>
          <fieldset class="space-y-2">
            <legend class="text-sm font-medium">{{ t('dashboard.sourceLists') }}</legend>
            <label
              v-for="list in lists"
              :key="list.id"
              class="mr-5 inline-flex items-center gap-2 text-sm"
            >
              <input v-model="listIds" type="checkbox" :value="list.id" @change="loadFields" />
              {{ list.name }}
            </label>
          </fieldset>
          <fieldset
            class="space-y-2"
            :aria-describedby="numericUnavailable ? 'dashboard-numeric-hint' : undefined"
          >
            <legend class="text-sm font-medium">{{ t('dashboard.widgets') }}</legend>
            <label
              v-for="choice in widgetChoices"
              :key="choice.id"
              class="mr-5 inline-flex gap-2 text-sm"
            >
              <input
                v-model="selectedWidgets"
                type="checkbox"
                :value="choice.id"
                :disabled="['sum', 'average'].includes(choice.id) && !numericFields.length"
              />
              {{ choice.label }}
            </label>
            <p
              v-if="numericUnavailable"
              id="dashboard-numeric-hint"
              class="text-sm text-muted-foreground"
            >
              {{ t('dashboard.numericHint') }}
            </p>
          </fieldset>
          <div class="grid gap-4 sm:grid-cols-2">
            <label
              v-if="selectedWidgets.includes('sum') || selectedWidgets.includes('average')"
              class="grid gap-1 text-sm"
            >
              {{ t('dashboard.numericField') }}
              <SelectField
                v-model="numericFieldId"
                :aria-label="t('dashboard.numericField')"
                :options="
                  numericFields.map((field) => ({
                    value: field.id,
                    label:
                      field.type === 'amount'
                        ? t('dashboard.fieldInCents', { field: field.name })
                        : field.name,
                  }))
                "
              />
            </label>
            <label v-if="selectedWidgets.includes('distribution')" class="grid gap-1 text-sm">
              {{ t('dashboard.distributionField') }}
              <SelectField
                v-model="distributionFieldId"
                :aria-label="t('dashboard.distributionField')"
                :options="
                  distributionFields.map((field) => ({ value: field.id, label: field.name }))
                "
              />
            </label>
          </div>
          <button
            :disabled="
              saving ||
              !lists.length ||
              !listIds.length ||
              !selectedWidgets.length ||
              (selectedWidgets.some((kind) => ['sum', 'average'].includes(kind)) && !numericFieldId)
            "
            class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2"
            @click="createDashboard"
          >
            {{ saving ? t('common.saving') : t('dashboard.create') }}
          </button>
          <p v-if="!lists.length" class="text-sm text-muted-foreground">
            {{ t('dashboard.noLists') }}
          </p>
        </Card>
      </section>

      <section aria-labelledby="dashboard-heading" class="space-y-3">
        <h2 id="dashboard-heading" class="font-semibold">
          {{ currentDashboard?.name || t('dashboard.none') }}
        </h2>
        <div v-if="model?.widgets.length" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <Card v-for="widget in model.widgets" :key="widget.id" class="p-5">
            <h3 class="text-sm text-muted-foreground">{{ widget.title }}</h3>
            <p class="mt-2 text-2xl font-semibold">{{ displayWidget(widget) }}</p>
          </Card>
        </div>
        <Card v-else class="p-5 text-sm text-muted-foreground">
          {{ t('dashboard.empty') }}
        </Card>
      </section>
    </template>
  </div>
</template>
