import { computed, ref } from 'vue'
import { api, ApiError } from '@/lib/api'
import { pinnedApps, togglePinned } from '@/lib/apps'

/**
 * Apps épinglées dans le rail de gauche. Source unique : la préférence serveur de l'utilisateur
 * (version optimiste). État partagé par toute l'application, chargé une fois.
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
      error.value = cause instanceof Error ? cause.message : 'Chargement des apps impossible.'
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
      // Modifiée ailleurs : relire puis rejouer le changement demandé sur la version à jour.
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
    error.value = cause instanceof Error ? cause.message : 'Enregistrement impossible.'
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

/** Réservé aux tests : remet l'état partagé à zéro. */
export function resetAppPinsForTest() {
  pinned.value = []
  version.value = 0
  saving.value = false
  error.value = ''
  loading = null
}
