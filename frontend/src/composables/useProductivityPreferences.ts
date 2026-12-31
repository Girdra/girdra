import { computed, ref } from 'vue'
import { archiveSavedView, createSavedView, listSavedViews } from '@/lib/api'

const STORAGE_KEY = 'girdra-productivity-preferences'

type Preferences = {
  sidebarCollapsed: boolean
  shortcutsEnabled: boolean
  activityVisible: boolean
  favorites: string[]
  recent: string[]
  views: Record<string, string>
  savedViews: Record<string, Array<{ name: string; state: string }>>
}

const defaults: Preferences = {
  sidebarCollapsed: false,
  shortcutsEnabled: true,
  activityVisible: true,
  favorites: [],
  recent: [],
  views: {},
  savedViews: {},
}

function load(): Preferences {
  try {
    const value = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '{}') as Partial<Preferences>
    return {
      ...defaults,
      ...value,
      activityVisible:
        typeof value.activityVisible === 'boolean'
          ? value.activityVisible
          : defaults.activityVisible,
      favorites: Array.isArray(value.favorites) ? value.favorites : [],
      recent: Array.isArray(value.recent) ? value.recent : [],
      views: value.views && typeof value.views === 'object' ? value.views : {},
      savedViews: value.savedViews && typeof value.savedViews === 'object' ? value.savedViews : {},
    }
  } catch {
    return { ...defaults }
  }
}

const state = ref<Preferences>(load())
void listSavedViews()
  .then((views) => {
    const legacy = Object.entries(state.value.savedViews).flatMap(([domain, entries]) =>
      entries
        .filter((entry) => {
          try {
            return !JSON.parse(entry.state).id
          } catch {
            return true
          }
        })
        .map((entry) =>
          createSavedView({
            name: entry.name,
            domain,
            filters: { state: entry.state },
            sort: '',
            groupBy: '',
            density: 'confortable',
          }),
        ),
    )
    const byPath: Preferences['savedViews'] = {}
    for (const view of views)
      (byPath[view.domain] ??= []).push({ name: view.name, state: JSON.stringify(view) })
    state.value.savedViews = byPath
    persist()
    void Promise.all(legacy).catch(() => undefined)
  })
  .catch(() => undefined)

function persist() {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(state.value))
}

export function useProductivityPreferences() {
  const isFavorite = (path: string) => state.value.favorites.includes(path)
  function toggleFavorite(path: string) {
    state.value.favorites = isFavorite(path)
      ? state.value.favorites.filter((item) => item !== path)
      : [...state.value.favorites, path]
    persist()
  }
  function remember(path: string) {
    state.value.recent = [path, ...state.value.recent.filter((item) => item !== path)].slice(0, 5)
    persist()
  }
  function setView(path: string, view: string) {
    state.value.views = { ...state.value.views, [path]: view }
    persist()
  }
  function setActivityVisible(visible: boolean) {
    state.value.activityVisible = visible
    persist()
  }
  function savedViews(path: string) {
    return state.value.savedViews[path] ?? []
  }
  function saveView(path: string, name: string, view: string) {
    const current = state.value.savedViews[path] ?? []
    state.value.savedViews = {
      ...state.value.savedViews,
      [path]: [...current.filter((item) => item.name !== name), { name, state: view }],
    }
    persist()
    void createSavedView({
      name,
      domain: path,
      filters: { state: view },
      sort: '',
      groupBy: '',
      density: 'confortable',
    }).catch(() => undefined)
  }
  function removeView(path: string, name: string) {
    const existing = state.value.savedViews[path]?.find((item) => item.name === name)
    state.value.savedViews = {
      ...state.value.savedViews,
      [path]: (state.value.savedViews[path] ?? []).filter((item) => item.name !== name),
    }
    persist()
    if (existing) {
      try {
        const resource = JSON.parse(existing.state) as { id?: string; version?: number }
        if (resource.id && resource.version)
          void archiveSavedView(resource.id, resource.version).catch(() => undefined)
      } catch {
        // Legacy localStorage entries have no server identity.
      }
    }
  }
  return {
    preferences: computed(() => state.value),
    isFavorite,
    toggleFavorite,
    remember,
    setView,
    setActivityVisible,
    savedViews,
    saveView,
    removeView,
  }
}
