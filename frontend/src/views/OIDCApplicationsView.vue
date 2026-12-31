<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { onMounted, ref } from 'vue'
import Button from '@/components/ui/Button.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import { api, ApiError, type OIDCApplication } from '@/lib/api'
import { parseOIDCAuthorizeRequest } from '@/lib/oidcAuthorizeRequest'

const applications = ref<OIDCApplication[]>([])
const key = ref('')
const name = ref('')
const redirects = ref('')
const authorizeUrl = ref('')
const importNotice = ref('')
const authorizePreview = ref<ReturnType<typeof parseOIDCAuthorizeRequest> | null>(null)
const roleNames = ref('')
const credentialGrantMaxLifetime = ref(0)
const credentialGrantRPIDs = ref('')
const credentialGrantClaims = ref('')
const credentialGrantScopes = ref('')
const credentialGrantActions = ref('')
const girdraRoles = ['owner', 'admin', 'member', 'reader'] as const
const roleMappings = ref<Record<string, string>>({})
const editing = ref<OIDCApplication | null>(null)
const busy = ref(false)
const error = ref('')
const notice = ref('')

async function load() {
  try {
    applications.value = (await api.listOIDCApplications()).applications
  } catch {
    error.value = 'Impossible de charger les applications.'
  }
}
onMounted(() => void load())

function edit(application: OIDCApplication) {
  editing.value = application
  key.value = application.key
  name.value = application.name
  redirects.value = application.redirectUris.join('\n')
  roleNames.value = (application.applicationRoles ?? []).join('\n')
  credentialGrantMaxLifetime.value = application.credentialGrantPolicy?.maxTtlSeconds ?? 0
  credentialGrantRPIDs.value = (application.credentialGrantPolicy?.allowedRpIds ?? []).join('\n')
  credentialGrantClaims.value = (application.credentialGrantPolicy?.allowedClaims ?? []).join('\n')
  credentialGrantScopes.value = (application.credentialGrantPolicy?.allowedScopes ?? []).join('\n')
  credentialGrantActions.value = (application.credentialGrantPolicy?.allowedActions ?? []).join(
    '\n',
  )
  roleMappings.value = {
    owner: 'none',
    admin: 'none',
    member: 'none',
    reader: 'none',
    ...application.roleMappings,
  }
  error.value = ''
}

function reset() {
  editing.value = null
  key.value = ''
  name.value = ''
  redirects.value = ''
  authorizeUrl.value = ''
  importNotice.value = ''
  authorizePreview.value = null
  roleNames.value = ''
  roleMappings.value = {}
  credentialGrantMaxLifetime.value = 0
  credentialGrantRPIDs.value = ''
  credentialGrantClaims.value = ''
  credentialGrantScopes.value = ''
  credentialGrantActions.value = ''
}

function importAuthorizeUrl() {
  error.value = ''
  importNotice.value = ''
  try {
    const configuration = parseOIDCAuthorizeRequest(authorizeUrl.value.trim())
    reset()
    key.value = configuration.key
    name.value = configuration.name
    redirects.value = configuration.redirectUri
    roleNames.value = ''
    roleMappings.value = {}
    authorizePreview.value = configuration
    const alreadyRegistered = applications.value.some(
      (application) => application.key === configuration.key,
    )
    importNotice.value = alreadyRegistered
      ? `La clé « ${configuration.key} » a déjà été utilisée. Rien ne sera créé ni modifié implicitement : ouvrez l’application active avec « Modifier » pour changer sa configuration. Une clé désactivée ne peut pas être réutilisée.`
      : configuration.ignoredParameters.length
        ? `Paramètres ignorés (non enregistrés) : ${configuration.ignoredParameters.join(', ')}. Vérifiez la configuration ci-dessous avant de l’enregistrer.`
        : 'Paramètres importés. Vérifiez la configuration ci-dessous avant de l’enregistrer.'
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'URL de requête invalide.'
  }
}

async function save() {
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    const redirectUris = redirects.value.split('\n').map((line) => line.trim())
    let saved: OIDCApplication
    if (editing.value) {
      saved = await api.updateOIDCApplication(editing.value.key, {
        name: name.value,
        redirectUris,
        version: editing.value.version,
      })
    } else {
      saved = await api.createOIDCApplication({ key: key.value, name: name.value, redirectUris })
    }
    const applicationRoles = roleNames.value
      .split(/[\n,]/)
      .map((role) => role.trim())
      .filter(Boolean)
    const rolesSaved = await api.configureOIDCApplicationRoles(saved.key, {
      applicationRoles,
      roleMappings: Object.fromEntries(
        girdraRoles.map((girdraRole) => [girdraRole, roleMappings.value[girdraRole] || 'none']),
      ),
      version: saved.version,
    })
    await api.configureOIDCCredentialGrantPolicy(saved.key, {
      maxTtlSeconds: credentialGrantMaxLifetime.value,
      allowedRpIds: credentialGrantRPIDs.value
        .split(/[\n,]/)
        .map((value) => value.trim())
        .filter(Boolean),
      allowedClaims: credentialGrantClaims.value
        .split(/[\n,]/)
        .map((value) => value.trim())
        .filter(Boolean),
      allowedScopes: credentialGrantScopes.value
        .split(/[\n,]/)
        .map((value) => value.trim())
        .filter(Boolean),
      allowedActions: credentialGrantActions.value
        .split(/[\n,]/)
        .map((value) => value.trim())
        .filter(Boolean),
      version: rolesSaved.version,
    })
    reset()
    await load()
    notice.value = 'Application enregistrée.'
  } catch (cause) {
    error.value = cause instanceof ApiError ? cause.message : 'Enregistrement impossible.'
    if (cause instanceof ApiError && cause.status === 409) await load()
  } finally {
    busy.value = false
  }
}

async function disable(application: OIDCApplication) {
  if (!window.confirm(`Désactiver ${application.name} ? Cette clé ne pourra pas être réutilisée.`))
    return
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    await api.disableOIDCApplication(application.key, application.version)
    if (editing.value?.key === application.key) reset()
    await load()
    notice.value = 'Application désactivée.'
  } catch (cause) {
    error.value = cause instanceof ApiError ? cause.message : 'Désactivation impossible.'
    await load()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="mx-auto max-w-4xl space-y-5">
    <header>
      <RouterLink to="/parametres" class="ds-caption text-fg-secondary hover:underline"
        >← Paramètres</RouterLink
      >
      <h2 class="ds-title-md mt-1">Applications clientes</h2>
      <p class="ds-body-sm text-fg-secondary">
        Préparez les clients OIDC de l’écosystème. La connexion Google de Girdra et les clients MCP
        continuent de fonctionner indépendamment. Les connexions OIDC des applications ne sont pas
        encore activées.
      </p>
    </header>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
    <InlineAlert v-if="notice" variant="success">{{ notice }}</InlineAlert>
    <InlineAlert v-if="importNotice" variant="success">{{ importNotice }}</InlineAlert>
    <section
      v-if="authorizePreview && !editing"
      class="rounded-xl border border-line-subtle p-4"
      aria-label="Récapitulatif de la requête OIDC importée"
    >
      <h3 class="font-semibold">Récapitulatif à confirmer</h3>
      <dl class="mt-2 grid gap-2 text-sm sm:grid-cols-2">
        <div>
          <dt class="text-fg-secondary">Client ID</dt>
          <dd>{{ authorizePreview.clientId }}</dd>
        </div>
        <div>
          <dt class="text-fg-secondary">URI de callback exacte</dt>
          <dd class="break-all">{{ authorizePreview.redirectUri }}</dd>
        </div>
        <div>
          <dt class="text-fg-secondary">Flux</dt>
          <dd>{{ authorizePreview.responseType }}</dd>
        </div>
        <div>
          <dt class="text-fg-secondary">PKCE</dt>
          <dd>{{ authorizePreview.codeChallengeMethod }}</dd>
        </div>
        <div class="sm:col-span-2">
          <dt class="text-fg-secondary">Scopes demandés (informatifs, non enregistrés)</dt>
          <dd>{{ authorizePreview.scopes.join(', ') }}</dd>
        </div>
      </dl>
    </section>
    <section v-if="!editing" class="rounded-xl border border-line-subtle p-4">
      <h3 class="font-semibold">Préremplir depuis une requête OIDC</h3>
      <p class="ds-caption mt-1 text-fg-secondary">
        Collez l’URL HTTPS authorize de l’application. Les paramètres de protocole éphémères ne
        seront pas enregistrés. L’import ne crée rien : seul le propriétaire confirme en
        enregistrant le récapitulatif ci-dessous.
      </p>
      <label class="mt-3 grid gap-1">
        URL authorize
        <input
          v-model="authorizeUrl"
          type="url"
          inputmode="url"
          class="rounded-md border border-line-input bg-background p-2"
          placeholder="https://girdra.example/oauth/oidc/authorize?client_id=app:agenda&…"
          autocomplete="off"
        />
      </label>
      <Button class="mt-3" type="button" variant="outline" @click="importAuthorizeUrl">
        Analyser et préremplir
      </Button>
      <Button
        v-if="authorizePreview"
        class="mt-3 sm:ml-2"
        type="button"
        variant="outline"
        @click="reset"
      >
        Annuler l’import
      </Button>
    </section>
    <section class="rounded-xl border border-line-subtle p-4">
      <h3 class="font-semibold">
        {{ editing ? 'Modifier l’application' : 'Nouvelle application' }}
      </h3>
      <form class="mt-4 grid gap-3" @submit.prevent="save">
        <label class="grid gap-1">
          Clé stable (ex. chores)
          <input
            v-model="key"
            :disabled="!!editing"
            required
            maxlength="63"
            pattern="[a-z][a-z0-9-]{1,62}"
            class="rounded-md border border-line-input bg-background p-2"
          />
        </label>
        <label class="grid gap-1">
          Nom
          <input
            v-model="name"
            required
            maxlength="120"
            class="rounded-md border border-line-input bg-background p-2"
          />
        </label>
        <label class="grid gap-1">
          URI de redirection exactes (une par ligne)
          <textarea
            v-model="redirects"
            required
            rows="3"
            class="rounded-md border border-line-input bg-background p-2"
            placeholder="https://app.example/callback"
          />
        </label>
        <label class="grid gap-1">
          Rôles de l’application (un par ligne)
          <textarea
            v-model="roleNames"
            rows="3"
            class="rounded-md border border-line-input bg-background p-2"
            placeholder="administrator&#10;contributor&#10;viewer"
          />
        </label>
        <fieldset class="grid gap-2">
          <legend class="font-medium">Correspondance des rôles Girdra</legend>
          <label
            v-for="girdraRole in girdraRoles"
            :key="girdraRole"
            class="grid gap-1 sm:grid-cols-2"
          >
            <span class="capitalize">{{ girdraRole }}</span>
            <SelectField
              v-model="roleMappings[girdraRole]"
              :aria-label="`Rôle applicatif pour ${girdraRole}`"
              :options="[
                { value: 'none', label: 'Aucun rôle' },
                ...roleNames
                  .split(/[\n,]/)
                  .map((value) => value.trim())
                  .filter(Boolean)
                  .map((role) => ({ value: role, label: role })),
              ]"
            />
          </label>
        </fieldset>
        <fieldset class="grid gap-2">
          <legend class="font-medium">Autorisations de credential hors ligne</legend>
          <label class="grid gap-1">
            Durée maximale (secondes, 0 désactive)
            <input
              v-model.number="credentialGrantMaxLifetime"
              type="number"
              min="0"
              step="1"
              class="rounded-md border border-line-input bg-background p-2"
            />
          </label>
          <label class="grid gap-1">
            RP ID autorisés (un par ligne, configurés par le propriétaire)
            <textarea
              v-model="credentialGrantRPIDs"
              rows="2"
              class="rounded-md border border-line-input bg-background p-2"
              placeholder="app.example.eu"
            />
          </label>
          <label class="grid gap-1">
            Claims autorisés (un par ligne)
            <textarea
              v-model="credentialGrantClaims"
              rows="2"
              class="rounded-md border border-line-input bg-background p-2"
              placeholder="roles&#10;apps"
            />
          </label>
          <label class="grid gap-1">
            Scopes autorisés (un par ligne)
            <textarea
              v-model="credentialGrantScopes"
              rows="2"
              class="rounded-md border border-line-input bg-background p-2"
            />
          </label>
          <label class="grid gap-1">
            Actions autorisées (un par ligne)
            <textarea
              v-model="credentialGrantActions"
              rows="2"
              class="rounded-md border border-line-input bg-background p-2"
              placeholder="credential.bind"
            />
          </label>
          <p class="ds-caption text-fg-secondary">
            La durée et les listes de valeurs sont stockées dans la politique de l’application. Une
            durée nulle désactive les demandes. Le RP ID est explicite et ne se déduit pas de l’URI
            de redirection. Les claims demandés doivent aussi être présents dans le jeton OIDC et
            autorisés pour l’utilisateur.
          </p>
        </fieldset>
        <p class="ds-caption text-fg-secondary">
          HTTPS obligatoire hors localhost. Pas de joker ni de correspondance partielle. Client
          public uniquement : code d’autorisation avec PKCE S256.
        </p>
        <div class="flex gap-2">
          <Button type="submit" :disabled="busy">
            {{ editing ? 'Confirmer les modifications' : 'Confirmer et créer' }}
          </Button>
          <Button v-if="editing" type="button" variant="outline" @click="reset">Annuler</Button>
        </div>
      </form>
    </section>
    <ul class="divide-y divide-line-subtle rounded-xl border border-line-subtle">
      <li v-for="application in applications" :key="application.key" class="grid gap-2 p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <strong>{{ application.name }} · {{ application.key }}</strong>
          <span v-if="application.archivedAt" class="text-fg-secondary">Désactivée</span>
          <div v-else class="flex gap-2">
            <Button type="button" variant="outline" :disabled="busy" @click="edit(application)"
              >Modifier</Button
            >
            <Button type="button" variant="outline" :disabled="busy" @click="disable(application)"
              >Désactiver</Button
            >
          </div>
        </div>
        <p class="ds-caption">Client ID : {{ application.clientId }}</p>
        <ul class="list-inside list-disc break-all text-sm text-fg-secondary">
          <li v-for="uri in application.redirectUris" :key="uri">{{ uri }}</li>
        </ul>
      </li>
      <li v-if="applications.length === 0" class="p-4 text-fg-secondary">
        Aucune application enregistrée.
      </li>
    </ul>
  </div>
</template>
