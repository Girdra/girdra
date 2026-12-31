<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'

import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import GitHubAppGrantNotice from '@/components/views/connectors/GitHubAppGrantNotice.vue'
import GitHubListMappingCard from '@/components/views/settings/GitHubListMappingCard.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Input from '@/components/ui/Input.vue'
import { buttonVariants } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Textarea } from '@/components/ui/textarea'
import { api, ApiError } from '@/lib/api'
import { cn } from '@/lib/utils'
import {
  CONNECTOR_STATUS_LABEL,
  GITHUB_CONNECTOR_PATH,
  githubOAuthErrorMessage,
} from '@/lib/connectorCatalog'
import type { Connector, GitHubConnectorInstallation, GitHubConnectorRepository } from '@/types/api'

const route = useRoute()
const connectors = ref<Connector[]>([])
const loading = ref(true)
const saving = ref(false)
const connecting = ref(false)
const error = ref('')
const success = ref('')
const selected = ref<Connector | null>(null)
const selectionConnector = ref<Connector | null>(null)
const installations = ref<GitHubConnectorInstallation[]>([])
const repositories = ref<GitHubConnectorRepository[]>([])
const selectedInstallationID = ref<number | null>(null)
const selectedRepositories = ref<string[]>([])
const loadingSelection = ref(false)
const savingSelection = ref(false)
const creatingApp = ref(false)

const form = reactive({
  appId: '',
  clientId: '',
  callbackUrl: '',
  repositories: '',
})
const secrets = reactive({
  clientSecret: '',
  privateKey: '',
  webhookSecret: '',
})

function resetForm() {
  selected.value = null
  form.appId = ''
  form.clientId = ''
  form.callbackUrl = ''
  form.repositories = ''
  secrets.clientSecret = ''
  secrets.privateKey = ''
  secrets.webhookSecret = ''
}

function edit(value: Connector) {
  selected.value = value
  form.appId = value.config.appId ?? ''
  form.clientId = value.config.clientId ?? ''
  form.callbackUrl = value.config.callbackUrl ?? form.callbackUrl
  form.repositories = value.config.repositories ?? ''
  secrets.clientSecret = ''
  secrets.privateKey = ''
  secrets.webhookSecret = ''
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    connectors.value = (await api.connectors()).filter((value) => value.provider === 'github')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Chargement impossible.'
  } finally {
    loading.value = false
  }
}

async function beginConfiguration(value: Connector) {
  selectionConnector.value = value
  installations.value = []
  repositories.value = []
  selectedInstallationID.value = null
  selectedRepositories.value = []
  loadingSelection.value = true
  error.value = ''

  try {
    installations.value = await api.githubConnectorInstallations(value.id)
    if (installations.value.length === 1) {
      await selectInstallation(installations.value[0].id)
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Installations GitHub indisponibles.'
  } finally {
    loadingSelection.value = false
  }
}

const installationOptions = computed(() =>
  installations.value.map((installation) => ({
    value: String(installation.id),
    label: `${installation.login} (${installation.id})`,
  })),
)

function toggleRepository(fullName: string, checked: boolean) {
  selectedRepositories.value = checked
    ? [...new Set([...selectedRepositories.value, fullName])]
    : selectedRepositories.value.filter((value) => value !== fullName)
}

async function selectInstallation(id: number) {
  if (!selectionConnector.value) return
  selectedInstallationID.value = id
  repositories.value = []
  selectedRepositories.value = []
  loadingSelection.value = true
  error.value = ''

  try {
    repositories.value = await api.githubConnectorRepositories(selectionConnector.value.id, id)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Dépôts GitHub indisponibles.'
  } finally {
    loadingSelection.value = false
  }
}

async function configureSelected() {
  if (
    savingSelection.value ||
    !selectionConnector.value ||
    selectedInstallationID.value === null ||
    selectedRepositories.value.length === 0
  ) {
    error.value = 'Sélectionnez une installation et au moins un dépôt GitHub.'
    return
  }

  savingSelection.value = true
  error.value = ''
  success.value = ''
  try {
    await api.configureGitHubConnector(selectionConnector.value.id, {
      version: selectionConnector.value.version,
      installationId: selectedInstallationID.value,
      repositories: selectedRepositories.value,
    })
    success.value = 'Installation et dépôts GitHub enregistrés.'
    selectionConnector.value = null
    await load()
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      error.value = 'Le connecteur a été modifié ailleurs. Rechargez la page.'
    } else {
      error.value = cause instanceof Error ? cause.message : 'Configuration impossible.'
    }
  } finally {
    savingSelection.value = false
  }
}

async function save() {
  if (saving.value || !form.appId || !form.clientId || !form.callbackUrl) {
    error.value = 'Saisissez l’identifiant de l’application, le client et le callback.'
    return
  }
  if (!selected.value && (!secrets.clientSecret || !secrets.webhookSecret)) {
    error.value = 'Saisissez le secret client et le secret de webhook.'
    return
  }
  saving.value = true
  error.value = ''
  success.value = ''
  try {
    const config = {
      ...(selected.value?.config ?? {}),
      appId: form.appId,
      clientId: form.clientId,
      callbackUrl: form.callbackUrl,
      repositories: form.repositories,
    }
    const nextSecrets: Record<string, string> = {}
    if (secrets.clientSecret) nextSecrets.clientSecret = secrets.clientSecret
    if (secrets.privateKey) nextSecrets.privateKey = secrets.privateKey
    if (secrets.webhookSecret) nextSecrets.webhookSecret = secrets.webhookSecret

    if (selected.value) {
      await api.updateConnector(selected.value.id, {
        workspaceId: selected.value.workspaceId,
        type: 'github',
        provider: 'github',
        scope: selected.value.scope,
        config,
        ...(Object.keys(nextSecrets).length > 0 ? { secrets: nextSecrets } : {}),
        version: selected.value.version,
      })
      success.value = 'Connecteur GitHub mis à jour.'
    } else {
      await api.createConnector({
        type: 'github',
        provider: 'github',
        scope: 'user',
        config,
        secrets: nextSecrets,
      })
      success.value = 'Connecteur GitHub créé. Vous pouvez maintenant le connecter.'
    }
    resetForm()
    await load()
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

async function createGitHubApp() {
  if (creatingApp.value) return
  creatingApp.value = true
  error.value = ''
  success.value = ''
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
  if (value) await beginConfiguration(value)
})
</script>

<template>
  <div class="mx-auto grid w-full max-w-6xl gap-4">
    <header class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h2 class="text-lg font-semibold">Connecteur</h2>
        <p class="text-sm text-muted-foreground">
          Application GitHub, autorisation, dépôts et listes de projection de ce connecteur.
        </p>
      </div>
      <Button type="button" variant="outline" @click="resetForm">Nouveau connecteur</Button>
    </header>

    <InlineAlert v-if="error" variant="error" title="Erreur">{{ error }}</InlineAlert>
    <InlineAlert v-if="success" variant="success" title="Connecteur">{{ success }}</InlineAlert>

    <div class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(20rem,0.8fr)]">
      <section class="grid gap-3">
        <Card v-if="loading" class="p-5" role="status">Chargement des connecteurs…</Card>
        <Card v-else-if="connectors.length === 0" class="p-5">
          Aucun connecteur GitHub configuré. Créez une App préconfigurée depuis Girdra ou saisissez
          les identifiants d’une App existante.
        </Card>
        <Card
          v-for="value in connectors"
          v-else
          :key="value.id"
          class="grid gap-3 p-5"
          :class="selected?.id === value.id ? 'ring-2 ring-primary' : ''"
        >
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <h2 class="truncate font-semibold">
                {{
                  value.config.appId ? `Application ${value.config.appId}` : 'Application GitHub'
                }}
              </h2>
              <p class="text-sm text-muted-foreground">
                {{
                  value.scope === 'workspace'
                    ? `Espace ${value.workspaceId}`
                    : 'Utilisateur courant'
                }}
              </p>
            </div>
            <span class="rounded-full border px-2 py-1 text-xs">{{
              CONNECTOR_STATUS_LABEL[value.status] ?? value.status
            }}</span>
          </div>
          <p class="break-words text-sm">
            Dépôts autorisés : {{ value.config.repositories || 'à récupérer après connexion' }}
          </p>
          <p v-if="value.config.manifestVersion" class="text-xs text-muted-foreground">
            Créée avec le manifeste Girdra v{{ value.config.manifestVersion }}
          </p>
          <GitHubAppGrantNotice
            v-if="value.status === 'active' && value.config.appId"
            :connector-id="value.id"
          />
          <p v-if="value.config.manifestPending === 'true'" class="text-xs text-muted-foreground">
            Création inachevée. Archivez ce brouillon puis relancez la création depuis Girdra.
          </p>
          <p
            v-if="
              value.config.installUrl &&
              value.config.manifestPending !== 'true' &&
              !value.credentialsConfigured.includes('accessToken')
            "
            class="text-xs text-muted-foreground"
          >
            Une fois l’App installée sur GitHub, cliquez sur « Connecter GitHub » pour autoriser
            Girdra et choisir les dépôts.
          </p>
          <div class="flex flex-wrap gap-2">
            <Button type="button" variant="outline" size="sm" @click="edit(value)">Modifier</Button>
            <Button type="button" variant="outline" size="sm" @click="verify(value)">
              Vérifier le coffre
            </Button>
            <Button
              v-if="value.credentialsConfigured.includes('accessToken')"
              type="button"
              size="sm"
              :disabled="loadingSelection"
              @click="beginConfiguration(value)"
            >
              {{ value.status === 'active' ? 'Modifier les dépôts' : 'Choisir les dépôts' }}
            </Button>
            <Button
              v-if="value.config.installUrl && !value.credentialsConfigured.includes('accessToken')"
              type="button"
              variant="outline"
              size="sm"
              @click="installGitHubApp(value)"
            >
              Installer sur GitHub
            </Button>
            <a
              v-if="value.config.appSettingsUrl"
              :class="
                cn(buttonVariants({ variant: 'outline' }), 'h-8 gap-2 rounded-lg px-3 text-xs')
              "
              :href="value.config.appSettingsUrl"
              target="_blank"
              rel="noreferrer"
            >
              Réglages GitHub
            </a>
            <Button
              v-if="value.status !== 'active' && value.config.manifestPending !== 'true'"
              type="button"
              size="sm"
              :disabled="connecting"
              @click="connect(value)"
            >
              Connecter GitHub
            </Button>
            <Button
              v-if="
                value.provider === 'github' && value.credentialsConfigured.includes('accessToken')
              "
              type="button"
              variant="outline"
              size="sm"
              :disabled="connecting"
              title="Renouvelle l’autorisation GitHub en gardant l’installation, les dépôts et les listes liées."
              @click="connect(value)"
            >
              Se reconnecter
            </Button>
            <Button type="button" variant="ghost" size="sm" @click="archive(value)">
              Archiver
            </Button>
          </div>
          <GitHubListMappingCard
            v-if="value.status === 'active' && value.config.repositories"
            :connector="value"
            @updated="load"
          />
        </Card>
      </section>

      <Card v-if="selectionConnector" class="grid content-start gap-4 p-5">
        <div>
          <h2 class="font-semibold">Choisir l’installation et les dépôts</h2>
          <p class="text-sm text-muted-foreground">
            Girdra ne pourra utiliser que les dépôts sélectionnés et actuellement accessibles par
            cette installation.
          </p>
        </div>
        <div class="grid gap-1 text-sm font-medium">
          Installation GitHub
          <SelectField
            :model-value="selectedInstallationID === null ? '' : String(selectedInstallationID)"
            :options="installationOptions"
            :disabled="loadingSelection"
            placeholder="Sélectionner une installation"
            aria-label="Installation GitHub"
            @update:model-value="$event && selectInstallation(Number($event))"
          />
        </div>
        <div v-if="loadingSelection" class="text-sm text-muted-foreground" role="status">
          Chargement des accès GitHub…
        </div>
        <fieldset v-else-if="repositories.length > 0" class="grid gap-2">
          <legend class="text-sm font-medium">Dépôts autorisés</legend>
          <label
            v-for="repository in repositories"
            :key="repository.id"
            class="flex min-h-11 cursor-pointer items-center gap-2 text-sm"
          >
            <Checkbox
              :model-value="selectedRepositories.includes(repository.fullName)"
              :aria-label="repository.fullName"
              @update:model-value="toggleRepository(repository.fullName, $event === true)"
            />
            <span>{{ repository.fullName }}</span>
            <span v-if="repository.private" class="text-xs text-muted-foreground">(privé)</span>
          </label>
        </fieldset>
        <p v-else class="text-sm text-muted-foreground">Aucun dépôt accessible.</p>
        <div class="flex justify-end gap-2">
          <Button type="button" variant="ghost" @click="selectionConnector = null">Annuler</Button>
          <Button
            type="button"
            :disabled="savingSelection || selectedRepositories.length === 0"
            @click="configureSelected"
          >
            {{ savingSelection ? 'Enregistrement…' : 'Enregistrer les dépôts' }}
          </Button>
        </div>
      </Card>

      <Card class="grid content-start gap-4 p-5">
        <div>
          <h2 class="font-semibold">
            {{ selected ? 'Modifier le connecteur GitHub' : 'Nouveau connecteur GitHub' }}
          </h2>
          <p class="text-sm text-muted-foreground">
            Le manifeste GitHub peut préremplir les réglages et enregistrer les secrets sans saisie
            manuelle. Une App déjà créée se modifie dans
            <a
              class="underline underline-offset-2"
              href="https://github.com/settings/apps"
              target="_blank"
              rel="noreferrer"
              >les réglages GitHub</a
            >.
          </p>
        </div>
        <Button type="button" variant="outline" :disabled="creatingApp" @click="createGitHubApp">
          {{ creatingApp ? 'Préparation…' : 'Créer une App GitHub automatiquement' }}
        </Button>
        <p class="text-xs text-muted-foreground">
          GitHub vous demandera de confirmer la création, puis l’installation et les dépôts
          autorisés. Le manifeste ne modifie pas une App existante.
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
          Dépôts autorisés
          <Input
            v-model="form.repositories"
            disabled
            placeholder="Sélectionnés après la connexion GitHub"
          />
          <span class="text-xs font-normal text-muted-foreground">
            La liste est fournie par l’installation GitHub et se choisit après la connexion.
          </span>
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
        <div class="flex justify-end gap-2">
          <Button type="button" variant="ghost" @click="resetForm">Annuler</Button>
          <Button type="button" :disabled="saving" @click="save">
            {{ saving ? 'Enregistrement…' : 'Enregistrer' }}
          </Button>
        </div>
      </Card>
    </div>
  </div>
</template>
