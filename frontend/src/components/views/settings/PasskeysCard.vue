<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ApiError, api, type AccountPasskey } from '@/lib/api'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Input from '@/components/ui/Input.vue'
import { dateTime } from '@/lib/utils'
import { browserCreationOptions, serializeRegistrationCredential } from '@/lib/passkeys'
import { t } from '@/i18n'

const credentials = ref<AccountPasskey[]>([])
const loading = ref(true)
const loadError = ref('')
const error = ref('')
const displayName = ref('')
const drafts = ref<Record<string, string>>({})
const busy = ref('')
const supported = computed(
  () =>
    typeof navigator !== 'undefined' &&
    typeof PublicKeyCredential !== 'undefined' &&
    typeof navigator.credentials?.create === 'function',
)

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const result = await api.listAccountPasskeys()
    credentials.value = result.credentials
    drafts.value = Object.fromEntries(
      result.credentials.map((credential) => [credential.id, credential.displayName]),
    )
  } catch {
    loadError.value = t('passkeys.loadFailed')
  } finally {
    loading.value = false
  }
}

function mutationError(cause: unknown, fallback: string): string {
  if (cause instanceof ApiError && (cause.status === 401 || cause.status === 403)) {
    return t('passkeys.reauthenticate')
  }
  return fallback
}

async function addPasskey() {
  const name = displayName.value.trim()
  if (!name || !supported.value) return
  busy.value = 'add'
  error.value = ''
  try {
    const options = await api.getPasskeyRegistrationOptions()
    const credential = await navigator.credentials.create({
      publicKey: browserCreationOptions(options),
    })
    if (
      !credential ||
      credential.type !== 'public-key' ||
      !('rawId' in credential) ||
      !('response' in credential)
    ) {
      throw new Error(t('passkeys.interrupted'))
    }
    await api.verifyPasskeyRegistration({
      challengeId: options.challengeId,
      credential: serializeRegistrationCredential(credential as PublicKeyCredential),
      displayName: name,
    })
    displayName.value = ''
    await load()
  } catch (cause) {
    error.value = mutationError(cause, t('passkeys.addFailed'))
  } finally {
    busy.value = ''
  }
}

async function renamePasskey(credential: AccountPasskey) {
  const name = drafts.value[credential.id]?.trim()
  if (!name || name === credential.displayName) return
  busy.value = `rename:${credential.id}`
  error.value = ''
  try {
    await api.renameAccountPasskey(credential.id, name)
    await load()
  } catch (cause) {
    error.value = mutationError(cause, t('passkeys.renameFailed'))
  } finally {
    busy.value = ''
  }
}

async function removePasskey(credential: AccountPasskey) {
  if (!window.confirm(t('passkeys.deleteConfirm', { name: credential.displayName }))) return
  busy.value = `delete:${credential.id}`
  error.value = ''
  try {
    await api.deleteAccountPasskey(credential.id)
    await load()
  } catch (cause) {
    error.value = mutationError(cause, t('passkeys.deleteFailed'))
  } finally {
    busy.value = ''
  }
}

onMounted(() => void load())
</script>

<template>
  <Card class="grid min-w-0 gap-4 p-4 sm:p-6">
    <div>
      <h2 class="font-semibold">{{ t('passkeys.title') }}</h2>
      <p class="text-sm text-muted-foreground">
        {{ t('passkeys.hint') }}
      </p>
    </div>

    <p v-if="!supported" class="rounded-lg bg-subtle p-3 text-sm" role="status">
      {{ t('passkeys.unsupported') }}
    </p>

    <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end">
      <label class="grid min-w-0 gap-1 text-sm font-medium" for="new-passkey-name">
        {{ t('passkeys.name') }}
        <Input
          id="new-passkey-name"
          v-model="displayName"
          autocomplete="off"
          :placeholder="t('passkeys.namePlaceholder')"
          :disabled="!supported || busy !== ''"
          maxlength="80"
        />
      </label>
      <Button
        type="button"
        class="w-full sm:w-auto"
        :disabled="!supported || !displayName.trim() || busy !== ''"
        @click="addPasskey"
      >
        {{ busy === 'add' ? t('common.addingNow') : t('passkeys.add') }}
      </Button>
    </div>

    <p v-if="loading" role="status" aria-live="polite" class="text-sm text-muted-foreground">
      {{ t('passkeys.loading') }}
    </p>
    <div v-else-if="loadError" class="grid justify-items-start gap-2" role="alert">
      <p class="text-sm text-destructive">{{ loadError }}</p>
      <Button type="button" variant="outline" @click="load">{{ t('common.retry') }}</Button>
    </div>
    <p v-else-if="credentials.length === 0" class="text-sm text-muted-foreground">
      {{ t('passkeys.empty') }}
    </p>
    <ul v-else class="grid min-w-0 gap-3" :aria-label="t('passkeys.list')">
      <li
        v-for="credential in credentials"
        :key="credential.id"
        class="grid min-w-0 gap-3 border-t pt-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center"
      >
        <div class="grid min-w-0 gap-1">
          <label class="grid min-w-0 gap-1 text-sm font-medium" :for="`passkey-${credential.id}`">
            {{ t('common.name') }}
            <Input
              :id="`passkey-${credential.id}`"
              v-model="drafts[credential.id]"
              autocomplete="off"
              maxlength="80"
              :disabled="busy !== ''"
            />
          </label>
          <p class="text-sm text-muted-foreground">
            {{ t('passkeys.addedOn', { date: dateTime(credential.createdAt) }) }}
            <span v-if="credential.lastUsedAt">
              {{ t('passkeys.lastUsed', { date: dateTime(credential.lastUsedAt) }) }}
            </span>
            <span v-else>{{ t('passkeys.neverUsed') }}</span>
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="outline"
            :disabled="
              busy !== '' ||
              !drafts[credential.id]?.trim() ||
              drafts[credential.id]?.trim() === credential.displayName
            "
            @click="renamePasskey(credential)"
          >
            {{ busy === `rename:${credential.id}` ? t('common.saving') : t('common.rename') }}
          </Button>
          <Button
            type="button"
            variant="outline"
            class="text-destructive"
            :disabled="busy !== ''"
            @click="removePasskey(credential)"
          >
            {{ busy === `delete:${credential.id}` ? t('common.deleting') : t('common.delete') }}
          </Button>
        </div>
      </li>
    </ul>

    <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
  </Card>
</template>
