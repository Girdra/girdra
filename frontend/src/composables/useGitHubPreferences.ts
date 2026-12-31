import { computed, ref } from 'vue'
import {
  api,
  ApiError,
  type GitHubAppPreferences,
  type GitHubPullRequestFilters,
  type PinnedWorkflow,
} from '@/lib/api'
import { t } from '@/i18n'

/**
 * Lasting choices of the GitHub app: filters of the Pull requests page and pinned workflow per
 * list. Single source: the server preference of the member (like the pinned apps), read once and
 * shared by the whole application. Each change is applied again to the current version after a
 * conflict (409), without overwriting the pinned apps, which the server keeps.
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
      error.value = cause instanceof Error ? cause.message : t('githubPreferences.unavailable')
    })
  return loading
}

/**
 * Applies `change` to the current preferences then saves them; a conflict reads and applies again.
 */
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
    error.value = cause instanceof Error ? cause.message : t('githubMapping.saveFailed')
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
    /** `workflow` absent: the list goes back to all the workflows of the repository. */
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

/** Reserved for tests: resets the shared state. */
export function resetGitHubPreferencesForTest() {
  preferences.value = emptyPreferences()
  version.value = 0
  loaded.value = false
  error.value = ''
  loading = null
}
