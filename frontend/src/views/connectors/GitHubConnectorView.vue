<script setup lang="ts">
import { Archive, ExternalLink, Pencil, ShieldCheck } from '@/components/icons'
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'

import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import StatusPill from '@/components/ds/StatusPill.vue'
import ActionMenu, { type ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import Button from '@/components/ui/Button.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import GitHubApplicationForm from '@/components/views/connectors/GitHubApplicationForm.vue'
import GitHubAppGrantNotice from '@/components/views/connectors/GitHubAppGrantNotice.vue'
import GitHubRepositories from '@/components/views/connectors/GitHubRepositories.vue'
import GitHubRepositoryPicker from '@/components/views/connectors/GitHubRepositoryPicker.vue'
import { api } from '@/lib/api'
import {
  CONNECTOR_STATUS_DISPLAY,
  CONNECTOR_STATUS_LABEL,
  GITHUB_CONNECTOR_PATH,
  githubOAuthErrorMessage,
} from '@/lib/connectorCatalog'
import { externalUrl } from '@/lib/externalUrl'
import type { Connector } from '@/types/api'
import { t } from '@/i18n'

const route = useRoute()
const connectors = ref<Connector[]>([])
const loading = ref(true)
const loaded = ref(false)
const connecting = ref(false)
const error = ref('')
const success = ref('')
/** Form of the application: `null` for a new connector, `undefined` if it is closed. */
const editedApplication = ref<Connector | null>()
const pickedConnector = ref<Connector | null>(null)

const menu = (value: Connector): ActionMenuItem[] => [
  { id: 'edit', label: t('oidcApps.edit'), icon: Pencil },
  ...(value.config.appSettingsUrl
    ? [{ id: 'settings', label: t('githubConnector.openGitHubSettings'), icon: ExternalLink }]
    : []),
  { id: 'verify', label: t('githubConnector.checkSecrets'), icon: ShieldCheck },
  { id: 'archive', label: t('common.archive'), icon: Archive, danger: true },
]

const authorized = (value: Connector) => value.credentialsConfigured.includes('accessToken')
const draftApplication = (value: Connector) => value.config.manifestPending === 'true'

function title(value: Connector) {
  if (value.config.accountLogin) return value.config.accountLogin
  return value.config.appId
    ? t('githubConnector.application', { id: value.config.appId })
    : t('githubConnector.githubApplication')
}

function subtitle(value: Connector) {
  const parts = [
    value.scope === 'workspace'
      ? t('githubConnector.space', { id: value.workspaceId })
      : t('githubConnector.personal'),
  ]
  if (value.config.accountLogin && value.config.appId)
    parts.push(t('githubConnector.application', { id: value.config.appId }))
  return parts.join(' · ')
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    connectors.value = (await api.connectors()).filter((value) => value.provider === 'github')
    loaded.value = true
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('inbox.loadFailed')
  } finally {
    loading.value = false
  }
}

async function completed(message: string) {
  editedApplication.value = undefined
  pickedConnector.value = null
  success.value = message
  await load()
}

function select(action: string, value: Connector) {
  if (action === 'edit') editedApplication.value = value
  if (action === 'settings')
    window.open(externalUrl(value.config.appSettingsUrl), '_blank', 'noopener,noreferrer')
  if (action === 'verify') void verify(value)
  if (action === 'archive') void archive(value)
}

async function connect(value: Connector) {
  if (connecting.value) return
  connecting.value = true
  error.value = ''
  try {
    const result = await api.authorizeGitHubConnector(value.id, GITHUB_CONNECTOR_PATH)
    window.location.assign(result.url)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('githubConnector.connectFailed')
  } finally {
    connecting.value = false
  }
}

function installGitHubApp(value: Connector) {
  const url = value.config.installUrl
  if (url) window.location.assign(url)
}

async function archive(value: Connector) {
  try {
    await api.archiveConnector(value.id, value.version)
    await load()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('githubConnector.archiveFailed')
  }
}

async function verify(value: Connector) {
  try {
    await api.verifyConnector(value.id)
    success.value = t('githubConnector.secretsValid')
    error.value = ''
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('githubConnector.checkFailed')
  }
}

onMounted(async () => {
  await load()

  if (route.query.github === 'manifest-created') {
    success.value = t('githubConnector.appCreated')
    return
  }
  if (route.query.github === 'manifest-installed' && typeof route.query.githubValue === 'string') {
    success.value = t('githubConnector.appInstalled')
    return
  }
  if (route.query.github === 'manifest-error') {
    const app = typeof route.query.githubApp === 'string' ? route.query.githubApp : ''
    const orphan = app ? ' ' + t('githubConnector.orphanApp', { app }) : ''
    const errors: Record<string, string> = {
      cancelled: t('githubConnector.manifest.cancelled'),
      connector: t('githubConnector.manifest.missing'),
      exchange: t('githubConnector.manifest.failed'),
      configuration: t('githubConnector.manifest.domain'),
      encryption: t('githubConnector.manifest.noKey') + orphan,
      conflict: t('githubConnector.manifest.conflict') + orphan,
      save: t('githubConnector.manifest.saveFailed') + orphan,
    }
    error.value = errors[String(route.query.githubValue)] ?? t('githubConnector.createAppFailed')
    return
  }

  const oauthError = githubOAuthErrorMessage(route.query.github, route.query.githubValue)
  if (oauthError) error.value = oauthError

  if (route.query.github === 'reconnected') {
    success.value = t('githubConnector.reconnected')
    return
  }

  if (route.query.github !== 'choose' || typeof route.query.githubValue !== 'string') {
    return
  }

  const value = connectors.value.find((item) => item.id === route.query.githubValue)
  if (value) pickedConnector.value = value
})
</script>

<template>
  <div class="mx-auto grid w-full max-w-6xl gap-4">
    <header class="flex flex-wrap items-end justify-between gap-3">
      <div class="min-w-0">
        <h2 class="text-lg font-semibold">{{ t('apps.github.connector') }}</h2>
        <p class="text-sm text-muted-foreground">
          {{ t('githubConnector.pageHint') }}
        </p>
      </div>
      <Button
        v-if="connectors.length"
        variant="outline"
        size="sm"
        @click="editedApplication = null"
      >
        {{ t('githubConnector.new') }}
      </Button>
    </header>

    <InlineAlert v-if="error" variant="error" :title="t('common.error')">
      {{ error }}
      <template v-if="!loaded" #action>
        <Button size="sm" variant="outline" :disabled="loading" @click="load">{{
          t('common.retry')
        }}</Button>
      </template>
    </InlineAlert>
    <InlineAlert
      v-if="success"
      variant="success"
      :title="t('apps.github.connector')"
      dismissible
      @dismiss="success = ''"
    >
      {{ success }}
    </InlineAlert>

    <SkeletonRow v-if="loading && !loaded" :count="4" />
    <EmptyState
      v-else-if="loaded && connectors.length === 0"
      kind="first-use"
      :title="t('githubConnector.noneTitle')"
      :description="t('githubConnector.noneHint')"
    >
      <Button @click="editedApplication = null">{{ t('githubConnector.configure') }}</Button>
    </EmptyState>

    <section
      v-for="value in connectors"
      :key="value.id"
      class="grid min-w-0 gap-3"
      :aria-label="t('githubConnector.connectorNamed', { name: title(value) })"
    >
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <div class="min-w-0 flex-1 basis-56">
          <div class="flex min-w-0 items-center gap-2">
            <h3 class="ds-title-sm min-w-0 truncate font-semibold" :title="title(value)">
              {{ title(value) }}
            </h3>
            <StatusPill
              :label="CONNECTOR_STATUS_LABEL[value.status] ?? value.status"
              v-bind="CONNECTOR_STATUS_DISPLAY[value.status]"
            />
          </div>
          <p class="ds-caption text-fg-secondary">{{ subtitle(value) }}</p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Button
            v-if="authorized(value)"
            size="sm"
            :variant="value.status === 'active' ? 'outline' : 'default'"
            @click="pickedConnector = value"
          >
            {{ t('githubConnector.chooseRepositories') }}
          </Button>
          <Button
            v-if="value.config.installUrl && !authorized(value)"
            variant="outline"
            size="sm"
            @click="installGitHubApp(value)"
          >
            {{ t('githubConnector.install') }}
          </Button>
          <Button
            v-if="value.status !== 'active' && !draftApplication(value)"
            size="sm"
            :variant="authorized(value) ? 'outline' : 'default'"
            :disabled="connecting"
            @click="connect(value)"
          >
            {{ authorized(value) ? t('githubConnector.reconnect') : t('githubConnector.connect') }}
          </Button>
          <Button
            v-else-if="authorized(value)"
            variant="outline"
            size="sm"
            :disabled="connecting"
            :title="t('githubConnector.reconnectHint')"
            @click="connect(value)"
          >
            {{ t('githubConnector.reconnect') }}
          </Button>
          <ActionMenu
            :label="t('githubConnector.moreActionsFor', { name: title(value) })"
            :items="menu(value)"
            @select="select($event, value)"
          />
        </div>
      </div>

      <p v-if="draftApplication(value)" class="ds-body-sm text-fg-secondary">
        {{ t('githubConnector.unfinished') }}
      </p>
      <p
        v-else-if="value.config.installUrl && !authorized(value)"
        class="ds-body-sm text-fg-secondary"
      >
        {{ t('githubConnector.afterInstall') }}
      </p>
      <InlineAlert
        v-if="value.status === 'error' || value.status === 'revoked'"
        variant="error"
        :title="t('githubConnector.unreachable')"
      >
        {{ t('githubConnector.unreachableHint') }}
      </InlineAlert>

      <GitHubAppGrantNotice
        v-if="value.status === 'active' && value.config.appId"
        :connector-id="value.id"
      />
      <GitHubRepositories
        v-if="value.status === 'active' && value.config.repositories"
        :connector="value"
        @updated="load"
      />
      <EmptyState
        v-else-if="authorized(value) && (value.status === 'active' || value.status === 'pending')"
        :title="t('githubConnector.noRepository')"
        :description="t('githubConnector.noRepositoryHint')"
      >
        <Button size="sm" @click="pickedConnector = value">{{
          t('githubConnector.chooseRepositories')
        }}</Button>
      </EmptyState>
    </section>

    <GitHubApplicationForm
      v-if="editedApplication !== undefined"
      :connector="editedApplication"
      @close="editedApplication = undefined"
      @saved="completed"
    />
    <GitHubRepositoryPicker
      v-if="pickedConnector"
      :connector="pickedConnector"
      @close="pickedConnector = null"
      @saved="completed(t('githubConnector.repositoriesSaved'))"
    />
  </div>
</template>
