<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ApiError, syncOfflineOperations } from '@/lib/api'
import {
  discardConflict,
  OfflineVaultKeyUnavailableError,
  OfflineVaultLockedError,
  offlineQueueSummary,
  recoverLockedOfflineVault,
} from '@/pwa/offlineStore'
import { t } from '@/i18n'

const online = ref(typeof navigator === 'undefined' || navigator.onLine)
const pending = ref(0)
const conflicts = ref(0)
const conflictIds = ref<string[]>([])
const vaultLocked = ref(false)
const vaultKeyUnavailable = ref(false)
const confirmVaultRecovery = ref(false)
const recoveringVault = ref(false)
const syncing = ref(false)
const visible = computed(
  () =>
    !online.value ||
    pending.value > 0 ||
    conflicts.value > 0 ||
    vaultLocked.value ||
    vaultKeyUnavailable.value,
)

async function refresh() {
  try {
    const summary = await offlineQueueSummary()
    vaultLocked.value = false
    vaultKeyUnavailable.value = false
    pending.value = summary.pending
    conflicts.value = summary.conflicts
    conflictIds.value = summary.conflictIds
  } catch (cause) {
    vaultLocked.value = cause instanceof OfflineVaultLockedError
    vaultKeyUnavailable.value = cause instanceof OfflineVaultKeyUnavailableError
    pending.value = 0
    conflicts.value = 0
    conflictIds.value = []
  }
}

async function synchronize() {
  if (!online.value || syncing.value) return
  syncing.value = true
  try {
    await syncOfflineOperations()
  } catch (cause) {
    if (
      !(cause instanceof ApiError) &&
      !(cause instanceof OfflineVaultLockedError) &&
      !(cause instanceof OfflineVaultKeyUnavailableError)
    )
      console.error(t('offline.syncFailed'), cause)
  } finally {
    syncing.value = false
    await refresh()
  }
}

function onOnline() {
  online.value = true
  void synchronize()
}
function onOffline() {
  online.value = false
}
function onChanged() {
  void refresh()
  if (online.value) void synchronize()
}

async function discardConflicts() {
  for (const id of conflictIds.value) await discardConflict(id)
  await refresh()
}

async function recoverVault() {
  if (!online.value || !confirmVaultRecovery.value || recoveringVault.value) return
  recoveringVault.value = true
  try {
    await recoverLockedOfflineVault()
    vaultLocked.value = false
    confirmVaultRecovery.value = false
    window.dispatchEvent(new Event('girdra-offline-vault-recovered'))
    await refresh()
  } catch (cause) {
    console.error(t('offline.rebuildFailed'), cause)
  } finally {
    recoveringVault.value = false
  }
}

onMounted(() => {
  window.addEventListener('online', onOnline)
  window.addEventListener('offline', onOffline)
  window.addEventListener('girdra-offline-changed', onChanged)
  void refresh()
  void synchronize()
})
onBeforeUnmount(() => {
  window.removeEventListener('online', onOnline)
  window.removeEventListener('offline', onOffline)
  window.removeEventListener('girdra-offline-changed', onChanged)
})
</script>

<template>
  <section
    v-if="visible"
    class="flex flex-wrap items-center gap-3 rounded-md border border-border-default bg-bg-subtle px-3 py-2 text-sm"
    aria-live="polite"
    :aria-label="t('offline.title')"
  >
    <span v-if="vaultLocked" class="font-medium text-fg-danger">
      {{ t('offline.locked') }}
    </span>
    <span v-if="vaultKeyUnavailable" class="text-fg-secondary">
      {{ t('offline.unavailable') }}
    </span>
    <span v-if="vaultLocked && !online" class="text-fg-secondary">
      {{ t('offline.recoveryHint') }}
    </span>
    <button
      v-if="vaultLocked && online && !confirmVaultRecovery"
      type="button"
      class="rounded border border-border-default px-2 py-1 font-medium hover:bg-bg-hover"
      @click="confirmVaultRecovery = true"
    >
      {{ t('offline.recover') }}
    </button>
    <div
      v-if="vaultLocked && confirmVaultRecovery"
      class="flex basis-full flex-wrap items-center gap-3 rounded-md border border-border-danger bg-bg-danger-subtle p-3"
      role="alert"
    >
      <p>
        {{ t('offline.recoverWarning') }}
      </p>
      <button
        type="button"
        class="rounded border border-border-default px-2 py-1 font-medium hover:bg-bg-hover"
        @click="confirmVaultRecovery = false"
      >
        {{ t('common.cancel') }}
      </button>
      <button
        type="button"
        class="rounded bg-bg-danger px-2 py-1 font-medium text-destructive-foreground disabled:opacity-50"
        :disabled="recoveringVault"
        @click="recoverVault"
      >
        {{ recoveringVault ? t('offline.recovering') : t('offline.discardAndRebuild') }}
      </button>
    </div>
    <span v-if="!online" class="font-medium">{{ t('offline.offline') }}</span>
    <span v-else-if="syncing" class="font-medium">{{ t('common.syncing') }}</span>
    <span v-else-if="conflicts" class="font-medium text-fg-danger">
      {{ t('offline.conflicts', { count: conflicts }) }}
    </span>
    <span v-else-if="pending" class="font-medium">
      {{ t('offline.pending', { count: pending }) }}
    </span>
    <span v-if="!online && pending" class="text-fg-secondary">
      {{ t('offline.pendingSync', { count: pending }) }}
    </span>
    <span v-if="conflicts" class="text-fg-secondary">
      {{ t('offline.conflictsHint') }}
    </span>
    <button
      v-if="conflicts"
      type="button"
      class="rounded border border-border-default px-2 py-1 font-medium hover:bg-bg-hover"
      @click="discardConflicts"
    >
      {{ t('offline.discardConflicts') }}
    </button>
  </section>
</template>
