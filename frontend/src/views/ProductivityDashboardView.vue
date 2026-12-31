<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import Card from '@/components/ui/Card.vue'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import {
  api,
  ApiError,
  type OrganizationField,
  type OrganizationList,
  type ProductivityDashboard,
  type ProductivityDashboardReadModel,
} from '@/lib/api'

const lists = ref<OrganizationList[]>([])
const dashboards = ref<ProductivityDashboard[]>([])
const model = ref<ProductivityDashboardReadModel>()
const name = ref('Mon tableau de bord')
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
  { id: 'count', label: 'Comptage' },
  { id: 'sum', label: 'Somme' },
  { id: 'average', label: 'Moyenne' },
  { id: 'distribution', label: 'Répartition' },
  { id: 'progress', label: 'Progression' },
  { id: 'deadline', label: 'Prochaine échéance' },
]
const numericFields = computed(() =>
  fields.value.filter(
    (field) =>
      (field.type === 'number' || field.type === 'amount') &&
      !listIds.value.some((id) => id.startsWith('system:') && field.id.startsWith(`${id}:`)),
  ),
)
const distributionFields = computed(() => [
  { id: 'status', name: 'Statut' },
  { id: 'type', name: 'Type' },
  { id: 'owner', name: 'Responsable' },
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
    error.value = conflict.value
      ? 'Le tableau de bord a été modifié. Rechargez les données.'
      : 'Impossible de charger le tableau de bord.'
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
    error.value = conflict.value
      ? 'Le tableau de bord a changé. Rechargez avant de réessayer.'
      : 'Le tableau de bord n’a pas pu être enregistré.'
  } finally {
    saving.value = false
  }
}

function displayWidget(widget: ProductivityDashboardReadModel['widgets'][number]) {
  if (widget.kind === 'count') return `${widget.count ?? 0} éléments`
  if (widget.kind === 'progress') return `${widget.progress ?? 0} %`
  if (widget.kind === 'deadline')
    return widget.dueAt ? new Date(widget.dueAt).toLocaleDateString('fr-FR') : 'Aucune échéance'
  if (widget.kind === 'distribution')
    return (
      Object.entries(widget.byValue ?? {})
        .map(([label, count]) => `${label} : ${count}`)
        .join(' · ') || 'Aucune donnée'
    )
  if (widget.amount !== undefined) {
    const cents = BigInt(widget.amount)
    const euros = cents / 100n
    const remainder = (cents < 0n ? -cents : cents) % 100n
    return `${new Intl.NumberFormat('fr-FR').format(euros)},${remainder.toString().padStart(2, '0')} €`
  }
  return new Intl.NumberFormat('fr-FR', { maximumFractionDigits: 2 }).format(
    widget.value ?? widget.count ?? 0,
  )
}

onMounted(load)
</script>

<template>
  <div class="mx-auto w-full max-w-6xl space-y-6">
    <header>
      <p class="text-sm text-muted-foreground">Organisation</p>
      <h2 class="mt-1 text-2xl font-semibold sm:text-3xl">Tableau de bord configurable</h2>
      <p class="mt-2 text-sm text-muted-foreground">
        Composez une synthèse à partir d’une liste. Les indicateurs sont calculés par le serveur.
      </p>
    </header>

    <p v-if="loading" role="status" aria-live="polite" class="text-sm text-muted-foreground">
      Chargement…
    </p>
    <section
      v-else-if="error"
      role="alert"
      class="flex min-h-64 flex-col items-start justify-center gap-3 rounded-lg border border-line-subtle bg-surface p-6 text-sm"
    >
      <p class="text-destructive">{{ error }}</p>
      <p class="max-w-prose text-fg-secondary">
        Vos données n’ont pas été remplacées. Vous pouvez réessayer le chargement.
      </p>
      <button
        class="rounded-md border px-3 py-2 text-foreground focus-visible:outline-2 focus-visible:outline-offset-2"
        @click="load"
      >
        {{ conflict ? 'Recharger les données' : 'Réessayer' }}
      </button>
    </section>

    <template v-else>
      <section aria-labelledby="create-dashboard-heading">
        <Card class="space-y-4 p-4 sm:p-6">
          <h2 id="create-dashboard-heading" class="font-semibold">Créer un tableau de bord</h2>
          <div class="grid gap-4 sm:grid-cols-2">
            <label class="grid gap-1 text-sm">
              Nom
              <input v-model="name" class="rounded-md border bg-background px-3 py-2" />
            </label>
          </div>
          <fieldset class="space-y-2">
            <legend class="text-sm font-medium">Listes sources</legend>
            <label
              v-for="list in lists"
              :key="list.id"
              class="mr-5 inline-flex items-center gap-2 text-sm"
            >
              <input v-model="listIds" type="checkbox" :value="list.id" @change="loadFields" />
              {{ list.name }}
            </label>
          </fieldset>
          <fieldset class="space-y-2">
            <legend class="text-sm font-medium">Widgets</legend>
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
          </fieldset>
          <div class="grid gap-4 sm:grid-cols-2">
            <label
              v-if="selectedWidgets.includes('sum') || selectedWidgets.includes('average')"
              class="grid gap-1 text-sm"
            >
              Champ numérique
              <SelectField
                v-model="numericFieldId"
                aria-label="Champ numérique"
                :options="
                  numericFields.map((field) => ({
                    value: field.id,
                    label: field.name + (field.type === 'amount' ? ' (centimes)' : ''),
                  }))
                "
              />
            </label>
            <label v-if="selectedWidgets.includes('distribution')" class="grid gap-1 text-sm">
              Champ de répartition
              <SelectField
                v-model="distributionFieldId"
                aria-label="Champ de répartition"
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
            {{ saving ? 'Enregistrement…' : 'Créer le tableau de bord' }}
          </button>
          <p v-if="!lists.length" class="text-sm text-muted-foreground">
            Créez d’abord une liste pour pouvoir composer un tableau de bord.
          </p>
        </Card>
      </section>

      <section aria-labelledby="dashboard-heading" class="space-y-3">
        <h2 id="dashboard-heading" class="font-semibold">
          {{ currentDashboard?.name || 'Aucun tableau de bord enregistré' }}
        </h2>
        <div v-if="model?.widgets.length" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <Card v-for="widget in model.widgets" :key="widget.id" class="p-5">
            <h3 class="text-sm text-muted-foreground">{{ widget.title }}</h3>
            <p class="mt-2 text-2xl font-semibold">{{ displayWidget(widget) }}</p>
          </Card>
        </div>
        <Card v-else class="p-5 text-sm text-muted-foreground">
          Aucun tableau de bord. Choisissez une liste et des widgets pour en créer un.
        </Card>
      </section>
    </template>
  </div>
</template>
