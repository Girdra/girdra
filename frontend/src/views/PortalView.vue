<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ArrowLeft } from '@/components/icons'
import FilterChip from '@/components/ds/FilterChip.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import ListRow from '@/components/ds/ListRow.vue'
import PageHeader from '@/components/ds/PageHeader.vue'
import StatusIcon from '@/components/ds/StatusIcon.vue'
import StatusPill from '@/components/ds/StatusPill.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import { statusKind } from '@/lib/statusKind'
import { toneOf } from '@/lib/tones'
import { api } from '@/lib/api'
import { readPortalFilter, writePortalFilter } from '@/lib/portalFilter'
import { t } from '@/i18n'
import type { PortalSession, PublicItem, PublicList } from '@/types/api'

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
const opened = ref<PublicItem | null>(null)
const loading = ref(true)
const error = ref('')
const session = ref<PortalSession>({ signInAvailable: false, visitor: null })
const signInResult = ref('')

const current = computed(() => lists.value.find((list) => list.id === selectedList.value))
const kindOf = (name: string) => statusKind(current.value?.statuses ?? [], name)

async function loadItems() {
  opened.value = null
  nextCursor.value = ''
  total.value = 0
  if (!selectedList.value) {
    items.value = []
    return
  }
  try {
    const page = await api.publicItems(selectedList.value, selectedStatus.value)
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
    const page = await api.publicItems(selectedList.value, selectedStatus.value, nextCursor.value)
    items.value = [...items.value, ...page.items]
    total.value = page.total
    nextCursor.value = page.nextCursor ?? ''
  } catch {
    error.value = t('portal.loadFailed')
  } finally {
    loadingMore.value = false
  }
}

async function chooseList(id: string, status = '') {
  selectedList.value = id
  selectedStatus.value = current.value?.statuses.some((s) => s.id === status) ? status : ''
  writePortalFilter({ list: selectedList.value, status: selectedStatus.value })
  await loadItems()
}

async function chooseStatus(id: string) {
  selectedStatus.value = id
  writePortalFilter({ list: selectedList.value, status: id })
  await loadItems()
}

const signInLink = computed(
  () => `/api/public/v1/auth/github/login?returnTo=${encodeURIComponent(window.location.pathname)}`,
)

async function signOut() {
  try {
    await api.portalSignOut()
  } finally {
    session.value = { ...session.value, visitor: null }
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
    .then((value) => (session.value = value))
    .catch(() => undefined)
  try {
    lists.value = await api.publicLists()
    // A list or status that is no longer published is ignored.
    const remembered = readPortalFilter(window.location.search)
    const match = lists.value.find((value) => value.id === remembered.list)
    const list = match ?? lists.value[0]
    if (list) await chooseList(list.id, match ? remembered.status : '')
  } catch {
    error.value = t('portal.loadFailed')
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <main class="mx-auto grid w-full max-w-4xl gap-5 p-4 sm:p-8" data-testid="portal">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <PageHeader display :title="t('portal.title')" :description="current?.description" />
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
      <div
        v-if="current"
        class="flex flex-wrap gap-1.5"
        role="group"
        :aria-label="t('portal.field.status')"
      >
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

      <article v-if="opened" class="grid gap-4 rounded-lg border p-5" data-testid="portal-item">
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
      </article>
      <ul v-else-if="items.length" class="overflow-hidden rounded-lg border">
        <ListRow v-for="item in items" :key="item.id" @click="opened = item">
          <template #leading>
            <StatusIcon
              :kind="kindOf(item.status.name)"
              :tone="toneOf(item.status.color)"
              :label="item.status.name"
            />
          </template>
          {{ item.title }}
          <template #trailing>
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
