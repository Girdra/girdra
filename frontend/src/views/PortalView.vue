<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import { api } from '@/lib/api'
import { t } from '@/i18n'
import type { PortalSession, PublicItem, PublicList } from '@/types/api'

/**
 * Read-only view of what the owner published. It needs no session and only
 * calls the public endpoints, which answer with the published projection.
 */
const lists = ref<PublicList[]>([])
const items = ref<PublicItem[]>([])
const selectedList = ref('')
const selectedStatus = ref('')
const opened = ref<PublicItem | null>(null)
const loading = ref(true)
const error = ref('')
const session = ref<PortalSession>({ signInAvailable: false, visitor: null })
const signInResult = ref('')

const current = computed(() => lists.value.find((list) => list.id === selectedList.value))

async function loadItems() {
  opened.value = null
  if (!selectedList.value) {
    items.value = []
    return
  }
  try {
    items.value = await api.publicItems(selectedList.value, selectedStatus.value)
    error.value = ''
  } catch {
    error.value = t('portal.loadFailed')
  }
}

async function chooseList(id: string) {
  selectedList.value = id
  selectedStatus.value = ''
  await loadItems()
}

async function chooseStatus(id: string) {
  selectedStatus.value = id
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
    if (lists.value[0]) await chooseList(lists.value[0].id)
  } catch {
    error.value = t('portal.loadFailed')
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <main class="mx-auto grid w-full max-w-5xl gap-6 p-4 sm:p-8" data-testid="portal">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-semibold">{{ t('portal.title') }}</h1>
      <div
        v-if="session.visitor"
        class="flex items-center gap-2 text-sm"
        data-testid="portal-visitor"
      >
        <img :src="session.visitor.avatarUrl" alt="" class="size-6 rounded-full" />
        <span>{{ t('portal.signedInAs', { login: session.visitor.login }) }}</span>
        <button type="button" class="underline" @click="signOut">{{ t('portal.signOut') }}</button>
      </div>
      <a
        v-else-if="session.signInAvailable"
        :href="signInLink"
        class="rounded-full border px-3 py-1 text-sm"
        data-testid="portal-sign-in"
      >
        {{ t('portal.signIn') }}
      </a>
    </header>
    <InlineAlert v-if="signInResult" variant="error">{{ signInResult }}</InlineAlert>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
    <p v-else-if="!loading && !lists.length" class="text-muted-foreground">
      {{ t('portal.noLists') }}
    </p>
    <template v-else-if="lists.length">
      <nav class="flex flex-wrap gap-2" :aria-label="t('portal.lists')">
        <button
          v-for="list in lists"
          :key="list.id"
          type="button"
          class="rounded-full border px-3 py-1 text-sm"
          :class="list.id === selectedList ? 'bg-primary text-primary-foreground' : ''"
          :aria-pressed="list.id === selectedList"
          @click="chooseList(list.id)"
        >
          {{ list.name }}
        </button>
      </nav>
      <p v-if="current?.description" class="text-sm text-muted-foreground">
        {{ current.description }}
      </p>
      <div
        v-if="current"
        class="flex flex-wrap gap-2"
        role="group"
        :aria-label="t('portal.field.status')"
      >
        <button
          type="button"
          class="rounded-full border px-3 py-1 text-xs"
          :aria-pressed="selectedStatus === ''"
          @click="chooseStatus('')"
        >
          {{ t('portal.allStatuses') }}
        </button>
        <button
          v-for="status in current.statuses"
          :key="status.id"
          type="button"
          class="rounded-full border px-3 py-1 text-xs"
          :aria-pressed="selectedStatus === status.id"
          @click="chooseStatus(status.id)"
        >
          {{ status.name }}
        </button>
      </div>

      <article v-if="opened" class="grid gap-3 rounded-xl border p-4" data-testid="portal-item">
        <button type="button" class="justify-self-start text-sm underline" @click="opened = null">
          {{ t('portal.back') }}
        </button>
        <h2 class="text-xl font-semibold">{{ opened.title }}</h2>
        <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
          <dt class="text-muted-foreground">{{ t('portal.field.status') }}</dt>
          <dd>{{ opened.status.name }}</dd>
          <dt class="text-muted-foreground">{{ t('portal.field.type') }}</dt>
          <dd>{{ opened.type }}</dd>
          <template v-for="field in opened.fields" :key="field.id">
            <dt class="text-muted-foreground">{{ field.name }}</dt>
            <dd>{{ field.value }}</dd>
          </template>
        </dl>
        <p v-if="opened.description" class="whitespace-pre-wrap text-sm">
          {{ opened.description }}
        </p>
      </article>
      <ul v-else-if="items.length" class="divide-y rounded-xl border">
        <li v-for="item in items" :key="item.id">
          <button
            type="button"
            class="flex w-full items-center justify-between gap-3 p-3 text-left"
            @click="opened = item"
          >
            <span>{{ item.title }}</span>
            <span class="text-xs text-muted-foreground">{{ item.status.name }}</span>
          </button>
        </li>
      </ul>
      <p v-else class="text-muted-foreground">{{ t('portal.noItems') }}</p>
    </template>
  </main>
</template>
