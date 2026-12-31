<script setup lang="ts">
import { externalUrl } from '@/lib/externalUrl'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import { api, type GitHubPullRequestFilters } from '@/lib/api'
import { useWorkspace } from '@/composables/useWorkspace'
import {
  EMPTY_PULL_REQUEST_FILTERS,
  useGitHubPreferences,
} from '@/composables/useGitHubPreferences'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import { describeGitHubSync, waitGitHubSync } from '@/lib/githubSync'
import type { Connector, GitHubPullRequest } from '@/types/api'

const workspace = useWorkspace()
const preferences = useGitHubPreferences()
const rows = ref<GitHubPullRequest[]>([])
const connectors = ref<Connector[]>([])
/**
 * Filtres de la page, mémorisés dans les préférences de l'utilisateur. Espace vide = tous les
 * espaces, car chaque dépôt range ses PR dans l'espace de sa liste.
 */
const filters = ref<GitHubPullRequestFilters>({ ...EMPTY_PULL_REQUEST_FILTERS })
const workspaceId = computed(() => filters.value.workspaceId)
const repository = computed(() => filters.value.repository)
const loading = ref(true)
const syncing = ref(false)
const error = ref('')
const message = ref('')
const knownRepositories = ref<string[]>([])

const STATE_OPTIONS = [
  { value: '', label: 'Tous' },
  { value: 'open', label: 'Ouverte' },
  { value: 'closed', label: 'Fermée' },
]
const REVIEW_OPTIONS = [
  { value: '', label: 'Toutes' },
  { value: 'approved', label: 'Approuvée' },
  { value: 'changes_requested', label: 'Changements demandés' },
  { value: 'pending', label: 'En attente' },
]
const CHECKS_OPTIONS = [
  { value: '', label: 'Tous' },
  { value: 'success', label: 'Réussis' },
  { value: 'failure', label: 'Échec' },
  { value: 'pending', label: 'En attente' },
]

/** Le dépôt mémorisé reste proposé même avant que ses Pull Requests soient relues. */
const repositories = computed(() =>
  [...new Set([...knownRepositories.value, repository.value].filter(Boolean))].sort(),
)
const activeSpaces = computed(() => workspace.spaces.value.filter((space) => !space.archivedAt))
const workspaceOptions = computed(() => [
  { value: '', label: 'Tous les espaces' },
  ...activeSpaces.value.map((space) => ({ value: space.id, label: space.name })),
])
const repositoryOptions = computed(() => [
  { value: '', label: 'Tous les dépôts' },
  ...repositories.value.map((value) => ({ value, label: value })),
])
const filtered = computed(() =>
  (Object.keys(EMPTY_PULL_REQUEST_FILTERS) as (keyof GitHubPullRequestFilters)[]).some(
    (key) => filters.value[key] !== '',
  ),
)

let authorTimer: ReturnType<typeof setTimeout> | undefined
/** Change un filtre : la liste se recharge et le choix est enregistré pour les prochaines visites. */
function setFilter<K extends keyof GitHubPullRequestFilters>(
  key: K,
  value: GitHubPullRequestFilters[K],
) {
  if (filters.value[key] === value) return
  filters.value = { ...filters.value, [key]: value }
  if (key === 'author') {
    // La saisie ne relit les Pull Requests qu'une fois le login tapé.
    clearTimeout(authorTimer)
    authorTimer = setTimeout(applyFilters, 400)
    return
  }
  applyFilters()
}

function applyFilters() {
  clearTimeout(authorTimer)
  void preferences.saveFilters(filters.value)
  void load()
}

function resetFilters() {
  filters.value = { ...EMPTY_PULL_REQUEST_FILTERS }
  applyFilters()
}
const githubConnectors = computed(() =>
  connectors.value.filter((item) => item.provider === 'github'),
)
async function load() {
  const spaces = workspaceId.value
    ? [workspaceId.value]
    : activeSpaces.value.map((space) => space.id)
  if (spaces.length === 0) {
    loading.value = false
    return
  }
  loading.value = true
  error.value = ''
  try {
    const query = {
      repository: filters.value.repository || undefined,
      state: filters.value.state || undefined,
      author: filters.value.author.trim() || undefined,
      review: filters.value.review || undefined,
      checks: filters.value.checks || undefined,
    }
    const pages = await Promise.all(spaces.map((id) => api.githubPullRequests(id, query)))
    rows.value = pages.flat().sort((left, right) => right.updatedAt.localeCompare(left.updatedAt))
    knownRepositories.value = [
      ...new Set([...knownRepositories.value, ...rows.value.map((row) => row.repository)]),
    ].sort()
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : 'Chargement des Pull Requests impossible.'
  } finally {
    loading.value = false
  }
}

async function reconcile() {
  if (syncing.value) return
  syncing.value = true
  error.value = ''
  message.value = 'Synchronisation lancée : la lecture de GitHub peut prendre quelques minutes.'
  try {
    const runs = await Promise.all(
      githubConnectors.value.map(async (connector) => {
        const started = await api.reconcileGitHub(connector.id, repository.value || undefined)
        return waitGitHubSync(connector.id, started, { onProgress: () => void load() })
      }),
    )
    message.value = runs.map(describeGitHubSync).join(' ')
    await load()
  } catch (cause) {
    message.value = ''
    error.value = cause instanceof Error ? cause.message : 'Réconciliation GitHub impossible.'
  } finally {
    syncing.value = false
  }
}

function statusLabel(row: GitHubPullRequest) {
  if (row.merged) return 'Mergée'
  if (row.draft) return 'Brouillon'
  return row.state === 'closed' ? 'Fermée' : 'Ouverte'
}

function issueStateLabel(state: string) {
  if (state === 'closed') return 'fermée'
  if (state === 'open') return 'ouverte'
  return state
}

function sourceDate(value?: string) {
  if (!value) return ''
  return new Intl.DateTimeFormat('fr-FR', { dateStyle: 'medium' }).format(new Date(value))
}

onMounted(async () => {
  await Promise.all([workspace.load(), preferences.ready()])
  const saved = { ...preferences.pullRequestFilters.value }
  // Un espace archivé depuis ne doit pas vider la page : on revient à tous les espaces.
  if (saved.workspaceId && !workspace.spaces.value.some((space) => space.id === saved.workspaceId))
    saved.workspaceId = ''
  filters.value = saved
  connectors.value = await api.connectors()
  await load()
  // Une synchronisation lancée avant d'ouvrir la page continue sur le serveur : on la suit.
  for (const connector of githubConnectors.value) {
    const run = await api.githubSyncStatus(connector.id).catch(() => null)
    if (run?.status === 'running' && !syncing.value) {
      syncing.value = true
      message.value = 'Synchronisation GitHub en cours…'
      void waitGitHubSync(connector.id, run, { onProgress: () => void load() })
        .then(async (finished) => {
          message.value = describeGitHubSync(finished)
          await load()
        })
        .finally(() => {
          syncing.value = false
        })
    }
  }
})
onBeforeUnmount(() => {
  // Un login en cours de saisie est enregistré même si l'on quitte la page avant le délai.
  if (authorTimer !== undefined) applyFilters()
})
useLiveRefresh(() => void load(), { include: ['github'] })
</script>

<template>
  <div class="mx-auto grid w-full max-w-6xl gap-4">
    <header class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h2 class="text-lg font-semibold">Pull requests</h2>
        <p class="text-sm text-muted-foreground">
          Suivre les Pull Requests, leurs checks et leurs liens Girdra.
        </p>
      </div>
      <Button type="button" :disabled="syncing || githubConnectors.length === 0" @click="reconcile">
        {{ syncing ? 'Synchronisation…' : 'Synchroniser GitHub' }}
      </Button>
    </header>
    <InlineAlert v-if="error" variant="error" title="Erreur">{{ error }}</InlineAlert>
    <InlineAlert v-if="message" variant="success" title="Synchronisation">{{
      message
    }}</InlineAlert>
    <Card class="grid gap-3 p-4" aria-label="Filtres des Pull Requests" role="group">
      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-6">
        <div class="grid gap-1.5">
          <span class="ds-caption text-muted-foreground">Espace</span>
          <SelectField
            :model-value="filters.workspaceId"
            :options="workspaceOptions"
            aria-label="Espace"
            @update:model-value="setFilter('workspaceId', $event)"
          />
        </div>
        <div class="grid gap-1.5">
          <span class="ds-caption text-muted-foreground">Dépôt</span>
          <SelectField
            :model-value="filters.repository"
            :options="repositoryOptions"
            aria-label="Dépôt"
            @update:model-value="setFilter('repository', $event)"
          />
        </div>
        <div class="grid gap-1.5">
          <span class="ds-caption text-muted-foreground">État</span>
          <SelectField
            :model-value="filters.state"
            :options="STATE_OPTIONS"
            aria-label="État"
            @update:model-value="setFilter('state', $event as GitHubPullRequestFilters['state'])"
          />
        </div>
        <label class="grid gap-1.5">
          <span class="ds-caption text-muted-foreground">Auteur</span>
          <Input
            :model-value="filters.author"
            placeholder="Login GitHub"
            class="md:h-9"
            @update:model-value="setFilter('author', $event)"
            @keyup.enter="applyFilters"
          />
        </label>
        <div class="grid gap-1.5">
          <span class="ds-caption text-muted-foreground">Revue</span>
          <SelectField
            :model-value="filters.review"
            :options="REVIEW_OPTIONS"
            aria-label="Revue"
            @update:model-value="setFilter('review', $event as GitHubPullRequestFilters['review'])"
          />
        </div>
        <div class="grid gap-1.5">
          <span class="ds-caption text-muted-foreground">Checks</span>
          <SelectField
            :model-value="filters.checks"
            :options="CHECKS_OPTIONS"
            aria-label="Checks"
            @update:model-value="setFilter('checks', $event as GitHubPullRequestFilters['checks'])"
          />
        </div>
      </div>
      <div v-if="filtered" class="flex justify-end">
        <Button type="button" variant="ghost" size="sm" @click="resetFilters">
          Réinitialiser les filtres
        </Button>
      </div>
    </Card>
    <Card v-if="loading" class="p-5" role="status">Chargement des Pull Requests…</Card>
    <Card v-else-if="rows.length === 0" class="p-5">Aucune Pull Request synchronisée.</Card>
    <div v-else class="grid gap-3">
      <Card v-for="row in rows" :key="row.id" class="grid gap-2 p-4">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="min-w-0">
            <a
              :href="externalUrl(row.url)"
              target="_blank"
              rel="noreferrer"
              class="font-semibold hover:underline"
            >
              {{ row.repository }} #{{ row.number }} — {{ row.title }}
            </a>
            <p class="text-sm text-muted-foreground">
              {{ row.author }} · {{ row.headRef }} → {{ row.baseRef }}
            </p>
          </div>
          <span class="rounded-full border px-2 py-1 text-xs">{{ statusLabel(row) }}</span>
        </div>
        <div class="flex flex-wrap gap-2 text-xs text-muted-foreground">
          <span>Revue : {{ row.reviewState }}</span
          ><span>Checks : {{ row.checksState }}</span>
          <span v-if="row.issueLinks.length > 0">{{ row.issueLinks.length }} lien(s) Girdra</span>
        </div>
        <div v-if="row.issueLinks.length > 0" class="grid gap-1 text-sm">
          <span class="font-medium">Issues et cartes liées</span>
          <div v-for="link in row.issueLinks" :key="link.id" class="flex flex-wrap gap-2">
            <a
              :href="externalUrl(link.url)"
              target="_blank"
              rel="noreferrer"
              class="hover:underline"
            >
              #{{ link.issueNumber }} — {{ link.title }}
            </a>
            <span class="text-xs text-muted-foreground">
              Issue {{ issueStateLabel(link.state)
              }}<template v-if="link.sourceCreatedAt">
                · créée le {{ sourceDate(link.sourceCreatedAt) }}</template
              >
              <template v-if="link.author"> · par {{ link.author }}</template>
            </span>
            <RouterLink
              v-if="link.listId"
              :to="{ path: '/listes', query: { listId: link.listId, item: link.itemId } }"
              class="text-muted-foreground hover:underline"
            >
              Ouvrir la carte
            </RouterLink>
            <span v-if="link.labels?.length" class="text-xs text-muted-foreground">
              Labels : {{ link.labels.join(', ') }}
            </span>
            <span v-if="link.milestone" class="text-xs text-muted-foreground">
              Jalon : {{ link.milestone }}
            </span>
          </div>
        </div>
      </Card>
    </div>
  </div>
</template>
