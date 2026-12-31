<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'

import { useRouter } from 'vue-router'

import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import { api, ApiError } from '@/lib/api'
import type { RuntimeSettings } from '@/types/api'

const router = useRouter()
const current = ref<RuntimeSettings | null>(null)
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const success = ref('')
const remoteChanged = ref(false)
const form = reactive({
  oidcEnabled: false,
  oidcIssuer: '',
  googleClientId: '',
  googleRedirectUrl: '',
  allowedGoogleEmail: '',
  appDomain: '',
  authDisabled: false,
  mcpEnabled: false,
  mcpPublicBaseUrl: '',
  mcpAllowedOrigins: '',
  mcpAccessTokenTtlSeconds: 900,
  mcpCodeTtlSeconds: 300,
  mcpRefreshTokenTtlSeconds: 2592000,
  mcpSessionTimeoutSeconds: 1800,
  objectStorageEnabled: false,
  objectStorageEndpoint: '',
  objectStorageRegion: '',
  objectStorageBucket: '',
  objectStoragePrefix: 'girdra',
  objectStorageAccessKeyId: '',
  objectStorageUsePathStyle: true,
  webPushEnabled: false,
  webPushSubject: '',
  webPushPublicKey: '',
  migrationAlertsEnabled: false,
  smtpHost: '',
  smtpPort: 587,
  smtpUseTls: false,
  smtpUseStartTls: true,
  smtpUsername: '',
  smtpFrom: '',
  migrationAlertRecipients: '',
})
const googleSecret = reactive<{ mode: 'keep' | 'replace'; value: string }>({
  mode: 'keep',
  value: '',
})
const sessionSecret = reactive<{ mode: 'keep' | 'replace'; value: string }>({
  mode: 'keep',
  value: '',
})
const objectStorageSecret = reactive<{ mode: 'keep' | 'replace'; value: string }>({
  mode: 'keep',
  value: '',
})
const connectorEncryptionSecret = reactive<{ mode: 'keep' | 'replace'; value: string }>({
  mode: 'keep',
  value: '',
})

const webPushSecret = reactive<{ mode: 'keep' | 'replace'; value: string }>({
  mode: 'keep',
  value: '',
})
const smtpSecret = reactive<{ mode: 'keep' | 'replace'; value: string }>({
  mode: 'keep',
  value: '',
})
let loadedSnapshot = ''
const snapshot = () =>
  JSON.stringify({
    form,
    googleSecret,
    sessionSecret,
    objectStorageSecret,
    connectorEncryptionSecret,
    webPushSecret,
    smtpSecret,
  })
const draftDirty = () => loadedSnapshot !== snapshot()
watch(
  () => connectorEncryptionSecret.value,
  (value) => {
    if (value) connectorEncryptionSecret.mode = 'replace'
  },
)

function fill(value: RuntimeSettings) {
  current.value = value
  form.oidcEnabled = value.googleClientId !== ''
  form.oidcIssuer = value.oidcIssuer ?? ''
  form.googleClientId = value.googleClientId
  form.googleRedirectUrl = value.googleRedirectUrl
  form.allowedGoogleEmail = value.allowedGoogleEmail
  form.appDomain = value.appDomain
  form.authDisabled = value.authDisabled
  form.mcpEnabled = value.mcpEnabled
  form.mcpPublicBaseUrl = value.mcpPublicBaseUrl
  form.mcpAllowedOrigins = (value.mcpAllowedOrigins ?? []).join('\n')
  form.mcpAccessTokenTtlSeconds = value.mcpAccessTokenTtlSeconds
  form.mcpCodeTtlSeconds = value.mcpCodeTtlSeconds
  form.mcpRefreshTokenTtlSeconds = value.mcpRefreshTokenTtlSeconds
  form.mcpSessionTimeoutSeconds = value.mcpSessionTimeoutSeconds
  form.objectStorageEnabled = value.objectStorageEnabled
  form.objectStorageEndpoint = value.objectStorageEndpoint
  form.objectStorageRegion = value.objectStorageRegion
  form.objectStorageBucket = value.objectStorageBucket
  form.objectStoragePrefix = value.objectStoragePrefix
  form.objectStorageAccessKeyId = value.objectStorageAccessKeyId
  form.objectStorageUsePathStyle = value.objectStorageUsePathStyle

  form.webPushEnabled = value.webPushEnabled ?? false
  form.webPushSubject = value.webPushSubject ?? ''
  form.webPushPublicKey = value.webPushPublicKey ?? ''
  form.migrationAlertsEnabled = value.migrationAlertsEnabled ?? false
  form.smtpHost = value.smtpHost ?? ''
  form.smtpPort = value.smtpPort ?? 587
  form.smtpUseTls = value.smtpUseTls ?? false
  form.smtpUseStartTls = value.smtpUseStartTls ?? true
  form.smtpUsername = value.smtpUsername ?? ''
  form.smtpFrom = value.smtpFrom ?? ''
  form.migrationAlertRecipients = (value.migrationAlertRecipients ?? []).join('\n')
  connectorEncryptionSecret.mode = 'keep'
  connectorEncryptionSecret.value = ''

  googleSecret.mode = 'keep'
  googleSecret.value = ''
  sessionSecret.mode = 'keep'
  sessionSecret.value = ''
  objectStorageSecret.mode = 'keep'
  objectStorageSecret.value = ''
  webPushSecret.mode = 'keep'
  webPushSecret.value = ''
  smtpSecret.mode = 'keep'
  smtpSecret.value = ''
  loadedSnapshot = snapshot()
  remoteChanged.value = false
}
async function handleError(cause: unknown, fallback: string) {
  if (cause instanceof ApiError && cause.status === 401) {
    await router.replace('/connexion')
    return
  }
  error.value = cause instanceof Error ? cause.message : fallback
}
async function load() {
  loading.value = true
  error.value = ''
  success.value = ''
  try {
    fill(await api.runtimeSettings())
  } catch (cause) {
    await handleError(cause, 'Chargement impossible.')
  } finally {
    loading.value = false
  }
}
async function save() {
  if (!current.value || saving.value) return
  if (smtpSecret.mode === 'replace' && !smtpSecret.value) {
    error.value = 'Saisissez le mot de passe SMTP.'
    return
  }
  if (
    form.oidcEnabled &&
    (googleSecret.mode === 'replace'
      ? !googleSecret.value
      : !current.value.googleClientSecretConfigured)
  ) {
    error.value = 'Saisissez le secret client du fournisseur OIDC.'
    return
  }
  if (sessionSecret.mode === 'replace' && !sessionSecret.value) {
    error.value = 'Saisissez le nouveau secret de session.'
    return
  }
  if (objectStorageSecret.mode === 'replace' && !objectStorageSecret.value) {
    error.value = 'Saisissez la nouvelle clé secrète du stockage objet.'
    return
  }
  if (
    form.objectStorageEnabled &&
    !current.value.objectStorageSecretConfigured &&
    objectStorageSecret.mode !== 'replace'
  ) {
    error.value = 'Saisissez la clé secrète du stockage objet.'
    return
  }
  if (connectorEncryptionSecret.mode === 'replace') {
    if (!connectorEncryptionSecret.value) {
      error.value = 'Saisissez la clé maître des connecteurs.'
      return
    }
    if (connectorEncryptionSecret.value.trim().length < 32) {
      error.value = 'La clé maître des connecteurs doit contenir au moins 32 caractères.'
      return
    }
  }

  if (webPushSecret.mode === 'replace' && !webPushSecret.value) {
    error.value = 'Saisissez la nouvelle clé privée VAPID.'
    return
  }
  if (form.mcpEnabled && !form.mcpAllowedOrigins.trim()) {
    error.value = 'Saisissez au moins une origine cliente MCP autorisée.'
    return
  }
  if (
    form.migrationAlertsEnabled &&
    (!form.smtpHost || !form.smtpFrom || !form.migrationAlertRecipients.trim())
  ) {
    error.value = 'Saisissez le serveur SMTP, l’expéditeur et au moins un destinataire.'
    return
  }
  if (form.webPushEnabled && (!form.webPushSubject || !form.webPushPublicKey)) {
    error.value = 'Saisissez le sujet et la clé publique VAPID pour activer Web Push.'
    return
  }
  if (
    form.webPushEnabled &&
    !current.value.webPushPrivateKeyConfigured &&
    webPushSecret.mode !== 'replace'
  ) {
    error.value = 'Saisissez la clé privée VAPID pour activer Web Push.'
    return
  }
  if (
    sessionSecret.mode === 'replace' &&
    !window.confirm(
      'La rotation du secret de session déconnectera immédiatement toutes les sessions. Continuer ?',
    )
  )
    return
  if (!window.confirm('Appliquer ces paramètres immédiatement ?')) return
  saving.value = true
  error.value = ''
  success.value = ''
  try {
    const rotateConnectorKey = connectorEncryptionSecret.mode === 'replace'
    const { oidcEnabled, mcpAllowedOrigins, migrationAlertRecipients, ...values } = form
    // Sans fournisseur, des champs vides : l’API oublie alors aussi son secret.
    const provider = oidcEnabled
      ? {}
      : { oidcIssuer: '', googleClientId: '', googleRedirectUrl: '' }
    const replaceSecret = oidcEnabled && googleSecret.mode === 'replace'
    fill(
      await api.updateRuntimeSettings({
        ...values,
        ...provider,
        mcpAllowedOrigins: mcpAllowedOrigins
          .split('\n')
          .map((value) => value.trim())
          .filter(Boolean),
        migrationAlertRecipients: migrationAlertRecipients
          .split('\n')
          .map((value) => value.trim())
          .filter(Boolean),
        smtpPassword: {
          mode: smtpSecret.mode,
          ...(smtpSecret.mode === 'replace' ? { value: smtpSecret.value } : {}),
        },
        googleClientSecret: {
          mode: replaceSecret ? 'replace' : 'keep',
          ...(replaceSecret ? { value: googleSecret.value } : {}),
        },
        sessionSecret: {
          mode: sessionSecret.mode,
          ...(sessionSecret.mode === 'replace' ? { value: sessionSecret.value } : {}),
        },
        objectStorageSecretKey: {
          mode: objectStorageSecret.mode,
          ...(objectStorageSecret.mode === 'replace' ? { value: objectStorageSecret.value } : {}),
        },
        connectorEncryptionSecret: {
          mode: connectorEncryptionSecret.mode,
          ...(connectorEncryptionSecret.mode === 'replace'
            ? { value: connectorEncryptionSecret.value }
            : {}),
        },

        webPushEnabled: form.webPushEnabled,
        webPushSubject: form.webPushSubject,
        webPushPublicKey: form.webPushPublicKey,
        webPushPrivateKey: {
          mode: webPushSecret.mode,
          ...(webPushSecret.mode === 'replace' ? { value: webPushSecret.value } : {}),
        },
        version: current.value.version,
      }),
    )
    if (rotateConnectorKey) {
      await api.reencryptConnectors()
    }
    success.value = 'Paramètres appliqués.'
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      await load()
      error.value = 'La configuration a changé. Les valeurs actives ont été rechargées.'
    } else await handleError(cause, 'Enregistrement impossible.')
  } finally {
    saving.value = false
  }
}
useLiveRefresh((event) => {
  if (!event.resync && event.resource !== 'unknown') return
  if (draftDirty()) remoteChanged.value = true
  else void load()
})
onMounted(load)
import SettingsHeader from '@/components/views/settings/SettingsHeader.vue'
import SettingsApplication from '@/components/views/settings/SettingsApplication.vue'
import SettingsOidc from '@/components/views/settings/SettingsOidc.vue'
import SettingsMcp from '@/components/views/settings/SettingsMcp.vue'
import SettingsStorage from '@/components/views/settings/SettingsStorage.vue'
import SettingsWebPush from '@/components/views/settings/SettingsWebPush.vue'
import SettingsMigrationAlerts from '@/components/views/settings/SettingsMigrationAlerts.vue'
import SampleDataCard from '@/components/views/settings/SampleDataCard.vue'
import PasswordCard from '@/components/views/settings/PasswordCard.vue'
import PasskeysCard from '@/components/views/settings/PasskeysCard.vue'
import SettingsSessions from '@/components/views/settings/SettingsSessions.vue'
import SettingsSubmit from '@/components/views/settings/SettingsSubmit.vue'
import { provideViewContext } from '@/components/views/injectedView'
import { settingsViewKey } from '@/components/views/viewContexts'
provideViewContext(settingsViewKey, {
  router,
  current,
  loading,
  saving,
  error,
  success,
  form,
  googleSecret,
  sessionSecret,
  objectStorageSecret,
  connectorEncryptionSecret,

  webPushSecret,
  smtpSecret,
  fill,
  handleError,
  load,
  save,
})
</script>

<template>
  <div class="mx-auto w-full max-w-6xl">
    <SettingsHeader />
    <div class="mb-4 flex justify-end">
      <Button variant="outline" @click="router.push('/parametres/automatisations')">
        Automatisations
      </Button>
    </div>
    <InlineAlert v-if="remoteChanged" class="mb-4" variant="conflict" title="Modification distante">
      <p>Les paramètres ont changé ailleurs. Votre formulaire est conservé.</p>
      <template #action>
        <Button size="sm" variant="outline" @click="load">Recharger les paramètres</Button>
      </template>
    </InlineAlert>
    <form
      v-if="!loading && current"
      class="grid grid-cols-[minmax(0,1fr)] gap-4 sm:gap-5"
      @submit.prevent="save"
    >
      <SettingsApplication />
      <SettingsOidc />
      <SettingsMcp />
      <SettingsStorage />
      <section class="grid min-w-0 gap-4 rounded-xl border p-4 sm:p-5">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 class="text-lg font-semibold">Chiffrement des connecteurs</h2>
            <p class="text-sm text-muted-foreground">
              Cette clé maître est globale à Girdra. Les paramètres et credentials des providers
              sont configurés dans leurs connecteurs.
            </p>
          </div>
          <span
            data-testid="connector-encryption-status"
            role="status"
            :class="
              current?.connectorEncryptionSecretConfigured
                ? 'rounded-full bg-success-subtle px-2.5 py-1 text-xs font-medium text-fg-success'
                : 'rounded-full bg-warning-subtle px-2.5 py-1 text-xs font-medium text-fg-warning'
            "
          >
            {{ current?.connectorEncryptionSecretConfigured ? 'Configurée' : 'À configurer' }}
          </span>
        </div>
        <p
          class="text-sm"
          :class="
            current?.connectorEncryptionSecretConfigured ? 'text-fg-success' : 'text-fg-warning'
          "
        >
          {{
            current?.connectorEncryptionSecretConfigured
              ? 'La clé est enregistrée et validée par l’API. Sa valeur reste masquée.'
              : 'Aucune clé maître n’est enregistrée : les secrets des connecteurs ne pourront pas être chiffrés.'
          }}
        </p>
        <label
          >Clé maître des connecteurs<textarea
            v-model="connectorEncryptionSecret.value"
            class="input min-h-20"
            placeholder="Clé aléatoire d’au moins 32 caractères"
          />
        </label>
      </section>
      <SettingsWebPush />
      <SettingsMigrationAlerts />
      <SampleDataCard />
      <PasswordCard />
      <PasskeysCard />
      <SettingsSessions />
      <SettingsSubmit />
    </form>
  </div>
</template>
