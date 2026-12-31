<script setup lang="ts">
import { externalUrl } from '@/lib/externalUrl'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  CalendarClock,
  CircleCheck,
  CircleDashed,
  CircleMinus,
  CircleX,
  ExternalLink,
  LoaderCircle,
  Pin,
} from '@lucide/vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import { useGitHubPreferences } from '@/composables/useGitHubPreferences'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import { api } from '@/lib/api'
import {
  durationLabel,
  relativeLabel,
  runConclusionLabel,
  runDateLabel,
  runEventLabel,
  runProgressLabel,
  runProgressRatio,
  runTone,
} from '@/lib/githubRuns'
import type { GitHubActionsOverview } from '@/types/api'

/**
 * Résumé des Actions d'un dépôt relié à la liste : le run en cours et sa progression, sinon le
 * prochain run programmé. Le mode détaillé ajoute le dernier run terminé ; le mode compact l'omet
 * pour limiter la hauteur dans la barre des contrôles. Le workflow choisi reste épinglé sur la
 * liste (préférence de l'utilisateur) ; « Tous les workflows » suit le dépôt entier.
 */
const props = withDefaults(
  defineProps<{ connectorId: string; repository: string; listId: string; compact?: boolean }>(),
  { compact: false },
)

/**
 * Les runs sont lus dans Girdra (webhooks + réconciliation) et le flux temps réel signale chaque
 * changement. Pendant un run, une relecture locale régulière laisse Girdra relire les étapes, que
 * GitHub n'envoie pas une par une ; au repos, elle ne sert que de filet si le flux est coupé.
 */
const RUNNING_REFRESH_MS = 20_000
const IDLE_REFRESH_MS = 5 * 60_000
const LIVE_DEBOUNCE_MS = 400

const preferences = useGitHubPreferences()
const overview = ref<GitHubActionsOverview | null>(null)
const loading = ref(true)
const error = ref('')
const now = ref(Date.now())
let refreshTimer: ReturnType<typeof setTimeout> | undefined
let liveTimer: ReturnType<typeof setTimeout> | undefined
let clockTimer: ReturnType<typeof setInterval> | undefined
let generation = 0

const pinned = computed(() => preferences.pinnedWorkflow(props.listId, props.repository))
const repositoryUrl = computed(() => externalUrl(`https://github.com/${props.repository}`))
const workflowOptions = computed(() => {
  const workflows = overview.value?.workflows ?? []
  const options = [
    { value: '', label: 'Tous les workflows' },
    ...workflows.map((workflow) => ({
      value: String(workflow.id),
      label:
        workflow.state && workflow.state !== 'active'
          ? `${workflow.name} (désactivé)`
          : workflow.name,
    })),
  ]
  // Le workflow épinglé reste visible même s'il n'apparaît plus dans la liste lue.
  const pin = pinned.value
  if (pin && !workflows.some((workflow) => workflow.id === pin.workflowId))
    options.push({
      value: String(pin.workflowId),
      label: pin.workflowName || `Workflow ${pin.workflowId}`,
    })
  return options
})

const current = computed(() => overview.value?.current)
const latest = computed(() => overview.value?.latest)
const next = computed(() => overview.value?.next)
const ratio = computed(() => runProgressRatio(overview.value?.progress))
/** « 1/2 jobs · 3/4 étapes · test : go test » : ce qui est fait, puis ce qui tourne. */
const progressDetail = computed(() => {
  const progress = overview.value?.progress
  if (!progress) return ''
  const running = [progress.currentJob, progress.currentStep].filter(Boolean).join(' : ')
  return [runProgressLabel(progress), running].filter(Boolean).join(' · ')
})
const percent = computed(() => (ratio.value === null ? null : Math.round(ratio.value * 100)))

function schedule() {
  clearTimeout(refreshTimer)
  let delay = current.value ? RUNNING_REFRESH_MS : IDLE_REFRESH_MS
  // Le run programmé démarre à l'heure dite : on relit juste après.
  if (!current.value && next.value) {
    const untilNext = new Date(next.value.at).getTime() - Date.now() + 30_000
    if (untilNext > 0) delay = Math.min(delay, untilNext)
  }
  refreshTimer = setTimeout(() => void load(), delay)
}

async function load(showLoading = false) {
  const run = ++generation
  if (showLoading) loading.value = true
  try {
    await preferences.ready()
    const value = await api.githubActionsOverview(
      props.connectorId,
      props.repository,
      props.listId,
      pinned.value?.workflowId,
    )
    if (run !== generation) return
    overview.value = value
    error.value = ''
  } catch (cause) {
    if (run !== generation) return
    error.value =
      cause instanceof Error ? cause.message : 'Chargement des exécutions GitHub impossible.'
  } finally {
    if (run === generation) {
      loading.value = false
      schedule()
    }
  }
}

async function choose(value: string) {
  const workflow = overview.value?.workflows.find((item) => String(item.id) === value)
  await preferences.pinWorkflow(
    props.listId,
    props.repository,
    value ? { id: Number(value), name: workflow?.name ?? pinned.value?.workflowName } : undefined,
  )
  await load(true)
}

const toneClass = {
  success: 'text-fg-success',
  danger: 'text-fg-danger',
  neutral: 'text-muted-foreground',
} as const

const latestIcon = computed(() => {
  switch (latest.value && runTone(latest.value)) {
    case 'success':
      return CircleCheck
    case 'danger':
      return CircleX
    default:
      return CircleMinus
  }
})

watch(
  () => [props.connectorId, props.repository, props.listId],
  () => void load(true),
)
onMounted(() => {
  void load(true)
  clockTimer = setInterval(() => (now.value = Date.now()), 30_000)
})
onBeforeUnmount(() => {
  generation++
  clearTimeout(refreshTimer)
  clearTimeout(liveTimer)
  clearInterval(clockTimer)
})
// Un run envoie plusieurs événements à la suite (jobs, checks) : une seule relecture suffit.
useLiveRefresh(
  () => {
    clearTimeout(liveTimer)
    liveTimer = setTimeout(() => void load(), LIVE_DEBOUNCE_MS)
  },
  { only: ['github'] },
)
</script>

<template>
  <article
    class="grid min-w-0 gap-3 rounded-lg border border-line-subtle bg-surface p-3"
    :class="compact && 'gap-1 rounded-md px-2 py-1.5'"
    :aria-label="`GitHub Actions de ${repository}`"
  >
    <header
      class="flex min-w-0 flex-wrap items-center justify-between gap-2"
      :class="compact && 'flex-nowrap gap-1'"
    >
      <a
        :href="repositoryUrl"
        target="_blank"
        rel="noopener noreferrer"
        :aria-label="`Ouvrir le dépôt GitHub ${repository}`"
        :title="repository"
        class="ds-caption inline-flex min-w-0 items-center gap-1 truncate text-fg-secondary hover:text-foreground hover:underline"
        @click.stop
      >
        <span class="truncate">{{ repository }}</span>
        <ExternalLink class="size-3 shrink-0" aria-hidden="true" />
      </a>
      <div class="flex min-w-0 items-center gap-2">
        <Pin
          class="size-3.5 shrink-0"
          :class="pinned ? 'text-fg-brand' : 'text-muted-foreground'"
          aria-hidden="true"
        />
        <SelectField
          :model-value="pinned ? String(pinned.workflowId) : ''"
          :options="workflowOptions"
          :aria-label="`Workflow épinglé pour ${repository}`"
          :class="compact ? 'h-7 w-36' : 'h-8 w-56 md:h-8'"
          @update:model-value="choose"
        />
      </div>
    </header>

    <InlineAlert v-if="error" variant="error" title="Erreur">{{ error }}</InlineAlert>
    <p v-else-if="loading && !overview" class="ds-body-sm text-muted-foreground" role="status">
      Chargement des exécutions…
    </p>
    <template v-else-if="overview">
      <p v-if="overview.warning" class="ds-caption text-fg-warning">{{ overview.warning }}</p>

      <section
        v-if="current"
        class="grid gap-2"
        :class="compact && 'gap-1'"
        aria-label="Run en cours"
      >
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <LoaderCircle class="size-4 shrink-0 animate-spin text-fg-brand" aria-hidden="true" />
          <span class="ds-caption uppercase text-fg-brand">{{ runConclusionLabel(current) }}</span>
          <a
            :href="externalUrl(current.url)"
            target="_blank"
            rel="noopener noreferrer"
            class="ds-body-sm-strong min-w-0 truncate hover:underline"
          >
            {{ current.name || 'Exécution' }} #{{ current.runNumber }}
          </a>
          <span class="ds-body-sm text-muted-foreground">
            {{ current.branch || 'branche inconnue' }} · {{ runEventLabel(current.event) }}
          </span>
          <span
            v-if="current.startedAt || current.createdAt"
            class="ds-caption ml-auto text-muted-foreground"
          >
            depuis {{ durationLabel(current.startedAt || current.createdAt, now) }}
          </span>
        </div>
        <div
          v-if="!compact && percent !== null"
          role="progressbar"
          :aria-valuenow="percent"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuetext="`${percent} % · ${runProgressLabel(overview.progress)}`"
          aria-label="Progression du run"
          class="h-1.5 overflow-hidden rounded-full bg-muted"
        >
          <div
            class="h-full rounded-full bg-primary transition-[width] duration-500"
            :style="{ width: `${percent}%` }"
          />
        </div>
        <div
          v-else-if="!compact"
          class="h-1.5 overflow-hidden rounded-full bg-muted"
          role="progressbar"
          aria-label="Progression du run"
          aria-valuetext="Démarrage"
        >
          <div class="h-full w-1/3 animate-pulse rounded-full bg-primary/60" />
        </div>
        <p v-if="progressDetail && !compact" class="ds-caption text-muted-foreground">
          {{ progressDetail }}
        </p>
      </section>

      <section
        v-else-if="next"
        class="flex flex-wrap items-center gap-x-2 gap-y-1"
        aria-label="Prochain run"
      >
        <CalendarClock class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <span class="ds-caption uppercase text-muted-foreground">Prochain run</span>
        <span class="ds-body-sm-strong">{{ next.workflowName || 'Workflow programmé' }}</span>
        <span class="ds-body-sm">
          {{ next.estimated ? 'vers ' : '' }}{{ runDateLabel(next.at) }}
          <span class="text-muted-foreground">({{ relativeLabel(next.at, now) }})</span>
        </span>
        <span
          v-if="next.estimated"
          class="ds-caption text-muted-foreground"
          title="Date déduite des derniers runs programmés : Girdra n'a pas pu lire le fichier du workflow."
        >
          estimé
        </span>
      </section>

      <p v-else class="flex items-center gap-2 ds-body-sm text-muted-foreground">
        <CircleDashed class="size-4 shrink-0" aria-hidden="true" />
        Aucun run en cours ni programmé.
      </p>

      <section
        v-if="latest && !compact"
        class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 border-t border-line-subtle pt-2"
        :class="compact && 'gap-x-1 pt-1'"
        aria-label="Dernier run"
      >
        <component
          :is="latestIcon"
          class="size-4 shrink-0"
          :class="toneClass[runTone(latest)]"
          aria-hidden="true"
        />
        <span class="ds-caption uppercase text-muted-foreground">Dernier run</span>
        <a
          :href="externalUrl(latest.url)"
          target="_blank"
          rel="noopener noreferrer"
          class="ds-body-sm-strong inline-flex min-w-0 items-center gap-1 truncate hover:underline"
        >
          {{ latest.name || 'Exécution' }} #{{ latest.runNumber }}
          <ExternalLink class="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
        </a>
        <span class="ds-body-sm" :class="toneClass[runTone(latest)]">
          {{ runConclusionLabel(latest) }}
        </span>
        <span class="ds-body-sm text-muted-foreground">
          {{ latest.branch || 'branche inconnue' }} · {{ runEventLabel(latest.event) }}
        </span>
        <span class="ds-caption ml-auto text-muted-foreground">
          {{ relativeLabel(latest.updatedAt || latest.createdAt, now) }}
          <template v-if="latest.startedAt || latest.createdAt">
            · {{ durationLabel(latest.startedAt || latest.createdAt, latest.updatedAt) }}
          </template>
          <code v-if="latest.headSha" class="ml-1">{{ latest.headSha.slice(0, 7) }}</code>
        </span>
      </section>
      <p
        v-else-if="!compact"
        class="ds-caption border-t border-line-subtle pt-2 text-muted-foreground"
      >
        Aucun run terminé pour l’instant.
      </p>
    </template>
  </article>
</template>
