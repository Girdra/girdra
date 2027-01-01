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
import { t } from '@/i18n'
import { MessageText } from '@/i18n/MessageText'

/** Credentials of the GitHub App. Saved secrets are never read back or displayed. */
const props = defineProps<{ connector: Connector | null }>()
const emit = defineEmits<{ close: []; saved: [message: string] }>()

const saving = ref(false)
const creatingApp = ref(false)
const organization = ref('')
const error = ref('')
const form = reactive({
  appId: props.connector?.config.appId ?? '',
  clientId: props.connector?.config.clientId ?? '',
  callbackUrl: props.connector?.config.callbackUrl ?? '',
})
const secrets = reactive({ clientSecret: '', privateKey: '', webhookSecret: '' })

async function save() {
  if (saving.value || !form.appId || !form.clientId || !form.callbackUrl) {
    error.value = t('githubConnector.fieldsRequired')
    return
  }
  if (!props.connector && (!secrets.clientSecret || !secrets.webhookSecret)) {
    error.value = t('githubConnector.secretsRequired')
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
      emit('saved', t('githubConnector.updated'))
    } else {
      await api.createConnector({
        type: 'github',
        provider: 'github',
        scope: 'user',
        config,
        secrets: nextSecrets,
      })
      emit('saved', t('githubConnector.created'))
    }
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      error.value = t('githubConnector.conflict')
    } else {
      error.value = cause instanceof Error ? cause.message : t('githubMapping.saveFailed')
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
    const registration = await api.createGitHubAppManifest(
      GITHUB_CONNECTOR_PATH,
      organization.value.trim(),
    )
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
    error.value = cause instanceof Error ? cause.message : t('githubConnector.createAppFailed')
    creatingApp.value = false
  }
}
</script>

<template>
  <Modal
    open
    placement="right"
    persistent
    :title="connector ? t('githubRepositories.editApplication') : t('githubConnector.newTitle')"
    @close="emit('close')"
  >
    <form class="grid gap-4" @submit.prevent="save">
      <template v-if="!connector">
        <label class="ds-body-sm grid gap-1">
          {{ t('githubConnector.organization') }}
          <Input
            v-model="organization"
            autocomplete="off"
            spellcheck="false"
            :disabled="creatingApp"
          />
          <span class="ds-caption text-fg-secondary">{{
            t('githubConnector.organizationHint')
          }}</span>
        </label>
        <Button class="justify-self-start" :disabled="creatingApp" @click="createGitHubApp">
          {{ creatingApp ? t('githubConnector.preparing') : t('githubConnector.createApp') }}
        </Button>
        <p class="ds-body-sm text-fg-secondary">
          {{ t('githubRepositories.createAppHint') }}
        </p>
        <h3 class="ds-body-sm-strong border-t pt-4">{{ t('githubRepositories.useExisting') }}</h3>
      </template>
      <p class="ds-body-sm text-fg-secondary">
        <MessageText message="githubRepositories.valuesHint">
          <template #link>
            <a
              class="underline underline-offset-2"
              href="https://github.com/settings/apps"
              target="_blank"
              rel="noreferrer"
              >{{ t('githubRepositories.githubSettingsLink') }}</a
            >
          </template>
        </MessageText>
        <template v-if="connector">{{ t('githubRepositories.keepSecrets') }}</template>
      </p>
      <label class="grid gap-1 text-sm font-medium">
        {{ t('githubConnector.appId') }}
        <Input v-model="form.appId" autocomplete="off" />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        {{ t('oidcApps.clientId') }}
        <Input v-model="form.clientId" autocomplete="off" />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        {{ t('githubConnector.callback') }}
        <Input
          v-model="form.callbackUrl"
          autocomplete="url"
          placeholder="https://girdra.example/api/sso/callback"
        />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        {{ t('settings.oidc.secret') }}
        <Input v-model="secrets.clientSecret" type="password" autocomplete="new-password" />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        {{ t('githubConnector.privateKey') }}
        <Textarea
          v-model="secrets.privateKey"
          class="min-h-20 rounded-lg bg-background font-mono text-xs"
          autocomplete="off"
        />
      </label>
      <label class="grid gap-1 text-sm font-medium">
        {{ t('githubConnector.webhookSecret') }}
        <Input v-model="secrets.webhookSecret" type="password" autocomplete="new-password" />
      </label>
      <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
      <div class="flex justify-end gap-2">
        <Button variant="ghost" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="saving">
          {{ saving ? t('common.saving') : t('common.save') }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
