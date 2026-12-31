<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { onMounted, ref } from 'vue'
import Button from '@/components/ui/Button.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import { api, ApiError, type OIDCApplication } from '@/lib/api'
import { parseOIDCAuthorizeRequest } from '@/lib/oidcAuthorizeRequest'
import { t } from '@/i18n'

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
    error.value = t('oidcApps.loadFailed')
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
      ? t('oidcApps.keyTaken', { key: configuration.key })
      : configuration.ignoredParameters.length
        ? t('oidcApps.importedWithIgnored', { names: configuration.ignoredParameters.join(', ') })
        : t('oidcApps.imported')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('oidcApps.invalidUrl')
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
    notice.value = t('oidcApps.saved')
  } catch (cause) {
    error.value = cause instanceof ApiError ? cause.message : t('githubMapping.saveFailed')
    if (cause instanceof ApiError && cause.status === 409) await load()
  } finally {
    busy.value = false
  }
}

async function disable(application: OIDCApplication) {
  if (!window.confirm(t('oidcApps.disableConfirm', { name: application.name }))) return
  error.value = ''
  notice.value = ''
  busy.value = true
  try {
    await api.disableOIDCApplication(application.key, application.version)
    if (editing.value?.key === application.key) reset()
    await load()
    notice.value = t('oidcApps.disabled')
  } catch (cause) {
    error.value = cause instanceof ApiError ? cause.message : t('oidcApps.disableFailed')
    await load()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="mx-auto max-w-4xl space-y-5">
    <header>
      <RouterLink to="/settings" class="ds-caption text-fg-secondary hover:underline">{{
        t('common.backToSettings')
      }}</RouterLink>
      <h2 class="ds-title-md mt-1">{{ t('oidcApps.title') }}</h2>
      <p class="ds-body-sm text-fg-secondary">
        {{ t('oidcApps.hint') }}
      </p>
    </header>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
    <InlineAlert v-if="notice" variant="success">{{ notice }}</InlineAlert>
    <InlineAlert v-if="importNotice" variant="success">{{ importNotice }}</InlineAlert>
    <section
      v-if="authorizePreview && !editing"
      class="rounded-xl border border-line-subtle p-4"
      :aria-label="t('oidcApps.summaryLabel')"
    >
      <h3 class="font-semibold">{{ t('oidcApps.summary') }}</h3>
      <dl class="mt-2 grid gap-2 text-sm sm:grid-cols-2">
        <div>
          <dt class="text-fg-secondary">{{ t('oidcApps.clientId') }}</dt>
          <dd>{{ authorizePreview.clientId }}</dd>
        </div>
        <div>
          <dt class="text-fg-secondary">{{ t('oidcApps.callback') }}</dt>
          <dd class="break-all">{{ authorizePreview.redirectUri }}</dd>
        </div>
        <div>
          <dt class="text-fg-secondary">{{ t('oidcApps.flow') }}</dt>
          <dd>{{ authorizePreview.responseType }}</dd>
        </div>
        <div>
          <dt class="text-fg-secondary">{{ t('oidcApps.pkce') }}</dt>
          <dd>{{ authorizePreview.codeChallengeMethod }}</dd>
        </div>
        <div class="sm:col-span-2">
          <dt class="text-fg-secondary">{{ t('oidcApps.scopesRequested') }}</dt>
          <dd>{{ authorizePreview.scopes.join(', ') }}</dd>
        </div>
      </dl>
    </section>
    <section v-if="!editing" class="rounded-xl border border-line-subtle p-4">
      <h3 class="font-semibold">{{ t('oidcApps.import') }}</h3>
      <p class="ds-caption mt-1 text-fg-secondary">
        {{ t('oidcApps.importHint') }}
      </p>
      <label class="mt-3 grid gap-1">
        {{ t('oidcApps.authorizeUrl') }}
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
        {{ t('oidcApps.analyze') }}
      </Button>
      <Button
        v-if="authorizePreview"
        class="mt-3 sm:ml-2"
        type="button"
        variant="outline"
        @click="reset"
      >
        {{ t('oidcApps.cancelImport') }}
      </Button>
    </section>
    <section class="rounded-xl border border-line-subtle p-4">
      <h3 class="font-semibold">
        {{ editing ? t('oidcApps.edit') : t('oidcApps.new') }}
      </h3>
      <form class="mt-4 grid gap-3" @submit.prevent="save">
        <label class="grid gap-1">
          {{ t('oidcApps.key') }}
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
          {{ t('common.name') }}
          <input
            v-model="name"
            required
            maxlength="120"
            class="rounded-md border border-line-input bg-background p-2"
          />
        </label>
        <label class="grid gap-1">
          {{ t('oidcApps.redirectUris') }}
          <textarea
            v-model="redirects"
            required
            rows="3"
            class="rounded-md border border-line-input bg-background p-2"
            placeholder="https://app.example/callback"
          />
        </label>
        <label class="grid gap-1">
          {{ t('oidcApps.roles') }}
          <textarea
            v-model="roleNames"
            rows="3"
            class="rounded-md border border-line-input bg-background p-2"
            placeholder="administrator&#10;contributor&#10;viewer"
          />
        </label>
        <fieldset class="grid gap-2">
          <legend class="font-medium">{{ t('oidcApps.roleMapping') }}</legend>
          <label
            v-for="girdraRole in girdraRoles"
            :key="girdraRole"
            class="grid gap-1 sm:grid-cols-2"
          >
            <span class="capitalize">{{ girdraRole }}</span>
            <SelectField
              v-model="roleMappings[girdraRole]"
              :aria-label="t('oidcApps.roleFor', { role: girdraRole })"
              :options="[
                { value: 'none', label: t('oidcApps.noRole') },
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
          <legend class="font-medium">{{ t('oidcApps.offlineCredentials') }}</legend>
          <label class="grid gap-1">
            {{ t('oidcApps.maxDuration') }}
            <input
              v-model.number="credentialGrantMaxLifetime"
              type="number"
              min="0"
              step="1"
              class="rounded-md border border-line-input bg-background p-2"
            />
          </label>
          <label class="grid gap-1">
            {{ t('oidcApps.rpIds') }}
            <textarea
              v-model="credentialGrantRPIDs"
              rows="2"
              class="rounded-md border border-line-input bg-background p-2"
              placeholder="app.example.eu"
            />
          </label>
          <label class="grid gap-1">
            {{ t('oidcApps.claims') }}
            <textarea
              v-model="credentialGrantClaims"
              rows="2"
              class="rounded-md border border-line-input bg-background p-2"
              placeholder="roles&#10;apps"
            />
          </label>
          <label class="grid gap-1">
            {{ t('oidcApps.scopes') }}
            <textarea
              v-model="credentialGrantScopes"
              rows="2"
              class="rounded-md border border-line-input bg-background p-2"
            />
          </label>
          <label class="grid gap-1">
            {{ t('oidcApps.actions') }}
            <textarea
              v-model="credentialGrantActions"
              rows="2"
              class="rounded-md border border-line-input bg-background p-2"
              placeholder="credential.bind"
            />
          </label>
          <p class="ds-caption text-fg-secondary">
            {{ t('oidcApps.policyHint') }}
          </p>
        </fieldset>
        <p class="ds-caption text-fg-secondary">
          {{ t('oidcApps.securityHint') }}
        </p>
        <div class="flex gap-2">
          <Button type="submit" :disabled="busy">
            {{ editing ? t('oidcApps.confirmEdit') : t('oidcApps.confirmCreate') }}
          </Button>
          <Button v-if="editing" type="button" variant="outline" @click="reset">{{
            t('common.cancel')
          }}</Button>
        </div>
      </form>
    </section>
    <ul class="divide-y divide-line-subtle rounded-xl border border-line-subtle">
      <li v-for="application in applications" :key="application.key" class="grid gap-2 p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <strong>{{ application.name }} · {{ application.key }}</strong>
          <span v-if="application.archivedAt" class="text-fg-secondary">{{
            t('oidcApps.off')
          }}</span>
          <div v-else class="flex gap-2">
            <Button type="button" variant="outline" :disabled="busy" @click="edit(application)">{{
              t('common.edit')
            }}</Button>
            <Button
              type="button"
              variant="outline"
              :disabled="busy"
              @click="disable(application)"
              >{{ t('common.disable') }}</Button
            >
          </div>
        </div>
        <p class="ds-caption">{{ t('oidcApps.clientIdValue', { id: application.clientId }) }}</p>
        <ul class="list-inside list-disc break-all text-sm text-fg-secondary">
          <li v-for="uri in application.redirectUris" :key="uri">{{ uri }}</li>
        </ul>
      </li>
      <li v-if="applications.length === 0" class="p-4 text-fg-secondary">
        {{ t('oidcApps.empty') }}
      </li>
    </ul>
  </div>
</template>
