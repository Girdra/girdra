<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowDown, ArrowUp, Check, Clock3, ExternalLink, Settings2 } from '@lucide/vue'

import Card from '@/components/ui/Card.vue'
import {
  api,
  ApiError,
  type HomeWidget,
  type OrganizationItem,
  type OrganizationList,
} from '@/lib/api'
import {
  formatHomeDeadlineDate,
  homeDeadlineBucket,
  postponeHomeDeadline,
} from '@/lib/homeDeadlines'
import type { GitHubPullRequest } from '@/types/api'
import { useAuth } from '@/composables/useAuth'

type Widget = { id: HomeWidget; label: string }
const widgetOptions: Widget[] = [
  { id: 'deadlines', label: 'Échéances' },
  { id: 'to-process', label: 'À traiter' },
]
const defaultWidgets: HomeWidget[] = ['deadlines', 'to-process']
const { isAdmin, assigneeId } = useAuth()
const widgets = ref<HomeWidget[]>(defaultWidgets)
const preferencesVersion = ref(1)
const items = ref<OrganizationItem[]>([])
const listsByID = ref(new Map<string, OrganizationList>())
const unreadNotifications = ref(0)
const pendingPullRequests = ref<GitHubPullRequest[]>([])
const pullRequestsError = ref('')
const currentUserEmail = ref('')
const currentUserName = ref('')
const closedStatuses = ref(new Map<string, Set<string>>())
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const configure = ref(false)

const widgetLabel = (id: HomeWidget) =>
  widgetOptions.find((widget) => widget.id === id)?.label ?? id
const sourceListName = (item: OrganizationItem) => {
  const sourceListId = item.source?.listId || item.listId
  return listsByID.value.get(sourceListId)?.name ?? 'Liste inconnue'
}
const visibleItems = computed(() => {
  const candidates = items.value.filter((item) => {
    const list = listsByID.value.get(item.listId)
    const sourceRef = item.sourceRef
    if (!item.dueAt || item.completedAt || item.source?.completedAt) return false

    if (sourceRef) {
      if (sourceRef.domain !== 'item') return false
      if (!item.source?.available || item.source.archived || !item.source.itemId) return false
      if (item.source.statusGroup === 'done' || item.source.statusGroup === 'closed') return false
    } else if (list?.capability === 'projected') {
      return false
    }

    // Un élément assigné à d'autres utilisateurs ne remonte pas dans « À faire aujourd'hui ».
    if (item.assignees?.length && !item.assignees.includes(assigneeId.value)) return false
    const assignee = item.owner?.trim().toLocaleLowerCase() ?? ''
    const currentAssignees = [currentUserEmail.value, currentUserName.value]
      .map((value) => value.trim().toLocaleLowerCase())
      .filter(Boolean)
    if (assignee && !currentAssignees.includes(assignee)) return false
    if (sourceRef) return true

    const closed = closedStatuses.value.get(item.listId)
    return !closed?.has(item.status)
  })
  candidates.sort((left, right) => {
    const leftProjected = listsByID.value.get(left.listId)?.capability === 'projected'
    const rightProjected = listsByID.value.get(right.listId)?.capability === 'projected'
    return Number(leftProjected) - Number(rightProjected)
  })

  const seenSources = new Set<string>()
  return candidates.filter((item) => {
    const identity = item.source?.itemId ?? item.id
    if (seenSources.has(identity)) return false
    seenSources.add(identity)

    return true
  })
})
const groups = computed(() => {
  const now = new Date()
  const buckets: Record<'overdue' | 'today' | 'week' | 'later', OrganizationItem[]> = {
    overdue: [],
    today: [],
    week: [],
    later: [],
  }
  for (const item of visibleItems.value) {
    buckets[homeDeadlineBucket(item.dueAt!, now)].push(item)
  }
  return [
    { id: 'overdue', title: 'En retard' },
    { id: 'today', title: 'Aujourd’hui' },
    { id: 'week', title: 'Cette semaine' },
    { id: 'later', title: 'Plus tard' },
  ].map((group) => ({
    ...group,
    items: buckets[group.id]!.sort((a, b) => (a.dueAt ?? '').localeCompare(b.dueAt ?? '')),
  }))
})

const readHome = async () => {
  loading.value = true
  error.value = ''
  try {
    const [preferences, lists, notifications, session] = await Promise.all([
      api.appPreferences(),
      api.listOrganizationLists(),
      api.notifications(),
      api.session(),
    ])
    currentUserEmail.value = session.email ?? ''
    currentUserName.value = session.name ?? ''
    preferencesVersion.value = preferences.version
    widgets.value = preferences.home ? [...preferences.home.widgets] : [...defaultWidgets]
    unreadNotifications.value = notifications.filter((notification) => !notification.readAt).length
    listsByID.value = new Map(lists.map((list) => [list.id, list]))
    closedStatuses.value = new Map(
      lists.map((list) => [
        list.id,
        new Set(
          (list.statuses ?? [])
            .filter((status) => status.group !== 'active')
            .flatMap((status) => [status.id, status.name]),
        ),
      ]),
    )
    const loaded = await Promise.all(
      lists.map((list) => api.listOrganizationItems(list.id, false, { summary: true })),
    )
    items.value = loaded.flat()
    pullRequestsError.value = ''
    pendingPullRequests.value = []
    try {
      if (!isAdmin.value) return
      const spaces = await api.listOrganizationSpaces()
      const pullResults = await Promise.allSettled(
        spaces.map((space) => api.githubPullRequests(space.id, { state: 'open' })),
      )
      const failedSpaces = pullResults.filter((result) => result.status === 'rejected').length
      if (failedSpaces) {
        pullRequestsError.value =
          'Impossible de charger les Pull Requests dans tous les espaces. Le nombre affiché est indisponible.'
      } else {
        pendingPullRequests.value = pullResults
          .flatMap((result) => (result.status === 'fulfilled' ? result.value : []))
          .filter(
            (pull) => !pull.draft && ['pending', 'changes_requested'].includes(pull.reviewState),
          )
      }
    } catch {
      pullRequestsError.value =
        'Impossible de charger les espaces pour vérifier les Pull Requests. Le nombre est indisponible.'
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Impossible de charger l’accueil.'
  } finally {
    loading.value = false
  }
}

const saveWidgets = async (next: HomeWidget[]) => {
  saving.value = true
  try {
    const saved = await api.updateAppPreferences({
      version: preferencesVersion.value,
      home: { widgets: next },
    })
    preferencesVersion.value = saved.version
    widgets.value = [...next]
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      try {
        const latest = await api.appPreferences()
        preferencesVersion.value = latest.version
        widgets.value = latest.home ? [...latest.home.widgets] : [...defaultWidgets]
        error.value =
          'Les préférences ont changé dans une autre session. Les réglages du serveur ont été rechargés ; réappliquez votre choix.'
        return
      } catch {
        error.value =
          'Les préférences ont changé ailleurs, mais leur rechargement a échoué. Réessayez.'
        return
      }
    }
    error.value = cause instanceof Error ? cause.message : 'Impossible d’enregistrer les widgets.'
  } finally {
    saving.value = false
  }
}

const toggleWidget = (id: HomeWidget) => {
  const next = widgets.value.includes(id)
    ? widgets.value.filter((widget) => widget !== id)
    : [...widgets.value, id]
  void saveWidgets(next)
}
const moveWidget = (index: number, direction: -1 | 1) => {
  const target = index + direction
  if (target < 0 || target >= widgets.value.length) return
  const next = [...widgets.value]
  ;[next[index], next[target]] = [next[target]!, next[index]!]
  void saveWidgets(next)
}
const mutationTarget = async (item: OrganizationItem) => {
  let target = item
  const visited = new Set([item.id])

  for (let depth = 0; depth < 5; depth++) {
    const list = listsByID.value.get(target.listId)
    if (!target.sourceRef && list?.capability !== 'projected') return target

    const sourceID =
      target.source?.itemId ?? (target.sourceRef?.domain === 'item' ? target.sourceRef.id : '')
    if (!sourceID || visited.has(sourceID)) break

    visited.add(sourceID)
    target = await api.getOrganizationItem(sourceID)
  }

  throw new Error('La source de cette échéance ne peut pas être modifiée ici.')
}
const canMutate = (item: OrganizationItem) =>
  !item.sourceRef ||
  (item.sourceRef.domain === 'item' &&
    Boolean(item.source?.itemId) &&
    item.source?.available === true &&
    item.source.archived !== true)
const openItem = (item: OrganizationItem) => {
  const id = item.sourceRef ? (item.source?.itemId ?? item.id) : item.id
  const listId = item.sourceRef ? (item.source?.listId ?? item.listId) : item.listId

  return `/listes?listId=${encodeURIComponent(listId)}&item=${encodeURIComponent(id)}`
}
const formatDate = (value?: string) => formatHomeDeadlineDate(value)
const postpone = async (item: OrganizationItem, days: number) => {
  if (!item.dueAt) return
  const dueAt = postponeHomeDeadline(item.dueAt, days)
  if (!dueAt) {
    error.value = 'Impossible de reporter cette échéance dans le fuseau local.'
    return
  }
  try {
    const target = await mutationTarget(item)
    await api.saveOrganizationItem(target, { dueAt })
    await readHome()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Impossible de reporter cette échéance.'
  }
}
const complete = async (item: OrganizationItem) => {
  try {
    const target = await mutationTarget(item)
    await api.completeOrganizationItem(target.id, {
      version: target.version,
      occurredAt: new Date().toISOString(),
    })
    await readHome()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Impossible de terminer cet élément.'
  }
}

onMounted(() => void readHome())
</script>

<template>
  <div class="mx-auto flex w-full max-w-6xl flex-col gap-5 sm:gap-6">
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <p class="text-sm text-muted-foreground">Accueil</p>
        <h2 class="mt-1 text-xl font-semibold tracking-tight sm:text-3xl">À faire aujourd’hui</h2>
        <p class="mt-2 text-sm text-muted-foreground">
          Vos échéances et éléments à traiter, sans recopier les données de leurs listes.
        </p>
      </div>
      <button
        type="button"
        class="inline-flex min-h-11 items-center gap-2 rounded-lg border px-3 text-sm hover:bg-accent"
        :aria-expanded="configure"
        @click="configure = !configure"
      >
        <Settings2 class="size-4" aria-hidden="true" /> Personnaliser
      </button>
    </header>
    <section v-if="configure" class="rounded-xl border p-4" aria-label="Personnaliser les widgets">
      <h3 class="font-semibold">Widgets affichés</h3>
      <p class="mt-1 text-sm text-muted-foreground">
        Votre choix et leur ordre sont enregistrés sur le serveur.
      </p>
      <div class="mt-3 flex flex-wrap gap-3">
        <label
          v-for="widget in widgetOptions"
          :key="widget.id"
          class="flex min-h-11 items-center gap-2 text-sm"
        >
          <input
            type="checkbox"
            :checked="widgets.includes(widget.id)"
            :disabled="saving"
            @change="toggleWidget(widget.id)"
          />
          {{ widget.label }}
        </label>
      </div>
      <ol class="mt-3 flex flex-wrap gap-2">
        <li
          v-for="(widget, index) in widgets"
          :key="widget"
          class="flex items-center gap-1 rounded-md border px-2"
        >
          <span class="text-sm">{{ widgetLabel(widget) }}</span>
          <button
            type="button"
            :disabled="saving || index === 0"
            :aria-label="`Monter ${widgetLabel(widget)}`"
            class="min-h-10 px-2"
            @click="moveWidget(index, -1)"
          >
            <ArrowUp class="size-4" />
          </button>
          <button
            type="button"
            :disabled="saving || index === widgets.length - 1"
            :aria-label="`Descendre ${widgetLabel(widget)}`"
            class="min-h-10 px-2"
            @click="moveWidget(index, 1)"
          >
            <ArrowDown class="size-4" />
          </button>
        </li>
      </ol>
    </section>
    <p
      v-if="error"
      role="alert"
      class="rounded-lg border border-destructive/50 p-3 text-sm text-destructive"
    >
      {{ error }}
    </p>
    <p v-if="loading" role="status" class="text-sm text-muted-foreground">
      Chargement de l’accueil…
    </p>
    <template v-else>
      <template v-for="widget in widgets" :key="widget">
        <section v-if="widget === 'deadlines'" aria-label="Échéances" class="space-y-4">
          <h3 class="text-lg font-semibold">Échéances</h3>
          <div class="grid gap-4 lg:grid-cols-2">
            <Card v-for="group in groups" :key="group.id" class="p-4">
              <h4 class="font-semibold">
                {{ group.title }}
                <span class="text-sm text-muted-foreground">({{ group.items.length }})</span>
              </h4>
              <ul v-if="group.items.length" class="mt-3 divide-y">
                <li v-for="item in group.items" :key="item.id" class="py-3">
                  <div class="flex items-start justify-between gap-3">
                    <div class="min-w-0">
                      <RouterLink
                        :to="openItem(item)"
                        class="font-medium underline-offset-4 hover:underline"
                        >{{ item.title }}</RouterLink
                      >
                      <p class="text-sm text-muted-foreground">
                        {{ sourceListName(item) }} · {{ formatDate(item.dueAt) }}
                      </p>
                    </div>
                    <div class="flex shrink-0 flex-wrap justify-end gap-1">
                      <button
                        v-if="canMutate(item)"
                        type="button"
                        class="min-h-10 rounded-md px-2 text-sm hover:bg-accent"
                        :aria-label="`Terminer ${item.title}`"
                        @click="complete(item)"
                      >
                        <Check class="size-4" />
                      </button>
                      <button
                        v-if="canMutate(item)"
                        type="button"
                        class="min-h-10 rounded-md px-2 text-sm hover:bg-accent"
                        :aria-label="`Reporter ${item.title} d’un jour`"
                        @click="postpone(item, 1)"
                      >
                        +1 j
                      </button>
                      <button
                        v-if="canMutate(item)"
                        type="button"
                        class="min-h-10 rounded-md px-2 text-sm hover:bg-accent"
                        :aria-label="`Reporter ${item.title} d’une semaine`"
                        @click="postpone(item, 7)"
                      >
                        +1 sem.
                      </button>
                    </div>
                  </div>
                </li>
              </ul>
              <p v-else class="mt-3 text-sm text-muted-foreground">Aucune échéance.</p>
            </Card>
          </div>
        </section>
        <section v-else-if="widget === 'to-process'" aria-label="À traiter">
          <h3 class="text-lg font-semibold">À traiter</h3>
          <div class="mt-3 grid gap-4 sm:grid-cols-2">
            <Card class="p-4">
              <p class="text-sm text-muted-foreground">Notifications non lues</p>
              <p class="mt-1 text-2xl font-semibold">{{ unreadNotifications }}</p>
              <RouterLink
                to="/notifications"
                class="mt-2 inline-flex min-h-10 items-center gap-1 text-sm underline"
                >Ouvrir l’Inbox <ExternalLink class="size-3"
              /></RouterLink>
            </Card>
            <Card v-if="isAdmin" class="p-4">
              <p class="text-sm text-muted-foreground">PR en attente</p>
              <p class="mt-1 text-2xl font-semibold">
                {{ pullRequestsError ? 'Indisponible' : pendingPullRequests.length }}
              </p>
              <p v-if="pullRequestsError" role="status" class="mt-1 text-sm text-muted-foreground">
                {{ pullRequestsError }}
              </p>
              <RouterLink
                to="/apps/github/pull-requests"
                class="mt-2 inline-flex min-h-10 items-center gap-1 text-sm underline"
                ><Clock3 class="size-4" /> Voir les PR</RouterLink
              >
            </Card>
          </div>
        </section>
      </template>
    </template>
  </div>
</template>
