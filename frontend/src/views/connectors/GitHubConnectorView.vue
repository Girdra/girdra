<script setup lang="ts">
import { Archive, ExternalLink, Pencil, ShieldCheck } from '@lucide/vue'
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

const route = useRoute()
const connectors = ref<Connector[]>([])
const loading = ref(true)
const loaded = ref(false)
const connecting = ref(false)
const error = ref('')
const success = ref('')
/** Formulaire de l'application : `null` pour un nouveau connecteur, `undefined` s'il est fermé. */
const editedApplication = ref<Connector | null>()
const pickedConnector = ref<Connector | null>(null)

const menu = (value: Connector): ActionMenuItem[] => [
  { id: 'edit', label: 'Modifier l’application', icon: Pencil },
  ...(value.config.appSettingsUrl
    ? [{ id: 'settings', label: 'Ouvrir les réglages GitHub', icon: ExternalLink }]
    : []),
  { id: 'verify', label: 'Vérifier les secrets', icon: ShieldCheck },
  { id: 'archive', label: 'Archiver', icon: Archive, danger: true },
]

const authorized = (value: Connector) => value.credentialsConfigured.includes('accessToken')
const draftApplication = (value: Connector) => value.config.manifestPending === 'true'

function title(value: Connector) {
  if (value.config.accountLogin) return value.config.accountLogin
  return value.config.appId ? `Application ${value.config.appId}` : 'Application GitHub'
}

function subtitle(value: Connector) {
  const parts = [
    value.scope === 'workspace' ? `Espace ${value.workspaceId}` : 'Connecteur personnel',
  ]
  if (value.config.accountLogin && value.config.appId)
    parts.push(`application ${value.config.appId}`)
  return parts.join(' · ')
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    connectors.value = (await api.connectors()).filter((value) => value.provider === 'github')
    loaded.value = true
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Chargement impossible.'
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
    error.value = cause instanceof Error ? cause.message : 'Connexion GitHub impossible.'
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
    error.value = cause instanceof Error ? cause.message : 'Archivage impossible.'
  }
}

async function verify(value: Connector) {
  try {
    await api.verifyConnector(value.id)
    success.value = 'Les secrets du connecteur sont lisibles et valides localement.'
    error.value = ''
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Vérification impossible.'
  }
}

onMounted(async () => {
  await load()

  if (route.query.github === 'manifest-created') {
    success.value =
      'App GitHub créée et réglages enregistrés. Installez-la pour terminer la connexion.'
    return
  }
  if (route.query.github === 'manifest-installed' && typeof route.query.githubValue === 'string') {
    success.value = 'App GitHub installée. Connectez-la à Girdra pour choisir les dépôts.'
    return
  }
  if (route.query.github === 'manifest-error') {
    const app = typeof route.query.githubApp === 'string' ? route.query.githubApp : ''
    const orphan = app
      ? ` L’App « ${app} » a été créée sur GitHub sans que Girdra puisse garder ses secrets : supprimez-la dans GitHub (Settings → Developer settings → GitHub Apps) avant de relancer la création.`
      : ''
    const errors: Record<string, string> = {
      cancelled: 'La création de l’App GitHub a été annulée.',
      connector: 'Le connecteur temporaire est introuvable ou n’est plus disponible.',
      exchange: 'GitHub n’a pas pu terminer la création de l’App. Relancez le manifeste.',
      configuration: 'Le domaine public de Girdra est invalide.',
      encryption:
        'Les identifiants reçus de GitHub n’ont pas pu être enregistrés : aucune clé de chiffrement des connecteurs n’est configurée (Paramètres, section « Chiffrement des connecteurs »).' +
        orphan,
      conflict:
        'Les identifiants reçus de GitHub n’ont pas pu être enregistrés : le connecteur a été modifié pendant la création.' +
        orphan,
      save:
        'Les identifiants reçus de GitHub n’ont pas pu être enregistrés (cause détaillée dans les journaux du serveur).' +
        orphan,
    }
    error.value = errors[String(route.query.githubValue)] ?? 'Création de l’App GitHub impossible.'
    return
  }

  const oauthError = githubOAuthErrorMessage(route.query.github, route.query.githubValue)
  if (oauthError) error.value = oauthError

  if (route.query.github === 'reconnected') {
    success.value =
      'Connecteur GitHub reconnecté : installation, dépôts et listes liées sont conservés.'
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
        <h2 class="text-lg font-semibold">Connecteur</h2>
        <p class="text-sm text-muted-foreground">
          Vos dépôts GitHub, la liste reliée à chacun et ce qu’ils déclenchent automatiquement.
        </p>
      </div>
      <Button
        v-if="connectors.length"
        variant="outline"
        size="sm"
        @click="editedApplication = null"
      >
        Nouveau connecteur
      </Button>
    </header>

    <InlineAlert v-if="error" variant="error" title="Erreur">
      {{ error }}
      <template v-if="!loaded" #action>
        <Button size="sm" variant="outline" :disabled="loading" @click="load">Réessayer</Button>
      </template>
    </InlineAlert>
    <InlineAlert
      v-if="success"
      variant="success"
      title="Connecteur"
      dismissible
      @dismiss="success = ''"
    >
      {{ success }}
    </InlineAlert>

    <SkeletonRow v-if="loading && !loaded" :count="4" />
    <EmptyState
      v-else-if="loaded && connectors.length === 0"
      kind="first-use"
      title="Aucun connecteur GitHub"
      description="Reliez vos dépôts à vos listes : les issues deviennent des cartes, et vos pull requests et workflows les font avancer."
    >
      <Button @click="editedApplication = null">Configurer GitHub</Button>
    </EmptyState>

    <section
      v-for="value in connectors"
      :key="value.id"
      class="grid min-w-0 gap-3"
      :aria-label="`Connecteur ${title(value)}`"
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
            Choisir les dépôts
          </Button>
          <Button
            v-if="value.config.installUrl && !authorized(value)"
            variant="outline"
            size="sm"
            @click="installGitHubApp(value)"
          >
            Installer sur GitHub
          </Button>
          <Button
            v-if="value.status !== 'active' && !draftApplication(value)"
            size="sm"
            :variant="authorized(value) ? 'outline' : 'default'"
            :disabled="connecting"
            @click="connect(value)"
          >
            {{ authorized(value) ? 'Se reconnecter' : 'Connecter GitHub' }}
          </Button>
          <Button
            v-else-if="authorized(value)"
            variant="outline"
            size="sm"
            :disabled="connecting"
            title="Renouvelle l’autorisation GitHub en gardant l’installation, les dépôts et les listes reliées."
            @click="connect(value)"
          >
            Se reconnecter
          </Button>
          <ActionMenu
            :label="`Autres actions de ${title(value)}`"
            :items="menu(value)"
            @select="select($event, value)"
          />
        </div>
      </div>

      <p v-if="draftApplication(value)" class="ds-body-sm text-fg-secondary">
        Création inachevée. Archivez ce brouillon puis relancez la création depuis Girdra.
      </p>
      <p
        v-else-if="value.config.installUrl && !authorized(value)"
        class="ds-body-sm text-fg-secondary"
      >
        Une fois l’App installée sur GitHub, cliquez sur « Connecter GitHub » pour autoriser Girdra
        et choisir les dépôts.
      </p>
      <InlineAlert
        v-if="value.status === 'error' || value.status === 'revoked'"
        variant="error"
        title="GitHub n’est plus accessible"
      >
        Les automatismes sont arrêtés. Reconnectez-vous pour les reprendre : les dépôts et les
        listes reliées sont conservés.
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
        title="Aucun dépôt choisi"
        description="Choisissez les dépôts que Girdra peut utiliser. Vous les relierez ensuite à vos listes."
      >
        <Button size="sm" @click="pickedConnector = value">Choisir les dépôts</Button>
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
      @saved="completed('Dépôts GitHub enregistrés.')"
    />
  </div>
</template>
