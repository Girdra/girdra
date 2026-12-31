<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ApiError, api, type AccountPasskey } from '@/lib/api'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Input from '@/components/ui/Input.vue'
import { dateTime } from '@/lib/utils'
import { browserCreationOptions, serializeRegistrationCredential } from '@/lib/passkeys'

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
    loadError.value = 'Impossible de charger les clés d’accès.'
  } finally {
    loading.value = false
  }
}

function mutationError(cause: unknown, fallback: string): string {
  if (cause instanceof ApiError && (cause.status === 401 || cause.status === 403)) {
    return 'Une nouvelle authentification est nécessaire pour gérer les clés d’accès. Reconnectez-vous, puis réessayez.'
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
      throw new Error('Création de clé interrompue.')
    }
    await api.verifyPasskeyRegistration({
      challengeId: options.challengeId,
      credential: serializeRegistrationCredential(credential as PublicKeyCredential),
      displayName: name,
    })
    displayName.value = ''
    await load()
  } catch (cause) {
    error.value = mutationError(cause, 'Impossible d’ajouter cette clé d’accès. Réessayez.')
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
    error.value = mutationError(cause, 'Impossible de renommer cette clé d’accès.')
  } finally {
    busy.value = ''
  }
}

async function removePasskey(credential: AccountPasskey) {
  if (!window.confirm(`Supprimer la clé d’accès « ${credential.displayName} » ?`)) return
  busy.value = `delete:${credential.id}`
  error.value = ''
  try {
    await api.deleteAccountPasskey(credential.id)
    await load()
  } catch (cause) {
    error.value = mutationError(cause, 'Impossible de supprimer cette clé d’accès.')
  } finally {
    busy.value = ''
  }
}

onMounted(() => void load())
</script>

<template>
  <Card class="grid min-w-0 gap-4 p-4 sm:p-6">
    <div>
      <h2 class="font-semibold">Clés d’accès</h2>
      <p class="text-sm text-muted-foreground">
        Gérez les clés d’accès enregistrées pour votre compte Girdra.
      </p>
    </div>

    <p v-if="!supported" class="rounded-lg bg-subtle p-3 text-sm" role="status">
      Ce navigateur ne permet pas la création de clés d’accès. Essayez avec un navigateur
      compatible.
    </p>

    <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end">
      <label class="grid min-w-0 gap-1 text-sm font-medium" for="new-passkey-name">
        Nom de la clé
        <Input
          id="new-passkey-name"
          v-model="displayName"
          autocomplete="off"
          placeholder="Par exemple, téléphone personnel"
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
        {{ busy === 'add' ? 'Ajout en cours…' : 'Ajouter une clé d’accès' }}
      </Button>
    </div>

    <p v-if="loading" role="status" aria-live="polite" class="text-sm text-muted-foreground">
      Chargement des clés d’accès…
    </p>
    <div v-else-if="loadError" class="grid justify-items-start gap-2" role="alert">
      <p class="text-sm text-destructive">{{ loadError }}</p>
      <Button type="button" variant="outline" @click="load">Réessayer</Button>
    </div>
    <p v-else-if="credentials.length === 0" class="text-sm text-muted-foreground">
      Aucune clé d’accès n’est enregistrée.
    </p>
    <ul v-else class="grid min-w-0 gap-3" aria-label="Clés d’accès enregistrées">
      <li
        v-for="credential in credentials"
        :key="credential.id"
        class="grid min-w-0 gap-3 border-t pt-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center"
      >
        <div class="grid min-w-0 gap-1">
          <label class="grid min-w-0 gap-1 text-sm font-medium" :for="`passkey-${credential.id}`">
            Nom
            <Input
              :id="`passkey-${credential.id}`"
              v-model="drafts[credential.id]"
              autocomplete="off"
              maxlength="80"
              :disabled="busy !== ''"
            />
          </label>
          <p class="text-sm text-muted-foreground">
            Ajoutée le {{ dateTime(credential.createdAt) }}
            <span v-if="credential.lastUsedAt">
              · utilisée pour la dernière fois le {{ dateTime(credential.lastUsedAt) }}
            </span>
            <span v-else>· jamais utilisée</span>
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
            {{ busy === `rename:${credential.id}` ? 'Enregistrement…' : 'Renommer' }}
          </Button>
          <Button
            type="button"
            variant="outline"
            class="text-destructive"
            :disabled="busy !== ''"
            @click="removePasskey(credential)"
          >
            {{ busy === `delete:${credential.id}` ? 'Suppression…' : 'Supprimer' }}
          </Button>
        </div>
      </li>
    </ul>

    <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
  </Card>
</template>
