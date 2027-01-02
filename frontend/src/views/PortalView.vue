<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { ArrowLeft } from '@/components/icons'
import FilterChip from '@/components/ds/FilterChip.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import ListRow from '@/components/ds/ListRow.vue'
import PageHeader from '@/components/ds/PageHeader.vue'
import PortalBoard from '@/components/views/PortalBoard.vue'
import PortalTable from '@/components/views/PortalTable.vue'
import StatusIcon from '@/components/ds/StatusIcon.vue'
import StatusPill from '@/components/ds/StatusPill.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import { statusKind } from '@/lib/statusKind'
import { toneOf } from '@/lib/tones'
import { api } from '@/lib/api'
import { readPortalFilter, writePortalFilter } from '@/lib/portalFilter'
import { loadTurnstile, type TurnstileApi } from '@/lib/turnstile'
import { t } from '@/i18n'
import type {
  MyPortalRequest,
  PortalReaction,
  PortalSession,
  PublicComment,
  PublicItem,
  PublicList,
} from '@/types/api'

/**
 * Read-only view of what the owner published. It needs no session and only
 * calls the public endpoints, which answer with the published projection.
 */
const lists = ref<PublicList[]>([])
const items = ref<PublicItem[]>([])
const total = ref(0)
const nextCursor = ref('')
const loadingMore = ref(false)
const selectedList = ref('')
const selectedStatus = ref('')
const selectedView = ref('')
const opened = ref<PublicItem | null>(null)
const loading = ref(true)
const error = ref('')
const session = ref<PortalSession>({ signInAvailable: false, visitor: null })
const signInResult = ref('')
const myRequests = ref<MyPortalRequest[]>([])
const formOpen = ref(false)
const sending = ref(false)
const requestNotice = ref('')
const requestError = ref('')
const thread = ref<PublicComment[]>([])
const threadError = ref('')
const commentBody = ref('')
const replyTo = ref<PublicComment | null>(null)
const editing = ref<string | null>(null)
const editBody = ref('')
const posting = ref(false)
const sortByVotes = ref(false)
const reactions = ref<PortalReaction[]>([])
const allowedReactions = ref<string[]>([])
const voting = ref(false)
const form = reactive({ title: '', description: '', contact: '', website: '' })

const current = computed(() => lists.value.find((list) => list.id === selectedList.value))
// Only a plain https address becomes a link, whatever the API answers.
const rulesUrl = computed(() => {
  const value = current.value?.rulesUrl ?? ''
  return value.startsWith('https://') ? value : ''
})
/** A shared view the owner chose; without one, the plain list is shown. */
const currentView = computed(() => current.value?.views.find((v) => v.id === selectedView.value))
const layout = computed(() => currentView.value?.kind ?? 'list')
const kindOf = (name: string) => statusKind(current.value?.statuses ?? [], name)

function fetchPage(cursor: string) {
  const list = selectedList.value
  const status = selectedStatus.value
  const view = currentView.value?.id
  if (view) return api.publicItems(list, status, cursor, sortByVotes.value ? 'votes' : '', view)
  if (sortByVotes.value) return api.publicItems(list, status, cursor, 'votes')
  return cursor ? api.publicItems(list, status, cursor) : api.publicItems(list, status)
}

async function chooseSort(byVotes: boolean) {
  sortByVotes.value = byVotes
  await loadItems()
}

async function toggleVote(item: PublicItem) {
  if (voting.value || !session.value.visitor) return
  voting.value = true
  try {
    const state = await api.votePortalItem(item.id, !item.voted)
    item.votes = state.votes
    item.voted = state.voted
    const listed = items.value.find((entry) => entry.id === item.id)
    if (listed) Object.assign(listed, state)
  } catch (cause) {
    threadError.value = cause instanceof Error ? cause.message : t('portal.loadFailed')
  } finally {
    voting.value = false
  }
}

async function loadReactions(itemId: string) {
  try {
    const value = await api.portalReactions(itemId)
    reactions.value = value.reactions
    allowedReactions.value = value.allowed
  } catch {
    reactions.value = []
  }
}

async function react(item: PublicItem, target: string, emoji: string) {
  const mine = reactionOf(target, emoji)?.mine ?? false
  try {
    const value = await api.reactOnPortal(item.id, target, emoji, !mine)
    reactions.value = value.reactions
  } catch (cause) {
    threadError.value = cause instanceof Error ? cause.message : t('portal.loadFailed')
  }
}

const reactionOf = (target: string, emoji: string) =>
  reactions.value.find((entry) => entry.targetId === target && entry.emoji === emoji)

async function loadItems() {
  opened.value = null
  thread.value = []
  nextCursor.value = ''
  total.value = 0
  if (!selectedList.value) {
    items.value = []
    return
  }
  try {
    const page = await fetchPage('')
    items.value = page.items
    total.value = page.total
    nextCursor.value = page.nextCursor ?? ''
    error.value = ''
  } catch {
    error.value = t('portal.loadFailed')
  }
}

async function loadMore() {
  if (!nextCursor.value || loadingMore.value) return
  loadingMore.value = true
  try {
    const page = await fetchPage(nextCursor.value)
    items.value = [...items.value, ...page.items]
    total.value = page.total
    nextCursor.value = page.nextCursor ?? ''
  } catch {
    error.value = t('portal.loadFailed')
  } finally {
    loadingMore.value = false
  }
}

/** The portal opens on the active statuses of a list that also has finished ones. */
const ACTIVE = '@active'
const hasActiveFilter = computed(() => {
  const statuses = current.value?.statuses ?? []
  return statuses.some((s) => s.group === 'active') && statuses.some((s) => s.group !== 'active')
})
const defaultStatus = () => (hasActiveFilter.value ? ACTIVE : '')
/** What the address and the browser keep: an explicit « all » differs from no choice. */
const storedStatus = (status: string) => status || (hasActiveFilter.value ? 'all' : '')

async function chooseList(id: string, status = '', view = '') {
  selectedList.value = id
  selectedView.value = current.value?.views.some((entry) => entry.id === view) ? view : ''
  const known =
    current.value?.statuses.some((s) => s.id === status) ||
    (status === ACTIVE && hasActiveFilter.value)
  selectedStatus.value = status === 'all' ? '' : known ? status : defaultStatus()
  writePortalFilter({
    list: selectedList.value,
    status: storedStatus(selectedStatus.value),
    view: selectedView.value,
  })
  await loadItems()
}

async function chooseView(id: string) {
  selectedView.value = id
  writePortalFilter({
    list: selectedList.value,
    status: storedStatus(selectedStatus.value),
    view: id,
  })
  await loadItems()
}

async function chooseStatus(id: string) {
  selectedStatus.value = id
  writePortalFilter({
    list: selectedList.value,
    status: storedStatus(id),
    view: selectedView.value,
  })
  await loadItems()
}

// A visitor can change a comment of their own for a few minutes only.
const EDIT_WINDOW_MS = 15 * 60 * 1000
const canChange = (comment: PublicComment) =>
  !comment.team &&
  comment.login === session.value.visitor?.login &&
  Date.now() - new Date(comment.createdAt).getTime() < EDIT_WINDOW_MS
const topComments = computed(() => thread.value.filter((comment) => !comment.parentId))
const repliesOf = (id: string) => thread.value.filter((comment) => comment.parentId === id)

async function openItem(item: PublicItem) {
  opened.value = item
  thread.value = []
  reactions.value = []
  threadError.value = ''
  replyTo.value = null
  editing.value = null
  commentBody.value = ''
  try {
    thread.value = await api.publicComments(item.id)
    await loadReactions(item.id)
  } catch {
    threadError.value = t('portal.thread.loadFailed')
  }
}

async function sendComment() {
  const item = opened.value
  if (!item || !commentBody.value.trim() || posting.value) return
  posting.value = true
  threadError.value = ''
  try {
    await api.postPortalComment(item.id, commentBody.value, replyTo.value?.id ?? '')
    commentBody.value = ''
    replyTo.value = null
    thread.value = await api.publicComments(item.id)
  } catch {
    threadError.value = t('portal.thread.failed')
  } finally {
    posting.value = false
  }
}

async function saveEdit(comment: PublicComment) {
  const item = opened.value
  if (!item || !editBody.value.trim()) return
  try {
    await api.editPortalComment(item.id, comment.id, editBody.value)
    editing.value = null
    thread.value = await api.publicComments(item.id)
  } catch {
    threadError.value = t('portal.thread.failed')
  }
}

async function removeComment(comment: PublicComment) {
  const item = opened.value
  if (!item) return
  try {
    await api.deletePortalComment(item.id, comment.id)
    thread.value = await api.publicComments(item.id)
  } catch {
    threadError.value = t('portal.thread.failed')
  }
}

function beginEdit(comment: PublicComment) {
  editing.value = comment.id
  editBody.value = comment.body
}

const stateLabel = (state: MyPortalRequest['state']) =>
  state === 'pending'
    ? t('portal.requests.state.pending')
    : state === 'accepted'
      ? t('portal.requests.state.accepted')
      : state === 'rejected'
        ? t('portal.requests.state.rejected')
        : t('portal.requests.state.merged')

async function loadRequests() {
  if (!session.value.visitor) {
    myRequests.value = []
    return
  }
  try {
    myRequests.value = await api.myPortalRequests()
  } catch {
    // The list of one's own requests is a convenience: the portal reads without it.
    myRequests.value = []
  }
}

// The anti-spam challenge, only when the portal has a site key.
const challengeBox = ref<HTMLElement | null>(null)
const captchaToken = ref('')
const challengeFailed = ref(false)
let challenge: TurnstileApi | undefined
let widgetId: string | undefined
const needsChallenge = computed(() => Boolean(session.value.turnstileSiteKey))

async function showChallenge() {
  const siteKey = session.value.turnstileSiteKey
  await nextTick()
  if (!siteKey || !formOpen.value || !challengeBox.value || widgetId !== undefined) return
  try {
    challenge = await loadTurnstile()
    widgetId = challenge.render(challengeBox.value, {
      sitekey: siteKey,
      callback: (token) => (captchaToken.value = token),
      'expired-callback': () => (captchaToken.value = ''),
      'error-callback': () => (challengeFailed.value = true),
    })
  } catch {
    challengeFailed.value = true
  }
}

function resetChallenge() {
  captchaToken.value = ''
  if (challenge && widgetId !== undefined) challenge.reset(widgetId)
}

watch(formOpen, (open) => {
  if (open) void showChallenge()
  else {
    if (challenge && widgetId !== undefined) challenge.remove(widgetId)
    widgetId = undefined
    captchaToken.value = ''
  }
})

async function sendRequest() {
  if (!selectedList.value || !form.title.trim() || sending.value) return
  if (needsChallenge.value && !captchaToken.value) return
  sending.value = true
  requestError.value = ''
  requestNotice.value = ''
  try {
    await api.submitPortalRequest(selectedList.value, {
      ...form,
      ...(needsChallenge.value ? { captchaToken: captchaToken.value } : {}),
    })
    form.title = form.description = form.contact = form.website = ''
    formOpen.value = false
    requestNotice.value = t('portal.requests.sent')
    await loadRequests()
  } catch {
    requestError.value = t('portal.requests.failed')
    // An answer of the challenge is single-use.
    resetChallenge()
  } finally {
    sending.value = false
  }
}

const signInLink = computed(
  () => `/api/public/v1/auth/github/login?returnTo=${encodeURIComponent(window.location.pathname)}`,
)

async function signOut() {
  try {
    await api.portalSignOut()
  } finally {
    session.value = { ...session.value, visitor: null }
    myRequests.value = []
  }
}

function readSignInResult() {
  const params = new URLSearchParams(window.location.search)
  const result = params.get('signin')
  if (!result) return
  signInResult.value =
    result === 'blocked'
      ? t('portal.signin.blocked')
      : result === 'cancelled'
        ? t('portal.signin.cancelled')
        : t('portal.signin.failed')
  params.delete('signin')
  const rest = params.toString()
  window.history.replaceState(null, '', window.location.pathname + (rest ? `?${rest}` : ''))
}

onMounted(async () => {
  readSignInResult()
  // The sign-in is optional: the portal reads without it.
  api
    .portalSession()
    .then((value) => {
      session.value = value
      return loadRequests()
    })
    .catch(() => undefined)
  try {
    lists.value = await api.publicLists()
    // A list or status that is no longer published is ignored.
    const remembered = readPortalFilter(window.location.search)
    const match = lists.value.find((value) => value.id === remembered.list)
    const list = match ?? lists.value[0]
    if (list)
      await chooseList(list.id, match ? remembered.status : '', match ? remembered.view : '')
  } catch {
    error.value = t('portal.loadFailed')
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <main class="grid w-full gap-5 p-4 sm:px-6 sm:py-8 lg:px-10" data-testid="portal">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <PageHeader display :title="t('portal.title')" :description="current?.description" />
      <p v-if="rulesUrl" class="ds-body-sm" data-testid="portal-rules">
        <a :href="rulesUrl" class="underline" target="_blank" rel="noopener noreferrer">
          {{ t('portal.rules') }}
        </a>
      </p>
      <div
        v-if="session.visitor"
        class="ds-body-sm flex items-center gap-2"
        data-testid="portal-visitor"
      >
        <img
          :src="session.visitor.avatarUrl"
          alt=""
          class="size-6 rounded-full"
          referrerpolicy="no-referrer"
        />
        <span>{{ t('portal.signedInAs', { login: session.visitor.login }) }}</span>
        <button type="button" class="underline" @click="signOut">{{ t('portal.signOut') }}</button>
      </div>
      <a
        v-else-if="session.signInAvailable"
        :href="signInLink"
        class="ds-body-sm rounded-md border px-3 py-1.5 transition-colors hover:bg-bg-hover"
        data-testid="portal-sign-in"
      >
        {{ t('portal.signIn') }}
      </a>
    </div>
    <InlineAlert v-if="signInResult" variant="error">{{ signInResult }}</InlineAlert>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
    <EmptyState
      v-else-if="!loading && !lists.length"
      kind="empty"
      :title="t('portal.noLists')"
      description=""
    />
    <template v-else-if="lists.length">
      <nav
        class="flex flex-wrap gap-1 border-b"
        :aria-label="t('portal.lists')"
        data-testid="portal-lists"
      >
        <button
          v-for="list in lists"
          :key="list.id"
          type="button"
          class="ds-body-sm-strong -mb-px border-b-2 px-3 py-2 transition-colors focus-visible:outline-none focus-visible:shadow-focus"
          :class="
            list.id === selectedList
              ? 'border-line-brand text-foreground'
              : 'border-transparent text-fg-secondary hover:text-foreground'
          "
          :aria-pressed="list.id === selectedList"
          @click="chooseList(list.id)"
        >
          {{ list.name }}
        </button>
      </nav>
      <nav
        v-if="current?.views.length"
        class="flex flex-wrap gap-1.5"
        :aria-label="t('portal.views')"
        data-testid="portal-views"
      >
        <FilterChip :pressed="!currentView" data-testid="portal-view-list" @click="chooseView('')">
          {{ t('portal.view.list') }}
        </FilterChip>
        <FilterChip
          v-for="view in current.views"
          :key="view.id"
          :pressed="view.id === selectedView"
          :data-testid="`portal-view-${view.id}`"
          @click="chooseView(view.id)"
        >
          {{ view.name }}
        </FilterChip>
      </nav>
      <div
        v-if="current"
        class="flex flex-wrap gap-1.5"
        role="group"
        :aria-label="t('portal.field.status')"
      >
        <FilterChip
          v-if="hasActiveFilter"
          :pressed="selectedStatus === ACTIVE"
          data-testid="portal-active"
          @click="chooseStatus(ACTIVE)"
        >
          {{ t('portal.activeStatuses') }}
        </FilterChip>
        <FilterChip :pressed="selectedStatus === ''" @click="chooseStatus('')">
          {{ t('portal.allStatuses') }}
        </FilterChip>
        <FilterChip
          v-for="status in current.statuses"
          :key="status.id"
          :pressed="selectedStatus === status.id"
          @click="chooseStatus(status.id)"
        >
          {{ status.name }}
        </FilterChip>
      </div>

      <div
        v-if="current?.acceptsRequests && !opened"
        class="flex flex-wrap gap-1.5"
        role="group"
        :aria-label="t('portal.sort.label')"
        data-testid="portal-sort"
      >
        <FilterChip :pressed="!sortByVotes" @click="chooseSort(false)">
          {{ t('portal.sort.recent') }}
        </FilterChip>
        <FilterChip :pressed="sortByVotes" @click="chooseSort(true)">
          {{ t('portal.sort.votes') }}
        </FilterChip>
      </div>

      <section
        v-if="current?.acceptsRequests && !opened"
        class="grid max-w-3xl gap-3 rounded-lg border p-4"
        data-testid="portal-requests"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="ds-title-sm">{{ t('portal.requests.title') }}</h2>
          <button
            v-if="session.visitor && !formOpen"
            type="button"
            class="ds-body-sm rounded-md border px-3 py-1.5 transition-colors hover:bg-bg-hover"
            data-testid="portal-request-open"
            @click="formOpen = true"
          >
            {{ t('portal.requests.new') }}
          </button>
          <a
            v-else-if="!session.visitor && session.signInAvailable"
            :href="signInLink"
            class="ds-body-sm underline"
          >
            {{ t('portal.requests.signIn') }}
          </a>
        </div>
        <InlineAlert v-if="requestNotice" variant="info">{{ requestNotice }}</InlineAlert>
        <InlineAlert v-if="requestError" variant="error">{{ requestError }}</InlineAlert>
        <form
          v-if="formOpen"
          class="relative grid gap-3"
          data-testid="portal-request-form"
          @submit.prevent="sendRequest"
        >
          <label class="ds-body-sm grid gap-1">
            {{ t('portal.requests.titleLabel') }}
            <input
              v-model="form.title"
              class="input"
              maxlength="200"
              required
              data-testid="portal-request-title"
            />
          </label>
          <label class="ds-body-sm grid gap-1">
            {{ t('portal.requests.descriptionLabel') }}
            <textarea v-model="form.description" class="input" rows="4" maxlength="5000" />
          </label>
          <label class="ds-body-sm grid gap-1">
            {{ t('portal.requests.contactLabel') }}
            <input v-model="form.contact" type="email" class="input" maxlength="254" />
          </label>
          <input
            v-model="form.website"
            name="website"
            tabindex="-1"
            autocomplete="off"
            aria-hidden="true"
            class="absolute -left-[9999px] size-px opacity-0"
            data-testid="portal-request-website"
          />
          <div v-if="needsChallenge" class="grid gap-1" data-testid="portal-request-challenge">
            <span class="ds-caption text-fg-secondary">{{ t('portal.requests.challenge') }}</span>
            <div ref="challengeBox" />
            <InlineAlert v-if="challengeFailed" variant="warning">
              {{ t('portal.requests.challengeFailed') }}
            </InlineAlert>
          </div>
          <div class="flex gap-2">
            <button
              type="submit"
              class="ds-body-sm rounded-md border px-3 py-1.5 transition-colors hover:bg-bg-hover disabled:opacity-50"
              :disabled="sending || !form.title.trim() || (needsChallenge && !captchaToken)"
              data-testid="portal-request-send"
            >
              {{ t('portal.requests.send') }}
            </button>
            <button
              type="button"
              class="ds-body-sm px-3 py-1.5 underline"
              @click="formOpen = false"
            >
              {{ t('portal.requests.cancel') }}
            </button>
          </div>
        </form>
        <ul
          v-if="myRequests.length"
          class="divide-y rounded-lg border"
          data-testid="portal-my-requests"
        >
          <li v-for="request in myRequests" :key="request.id" class="grid gap-0.5 p-3">
            <span class="ds-body-sm-strong">{{ request.title }}</span>
            <span class="ds-caption text-fg-secondary">
              {{ stateLabel(request.state) }}
              <template v-if="request.state === 'accepted' && request.status">
                · {{ request.status }}
                <span v-if="request.publicId" class="font-mono">{{ request.publicId }}</span>
              </template>
            </span>
            <span v-if="request.reason" class="ds-caption text-fg-secondary">
              {{ t('portal.requests.reason', { reason: request.reason }) }}
            </span>
          </li>
        </ul>
      </section>

      <article
        v-if="opened"
        class="grid max-w-4xl gap-4 rounded-lg border p-5"
        data-testid="portal-item"
      >
        <button
          type="button"
          class="ds-body-sm flex items-center gap-1 justify-self-start text-fg-secondary hover:text-foreground"
          @click="opened = null"
        >
          <ArrowLeft class="size-3.5" aria-hidden="true" />{{ t('portal.back') }}
        </button>
        <div class="flex items-center gap-2">
          <span class="ds-caption font-mono text-fg-tertiary">{{ opened.publicId }}</span>
          <h2 class="ds-title-md">{{ opened.title }}</h2>
        </div>
        <dl class="ds-body-sm grid grid-cols-[8rem_1fr] items-center gap-x-4 gap-y-2">
          <dt class="text-fg-secondary">{{ t('portal.field.status') }}</dt>
          <dd>
            <StatusPill
              :label="opened.status.name"
              :kind="kindOf(opened.status.name)"
              :tone="toneOf(opened.status.color)"
              variant="dot"
            />
          </dd>
          <dt class="text-fg-secondary">{{ t('portal.field.type') }}</dt>
          <dd>{{ opened.type }}</dd>
          <template v-for="field in opened.fields" :key="field.id">
            <dt class="text-fg-secondary">{{ field.name }}</dt>
            <dd>{{ field.value }}</dd>
          </template>
        </dl>
        <p v-if="opened.description" class="ds-body whitespace-pre-wrap text-fg-secondary">
          {{ opened.description }}
        </p>
        <div class="flex flex-wrap items-center gap-3" data-testid="portal-engagement">
          <button
            v-if="current?.acceptsRequests && session.visitor"
            type="button"
            class="ds-body-sm rounded-md border px-3 py-1.5 transition-colors hover:bg-bg-hover disabled:opacity-50"
            :aria-pressed="opened.voted"
            :disabled="voting"
            data-testid="portal-vote"
            @click="toggleVote(opened)"
          >
            {{ opened.voted ? t('portal.votes.voted') : t('portal.votes.vote') }}
          </button>
          <a
            v-else-if="current?.acceptsRequests && session.signInAvailable"
            :href="signInLink"
            class="ds-body-sm underline"
          >
            {{ t('portal.votes.signIn') }}
          </a>
          <span v-if="current?.acceptsRequests" class="ds-body-sm text-fg-secondary">
            {{ t('portal.votes.count', { count: opened.votes }) }}
          </span>
          <div
            class="flex flex-wrap gap-1"
            role="group"
            :aria-label="t('portal.reactions.label')"
            data-testid="portal-reactions-item"
          >
            <button
              v-for="emoji in allowedReactions"
              :key="emoji"
              type="button"
              class="ds-caption rounded-full border px-2 py-0.5 transition-colors hover:bg-bg-hover disabled:opacity-60"
              :aria-pressed="reactionOf(opened.id, emoji)?.mine ?? false"
              :aria-label="t('portal.reactions.react', { emoji })"
              :disabled="!session.visitor"
              @click="react(opened, opened.id, emoji)"
            >
              {{ emoji }} {{ reactionOf(opened.id, emoji)?.count ?? 0 }}
            </button>
          </div>
        </div>
        <section class="grid gap-3 border-t pt-4" data-testid="portal-thread">
          <h3 class="ds-title-sm">{{ t('portal.thread.title') }}</h3>
          <InlineAlert v-if="threadError" variant="error">{{ threadError }}</InlineAlert>
          <ul v-if="topComments.length" class="grid gap-3">
            <li v-for="comment in topComments" :key="comment.id" class="grid gap-2">
              <template v-for="entry in [comment, ...repliesOf(comment.id)]" :key="entry.id">
                <div
                  class="grid gap-1 rounded-md border p-3"
                  :class="entry.id === comment.id ? '' : 'ml-6'"
                  :data-testid="`portal-comment-${entry.id}`"
                >
                  <p class="ds-caption flex items-center gap-2 text-fg-secondary">
                    <img
                      v-if="entry.avatarUrl"
                      :src="entry.avatarUrl"
                      alt=""
                      class="size-5 rounded-full"
                    />
                    <span class="ds-body-sm-strong text-foreground">
                      {{ entry.team ? t('portal.thread.team') : entry.login }}
                    </span>
                    <span v-if="entry.edited">· {{ t('portal.thread.edited') }}</span>
                  </p>
                  <template v-if="editing === entry.id">
                    <textarea v-model="editBody" class="input" rows="3" maxlength="2000" />
                    <div class="flex gap-2">
                      <button
                        type="button"
                        class="ds-body-sm underline"
                        data-testid="portal-comment-save"
                        @click="saveEdit(entry)"
                      >
                        {{ t('portal.thread.save') }}
                      </button>
                      <button type="button" class="ds-body-sm underline" @click="editing = null">
                        {{ t('portal.thread.cancel') }}
                      </button>
                    </div>
                  </template>
                  <p v-else class="ds-body whitespace-pre-wrap">{{ entry.body }}</p>
                  <div
                    v-if="editing !== entry.id"
                    class="flex flex-wrap gap-1"
                    role="group"
                    :aria-label="t('portal.reactions.label')"
                  >
                    <button
                      v-for="emoji in allowedReactions"
                      :key="emoji"
                      type="button"
                      class="ds-caption rounded-full border px-2 py-0.5 transition-colors hover:bg-bg-hover disabled:opacity-60"
                      :aria-pressed="reactionOf(entry.id, emoji)?.mine ?? false"
                      :aria-label="t('portal.reactions.react', { emoji })"
                      :disabled="!session.visitor"
                      :data-testid="`portal-react-${entry.id}-${emoji}`"
                      @click="react(opened, entry.id, emoji)"
                    >
                      {{ emoji }} {{ reactionOf(entry.id, emoji)?.count ?? 0 }}
                    </button>
                  </div>
                  <div v-if="editing !== entry.id" class="flex gap-3">
                    <button
                      v-if="session.visitor && current?.acceptsComments && entry.id === comment.id"
                      type="button"
                      class="ds-caption underline"
                      @click="replyTo = entry"
                    >
                      {{ t('portal.thread.reply') }}
                    </button>
                    <template v-if="canChange(entry)">
                      <button type="button" class="ds-caption underline" @click="beginEdit(entry)">
                        {{ t('portal.thread.edit') }}
                      </button>
                      <button
                        type="button"
                        class="ds-caption underline"
                        data-testid="portal-comment-delete"
                        @click="removeComment(entry)"
                      >
                        {{ t('portal.thread.delete') }}
                      </button>
                    </template>
                  </div>
                </div>
              </template>
            </li>
          </ul>
          <p v-else-if="!threadError" class="ds-body-sm text-fg-secondary">
            {{ t('portal.thread.empty') }}
          </p>
          <form
            v-if="current?.acceptsComments && session.visitor"
            class="grid gap-2"
            data-testid="portal-comment-form"
            @submit.prevent="sendComment"
          >
            <p v-if="replyTo" class="ds-caption text-fg-secondary">
              {{ t('portal.thread.replyTo', { login: replyTo.login ?? t('portal.thread.team') }) }}
              <button type="button" class="underline" @click="replyTo = null">
                {{ t('portal.thread.cancel') }}
              </button>
            </p>
            <label class="ds-body-sm grid gap-1">
              {{ t('portal.thread.bodyLabel') }}
              <textarea
                v-model="commentBody"
                class="input"
                rows="3"
                maxlength="2000"
                data-testid="portal-comment-body"
              />
            </label>
            <button
              type="submit"
              class="ds-body-sm justify-self-start rounded-md border px-3 py-1.5 transition-colors hover:bg-bg-hover disabled:opacity-50"
              :disabled="posting || !commentBody.trim()"
              data-testid="portal-comment-send"
            >
              {{ t('portal.thread.send') }}
            </button>
          </form>
          <a
            v-else-if="current?.acceptsComments && session.signInAvailable"
            :href="signInLink"
            class="ds-body-sm underline"
          >
            {{ t('portal.thread.signIn') }}
          </a>
        </section>
      </article>
      <PortalBoard
        v-else-if="items.length && current && layout === 'board'"
        :list="current"
        :items="items"
        :view="currentView"
        @open="openItem"
      />
      <PortalTable
        v-else-if="items.length && current && layout === 'table'"
        :list="current"
        :items="items"
        :view="currentView"
        @open="openItem"
      />
      <ul v-else-if="items.length" class="overflow-hidden rounded-lg border">
        <ListRow v-for="item in items" :key="item.id" @click="openItem(item)">
          <template #leading>
            <StatusIcon
              :kind="kindOf(item.status.name)"
              :tone="toneOf(item.status.color)"
              :label="item.status.name"
            />
          </template>
          {{ item.title }}
          <template #trailing>
            <span
              v-if="current?.acceptsRequests"
              class="ds-caption text-fg-secondary"
              :data-testid="`portal-votes-${item.id}`"
            >
              {{ t('portal.votes.count', { count: item.votes }) }}
            </span>
            <span class="ds-caption font-mono text-fg-tertiary">{{ item.publicId }}</span>
            <span class="ds-caption hidden sm:inline">{{ item.status.name }}</span>
          </template>
        </ListRow>
      </ul>
      <EmptyState v-else kind="empty" :title="t('portal.noItems')" description="" />
      <div
        v-if="!opened && nextCursor"
        class="flex items-center justify-between gap-3"
        data-testid="portal-paging"
      >
        <span class="ds-caption text-fg-secondary">
          {{ t('portal.count', { shown: items.length, total }) }}
        </span>
        <button
          type="button"
          class="ds-body-sm rounded-md border px-3 py-1.5 transition-colors hover:bg-bg-hover disabled:opacity-50"
          :disabled="loadingMore"
          @click="loadMore"
        >
          {{ t('portal.loadMore') }}
        </button>
      </div>
    </template>
  </main>
</template>
