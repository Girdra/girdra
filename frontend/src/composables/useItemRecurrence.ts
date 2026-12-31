import { computed, ref, watch, type Ref } from 'vue'
import {
  api,
  ApiError,
  type RecurrenceInput,
  type RecurrenceRule,
  type RecurrenceTarget,
} from '@/lib/api'

const UPCOMING = 5

/**
 * Récurrence d'un item : la règle active qui le cible, ses prochaines occurrences (calculées par le
 * serveur, jamais ici) et les actions de cycle de vie. Un conflit de version relit sans écraser.
 */
export function useItemRecurrence(target: Ref<RecurrenceTarget | undefined>) {
  const itemId = computed(() => target.value?.id)
  const dueAt = computed(() => target.value?.dueAt)
  const rule = ref<RecurrenceRule | null>(null)
  const upcoming = ref<string[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')
  const notice = ref('')
  let token = 0

  async function refreshUpcoming() {
    const current = rule.value
    if (!current || current.archivedAt) {
      upcoming.value = []
      return
    }
    try {
      upcoming.value = await api.previewRecurrence(
        target.value ?? { id: current.targetId, listId: current.listId, title: current.title },
        inputOf(current),
        new Date().toISOString(),
        UPCOMING,
      )
    } catch {
      upcoming.value = []
    }
  }

  async function load() {
    const id = itemId.value
    const mine = ++token
    rule.value = null
    upcoming.value = []
    error.value = ''
    loaded.value = false
    if (!id) return
    loading.value = true
    try {
      const rules = await api.listRecurrenceRules(id)
      if (mine !== token) return
      rule.value = rules.find((entry) => !entry.archivedAt) ?? null
      await refreshUpcoming()
    } catch {
      if (mine === token) error.value = 'Impossible de charger la récurrence.'
    } finally {
      if (mine === token) {
        loading.value = false
        loaded.value = true
      }
    }
  }

  watch([itemId, dueAt], () => void load(), { immediate: true })

  async function run(work: () => Promise<RecurrenceRule>, failure: string) {
    notice.value = ''
    try {
      rule.value = await work()
      await refreshUpcoming()
      return rule.value
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        notice.value = 'Cette récurrence a été modifiée ailleurs : elle a été rechargée.'
        await load()
      } else if (cause instanceof ApiError && cause.status === 422) {
        notice.value = cause.message || failure
      } else notice.value = failure
      return undefined
    }
  }

  const save = (input: RecurrenceInput) =>
    run(
      () => api.saveRecurrenceRule(target.value!, input, rule.value ?? undefined),
      'Impossible d’enregistrer la récurrence.',
    )
  const change = (action: 'pause' | 'resume' | 'archive') => {
    const current = rule.value
    if (!current) return Promise.resolve(undefined)
    return run(
      () => api.changeRecurrenceRule(current, action),
      'Impossible de modifier la récurrence.',
    )
  }
  const pause = () => change('pause')
  const resume = () => change('resume')
  async function remove() {
    const saved = await change('archive')
    if (saved) {
      rule.value = null
      upcoming.value = []
    }
    return saved
  }

  const hasRule = computed(() => rule.value !== null)
  return {
    rule,
    upcoming,
    loading,
    loaded,
    error,
    notice,
    hasRule,
    load,
    save,
    pause,
    resume,
    remove,
  }
}

/** Corps d'écriture d'une règle existante (pour l'aperçu de ses prochaines occurrences). */
export function inputOf(rule: RecurrenceRule): RecurrenceInput {
  return {
    frequency: rule.frequency,
    interval: rule.interval,
    ...(rule.weekdays.length ? { weekdays: rule.weekdays } : {}),
    ...(rule.dayOfMonth ? { dayOfMonth: rule.dayOfMonth } : {}),
    ...(rule.position ? { position: rule.position } : {}),
    ...(rule.month ? { month: rule.month } : {}),
    startAt: rule.startAt,
    ...(rule.endAt ? { endAt: rule.endAt } : {}),
    ...(rule.maxCount ? { maxCount: rule.maxCount } : {}),
    strategy: rule.strategy,
  }
}
