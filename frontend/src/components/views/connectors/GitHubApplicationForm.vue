<script setup lang="ts">
import { reactive, ref } from 'vue'

import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import Modal from '@/components/ui/Modal.vue'
import { Textarea } from '@/components/ui/textarea'
import { api, ApiError } from '@/lib/api'
import { GITHUB_CONNECTOR_PATH } from '@/lib/connectorCatalog'
import type { Connector } from '@/types/api'

/** Identifiants de l'App GitHub. Les secrets enregistrés ne sont jamais relus ni affichés. */
const props = defineProps<{ connector: Connector | null }>()
const emit = defineEmits<{ close: []; saved: [message: string] }>()

const saving = ref(false)
const creatingApp = ref(false)
const error = ref('')
const form = reactive({
  appId: props.connector?.config.appId ?? '',
  clientId: props.connector?.config.clientId ?? '',
  callbackUrl: props.connector?.config.callbackUrl ?? '',
})
const secrets = reactive({ clientSecret: '', privateKey: '', webhookSecret: '' })

async function save() {
  if (saving.value || !form.appId || !form.clientId || !form.callbackUrl) {
    error.value = 'Saisissez l’identifiant de l’application, le client et le callback.'
    return
  }
  if (!props.connector && (!secrets.clientSecret || !secrets.webhookSecret)) {
    error.value = 'Saisissez le secret client et le secret de webhook.'
    return
  }
  saving.value = true
  error.value = ''
  try {
    const config = {
      ...(props.connector?.config ?? {}),
      appId: form.appId,
      clientId: form.clientId,
      callbackUrl: form.callbackUrl,
    }
    const nextSecrets: Record<string, string> = {}
    if (secrets.clientSecret) nextSecrets.clientSecret = secrets.clientSecret
    if (secrets.privateKey) nextSecrets.privateKey = secrets.privateKey
    if (secrets.webhookSecret) nextSecrets.webhookSecret = secrets.webhookSecret

    if (props.connector) {
      await api.updateConnector(props.connector.id, {
        workspaceId: props.connector.workspaceId,
        type: 'github',
        provider: 'github',
        scope: props.connector.scope,
        config,
        ...(Object.keys(nextSecrets).length > 0 ? { secrets: nextSecrets } : {}),
        version: props.connector.version,
      })
      emit('saved', 'Connecteur GitHub mis à jour.')
    } else {
      await api.createConnector({
        type: 'github',
        provider: 'github',
        scope: 'user',
        config,
        secrets: nextSecrets,
      })
      emit('saved', 'Connecteur GitHub créé. Vous pouvez maintenant le connecter.')
    }
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      error.value = 'Le connecteur a été modifié ailleurs. Rechargez la page.'
    } else {
      error.value = cause instanceof Error ? cause.message : 'Enregistrement impossible.'
    }
  } finally {
    saving.value = false
  }
}

async function createGitHubApp() {
  if (creatingApp.value) return
  creatingApp.value = true
  error.value = ''
  try {
    const registration = await api.createGitHubAppManifest(GITHUB_CONNECTOR_PATH)
    const formElement = document.createElement('form')
    formElement.method = 'POST'
    formElement.action = registration.action
    formElement.hidden = true
    const manifestField = document.createElement('input')
    manifestField.type = 'hidden'
    manifestField.name = 'manifest'
    manifestField.value = JSON.stringify(registration.manifest)
    formElement.appendChild(manifestField)
    document.body.appendChild(formElement)
    formElement.submit()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Création de l’App GitHub impossible.'
    creatingApp.value = false
  }
}
</script>

<template>
  <Modal
    open
    placement="right"
    persistent
    :title="connector ? 'Modifier l’application GitHub' : 'Nouveau connecteur GitHub'"
    @close="emit('close')"
  >
    <form class="grid gap-4" @submit.prevent="save">
      <template v-if="!connector">
        <Button class="justify-self-start" :disabled="creatingApp" @click="createGitHubApp">
          {{ creatingApp ? 'Préparation…' : 'Créer une App GitHub automatiquement' }}
        </Button>
        <p class="ds-body-sm text-fg-secondary">
          GitHub vous demandera de confirmer la création, puis l’installation et les dépôts
          autorisés. Les secrets sont enregistrés sans saisie manuelle.
        </p>
        <h3 class="ds-body-sm-strong border-t pt-4">Ou utiliser une App existante</h3>
      </template>
      <p class="ds-body-sm text-fg-secondary">
        Ces valeurs se trouvent dans
        <a
          class="underline underline-offset-2"
          href="https://github.com/settings/apps"
          target="_blank"
          rel="noreferrer"
          >les réglages GitHub</a
        >.
        <template v-if="connector">Laissez un secret vide pour garder celui enregistré.</template>
      </p>
      <label class="grid gap-1 text-sm font-medium">
        App ID
        <Input v-model="form.appId" autocomplete="off" />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        Client ID
        <Input v-model="form.clientId" autocomplete="off" />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        Callback OAuth
        <Input
          v-model="form.callbackUrl"
          autocomplete="url"
          placeholder="https://girdra.example/api/sso/callback"
        />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        Secret client
        <Input v-model="secrets.clientSecret" type="password" autocomplete="new-password" />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        Clé privée de l’App
        <Textarea
          v-model="secrets.privateKey"
          class="min-h-20 rounded-lg bg-background font-mono text-xs"
          autocomplete="off"
        />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        Secret webhook
        <Input v-model="secrets.webhookSecret" type="password" autocomplete="new-password" />
      </label>
      <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
      <div class="flex justify-end gap-2">
        <Button variant="ghost" @click="emit('close')">Annuler</Button>
        <Button type="submit" :disabled="saving">
          {{ saving ? 'Enregistrement…' : 'Enregistrer' }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
