import { computed, readonly, ref } from 'vue'
import { api } from '@/lib/api'
import { FRONT_VERSION, versionsDiffer } from '@/lib/version'

const apiVersion = ref<string | null>(null)
const state = ref<'idle' | 'loading' | 'ready' | 'unavailable'>('idle')

/** Versions en service : celle du bundle chargé (front) et celle annoncée par l'API (back). */
export function useAppVersions() {
  async function load() {
    state.value = 'loading'
    try {
      const health = await api.health()
      apiVersion.value = health.version?.trim() || null
      state.value = apiVersion.value ? 'ready' : 'unavailable'
    } catch {
      apiVersion.value = null
      state.value = 'unavailable'
    }
  }
  return {
    front: FRONT_VERSION,
    api: readonly(apiVersion),
    state: readonly(state),
    mismatch: computed(() => versionsDiffer(FRONT_VERSION, apiVersion.value)),
    load,
  }
}
