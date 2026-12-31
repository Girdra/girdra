import { computed, ref } from 'vue'
import { api, ApiError } from '@/lib/api'
import { pinnedApps, togglePinned } from '@/lib/apps'
import { t } from '@/i18n'

/**
 * Apps pinned to the left rail. Single source: the server preference of the member (optimistic
 * version). State shared by the whole application, loaded once.
 */
const pinned = ref<string[]>([])
const version = ref(0)
const saving = ref(false)
const error = ref('')
let loading: Promise<void> | null = null

async function load(force = false) {
  if (loading && !force) return loading
  loading = Promise.resolve()
    .then(() => api.appPreferences())
    .then((value) => {
      pinned.value = value.pinned ?? []
      version.value = value.version
      error.value = ''
    })
    .catch((cause: unknown) => {
      loading = null
      error.value = cause instanceof Error ? cause.message : t('apps.loadFailed')
    })
  return loading
}

async function save(next: string[], retry = true): Promise<void> {
  const previous = pinned.value
  pinned.value = next
  saving.value = true
  try {
    const value = await api.updateAppPreferences({ version: version.value, pinned: next })
    pinned.value = value.pinned ?? []
    version.value = value.version
    error.value = ''
  } catch (cause) {
    if (retry && cause instanceof ApiError && cause.status === 409) {
      // Changed elsewhere: read again, then apply the requested change to the current version.
      const wanted = next.filter((id) => !previous.includes(id))
      const removed = previous.filter((id) => !next.includes(id))
      await load(true)
      const merged = [
        ...pinned.value.filter((id) => !removed.includes(id)),
        ...wanted.filter((id) => !pinned.value.includes(id)),
      ]
      return save(merged, false)
    }
    pinned.value = previous
    error.value = cause instanceof Error ? cause.message : t('githubMapping.saveFailed')
  } finally {
    saving.value = false
  }
}

export function useAppPins() {
  void load()
  return {
    pinned: computed(() => pinned.value),
    apps: computed(() => pinnedApps(pinned.value)),
    saving: computed(() => saving.value),
    error: computed(() => error.value),
    isPinned: (id: string) => pinned.value.includes(id),
    toggle: (id: string) => save(togglePinned(pinned.value, id)),
    reload: () => load(true),
  }
}

/** Reserved for tests: resets the shared state. */
export function resetAppPinsForTest() {
  pinned.value = []
  version.value = 0
  saving.value = false
  error.value = ''
  loading = null
}
