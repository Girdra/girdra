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
    await router.replace('/login')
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
    await handleError(cause, t('inbox.loadFailed'))
  } finally {
    loading.value = false
  }
}
async function save() {
  if (!current.value || saving.value) return
  if (smtpSecret.mode === 'replace' && !smtpSecret.value) {
    error.value = t('settings.required.smtpPassword')
    return
  }
  if (
    form.oidcEnabled &&
    (googleSecret.mode === 'replace'
      ? !googleSecret.value
      : !current.value.googleClientSecretConfigured)
  ) {
    error.value = t('settings.required.oidcSecret')
    return
  }
  if (sessionSecret.mode === 'replace' && !sessionSecret.value) {
    error.value = t('settings.required.sessionSecret')
    return
  }
  if (objectStorageSecret.mode === 'replace' && !objectStorageSecret.value) {
    error.value = t('settings.required.newStorageSecret')
    return
  }
  if (
    form.objectStorageEnabled &&
    !current.value.objectStorageSecretConfigured &&
    objectStorageSecret.mode !== 'replace'
  ) {
    error.value = t('settings.required.storageSecret')
    return
  }
  if (connectorEncryptionSecret.mode === 'replace') {
    if (!connectorEncryptionSecret.value) {
      error.value = t('settings.required.connectorKey')
      return
    }
    if (connectorEncryptionSecret.value.trim().length < 32) {
      error.value = t('settings.required.connectorKeyLength')
      return
    }
  }

  if (webPushSecret.mode === 'replace' && !webPushSecret.value) {
    error.value = t('settings.required.newVapidPrivate')
    return
  }
  if (form.mcpEnabled && !form.mcpAllowedOrigins.trim()) {
    error.value = t('settings.required.mcpOrigin')
    return
  }
  if (
    form.migrationAlertsEnabled &&
    (!form.smtpHost || !form.smtpFrom || !form.migrationAlertRecipients.trim())
  ) {
    error.value = t('settings.required.smtp')
    return
  }
  if (form.webPushEnabled && (!form.webPushSubject || !form.webPushPublicKey)) {
    error.value = t('settings.required.vapidPublic')
    return
  }
  if (
    form.webPushEnabled &&
    !current.value.webPushPrivateKeyConfigured &&
    webPushSecret.mode !== 'replace'
  ) {
    error.value = t('settings.required.vapidPrivate')
    return
  }
  if (sessionSecret.mode === 'replace' && !window.confirm(t('settings.confirmSessionRotation')))
    return
  if (!window.confirm(t('settings.confirmApply'))) return
  saving.value = true
  error.value = ''
  success.value = ''
  try {
    const rotateConnectorKey = connectorEncryptionSecret.mode === 'replace'
    const { oidcEnabled, mcpAllowedOrigins, migrationAlertRecipients, ...values } = form
    // Without a provider, empty fields: the API then also forgets its secret.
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
    success.value = t('settings.applied')
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      await load()
      error.value = t('settings.conflict')
    } else await handleError(cause, t('githubMapping.saveFailed'))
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
import SettingsTabs from '@/components/views/settings/SettingsTabs.vue'
import { useSettingsTab } from '@/composables/useSettingsTab'
import SettingsHeader from '@/components/views/settings/SettingsHeader.vue'
import SettingsApplication from '@/components/views/settings/SettingsApplication.vue'
import SettingsOidc from '@/components/views/settings/SettingsOidc.vue'
import SettingsMcp from '@/components/views/settings/SettingsMcp.vue'
import SettingsStorage from '@/components/views/settings/SettingsStorage.vue'
import SettingsWebPush from '@/components/views/settings/SettingsWebPush.vue'
import SettingsMigrationAlerts from '@/components/views/settings/SettingsMigrationAlerts.vue'
import PortalPublicationCard from '@/components/views/settings/PortalPublicationCard.vue'
import PortalRequestsCard from '@/components/views/settings/PortalRequestsCard.vue'
import PortalVisitorsCard from '@/components/views/settings/PortalVisitorsCard.vue'
import UpdateCard from '@/components/views/settings/UpdateCard.vue'
import SampleDataCard from '@/components/views/settings/SampleDataCard.vue'
import PasswordCard from '@/components/views/settings/PasswordCard.vue'
import PasskeysCard from '@/components/views/settings/PasskeysCard.vue'
import SettingsSessions from '@/components/views/settings/SettingsSessions.vue'
import SettingsSubmit from '@/components/views/settings/SettingsSubmit.vue'
import { provideViewContext } from '@/components/views/injectedView'
import { settingsViewKey } from '@/components/views/viewContexts'
import { t } from '@/i18n'
const tab = useSettingsTab()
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
    <InlineAlert
      v-if="remoteChanged"
      class="mb-4"
      variant="conflict"
      :title="t('settings.remoteChange')"
    >
      <p>{{ t('settings.remoteChangeHint') }}</p>
      <template #action>
        <Button size="sm" variant="outline" @click="load">{{ t('settings.reload') }}</Button>
      </template>
    </InlineAlert>
    <SettingsTabs v-if="!loading && current" v-model="tab" />
    <form
      v-if="!loading && current"
      class="grid grid-cols-[minmax(0,1fr)] gap-4 sm:gap-5"
      @submit.prevent="save"
    >
      <div
        v-show="tab === 'general'"
        id="settings-panel-general"
        role="tabpanel"
        aria-labelledby="settings-tab-general"
        class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-4 sm:gap-5"
      >
        <SettingsApplication />
        <SettingsOidc />
        <SettingsMcp />
      </div>
      <div
        v-show="tab === 'security'"
        id="settings-panel-security"
        role="tabpanel"
        aria-labelledby="settings-tab-security"
        class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-4 sm:gap-5"
      >
        <PasswordCard />
        <PasskeysCard />
        <SettingsSessions />
        <section class="grid min-w-0 gap-4 rounded-xl border p-4 sm:p-5">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 class="text-lg font-semibold">{{ t('settings.encryption.title') }}</h2>
              <p class="text-sm text-muted-foreground">
                {{ t('settings.encryption.hint') }}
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
              {{
                current?.connectorEncryptionSecretConfigured
                  ? t('settings.encryption.configured')
                  : t('settings.encryption.toConfigure')
              }}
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
                ? t('settings.encryption.configuredHint')
                : t('settings.encryption.missingHint')
            }}
          </p>
          <label
            >{{ t('settings.encryption.key')
            }}<textarea
              v-model="connectorEncryptionSecret.value"
              class="input min-h-20"
              :placeholder="t('settings.encryption.keyPlaceholder')"
            />
          </label>
        </section>
      </div>
      <div
        v-show="tab === 'notifications'"
        id="settings-panel-notifications"
        role="tabpanel"
        aria-labelledby="settings-tab-notifications"
        class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-4 sm:gap-5"
      >
        <SettingsWebPush />
        <SettingsMigrationAlerts />
      </div>
      <div
        v-show="tab === 'portal'"
        id="settings-panel-portal"
        role="tabpanel"
        aria-labelledby="settings-tab-portal"
        class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-4 sm:gap-5"
      >
        <PortalPublicationCard />
        <PortalRequestsCard />
        <PortalVisitorsCard />
      </div>
      <div
        v-show="tab === 'system'"
        id="settings-panel-system"
        role="tabpanel"
        aria-labelledby="settings-tab-system"
        class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-4 sm:gap-5"
      >
        <SettingsStorage />
        <UpdateCard />
        <SampleDataCard />
      </div>
      <SettingsSubmit />
    </form>
  </div>
</template>
