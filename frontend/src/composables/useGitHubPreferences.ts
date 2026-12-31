import { computed, ref } from 'vue'
import {
  api,
  ApiError,
  type GitHubAppPreferences,
  type GitHubPullRequestFilters,
  type PinnedWorkflow,
} from '@/lib/api'

/**
 * Choix durables de l'app GitHub : filtres de la page Pull requests et workflow épinglé par liste.
 * Source unique : la préférence serveur de l'utilisateur (comme les apps épinglées), relue une fois
 * et partagée par toute l'application. Chaque changement est rejoué sur la version à jour en cas
 * de conflit (409), sans écraser les apps épinglées, que le serveur conserve.
 */
export const EMPTY_PULL_REQUEST_FILTERS: GitHubPullRequestFilters = {
  workspaceId: '',
  repository: '',
  state: '',
  author: '',
  review: '',
  checks: '',
}

const emptyPreferences = (): GitHubAppPreferences => ({
  pullRequestFilters: { ...EMPTY_PULL_REQUEST_FILTERS },
  pinnedWorkflows: [],
})

const preferences = ref<GitHubAppPreferences>(emptyPreferences())
const version = ref(0)
const loaded = ref(false)
const error = ref('')
let loading: Promise<void> | null = null

function apply(value: { version: number; github?: GitHubAppPreferences }) {
  version.value = value.version
  preferences.value = {
    pullRequestFilters: {
      ...EMPTY_PULL_REQUEST_FILTERS,
      ...(value.github?.pullRequestFilters ?? {}),
    },
    pinnedWorkflows: value.github?.pinnedWorkflows ?? [],
  }
  loaded.value = true
}

async function load(force = false): Promise<void> {
  if (loading && !force) return loading
  loading = Promise.resolve()
    .then(() => api.appPreferences())
    .then((value) => {
      apply(value)
      error.value = ''
    })
    .catch((cause: unknown) => {
      loading = null
      error.value = cause instanceof Error ? cause.message : 'Préférences GitHub indisponibles.'
    })
  return loading
}

/** Applique `change` aux préférences à jour puis les enregistre ; un conflit relit et rejoue. */
async function update(
  change: (current: GitHubAppPreferences) => GitHubAppPreferences,
  retry = true,
): Promise<void> {
  await load()
  const previous = preferences.value
  const next = change(previous)
  preferences.value = next
  try {
    apply(await api.updateAppPreferences({ version: version.value, github: next }))
    error.value = ''
  } catch (cause) {
    if (retry && cause instanceof ApiError && cause.status === 409) {
      await load(true)
      return update(change, false)
    }
    preferences.value = previous
    error.value = cause instanceof Error ? cause.message : 'Enregistrement impossible.'
  }
}

const sameRepository = (left: string, right: string) => left.toLowerCase() === right.toLowerCase()

function pinnedWorkflow(listId: string, repository: string): PinnedWorkflow | undefined {
  return preferences.value.pinnedWorkflows.find(
    (pin) => pin.listId === listId && sameRepository(pin.repository, repository),
  )
}

export function useGitHubPreferences() {
  void load()
  return {
    loaded: computed(() => loaded.value),
    error: computed(() => error.value),
    pullRequestFilters: computed(() => preferences.value.pullRequestFilters),
    ready: () => load(),
    pinnedWorkflow,
    saveFilters: (filters: GitHubPullRequestFilters) =>
      update((current) => ({ ...current, pullRequestFilters: { ...filters } })),
    /** `workflow` absent : la liste revient à tous les workflows du dépôt. */
    pinWorkflow: (
      listId: string,
      repository: string,
      workflow?: { id: number; name?: string | undefined },
    ) =>
      update((current) => ({
        ...current,
        pinnedWorkflows: [
          ...current.pinnedWorkflows.filter(
            (pin) => !(pin.listId === listId && sameRepository(pin.repository, repository)),
          ),
          ...(workflow
            ? [
                {
                  listId,
                  repository,
                  workflowId: workflow.id,
                  ...(workflow.name ? { workflowName: workflow.name } : {}),
                },
              ]
            : []),
        ],
      })),
  }
}

/** Réservé aux tests : remet l'état partagé à zéro. */
export function resetGitHubPreferencesForTest() {
  preferences.value = emptyPreferences()
  version.value = 0
  loaded.value = false
  error.value = ''
  loading = null
}
