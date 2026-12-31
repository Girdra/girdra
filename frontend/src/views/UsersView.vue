<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { UserPlus } from '@lucide/vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import PasswordLinkNotice from '@/components/views/settings/PasswordLinkNotice.vue'
import InviteMemberDialog from '@/components/views/settings/InviteMemberDialog.vue'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import Button from '@/components/ui/Button.vue'
import { useAuth } from '@/composables/useAuth'
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'
import { api, ApiError, type HouseholdOIDCApplication } from '@/lib/api'
import {
  INVITABLE_ROLES,
  memberState,
  roleLabel,
  sortMembers,
  type InvitableRole,
} from '@/lib/household'
import { initials } from '@/lib/people'
import type { HouseholdInviteInput, HouseholdInviteResult, HouseholdMember } from '@/types/api'

/** Gestion des utilisateurs, invitations, rôles, accès aux applications et révocation. */
const household = useHouseholdMembers()
const { user, isAdmin } = useAuth()
const isOwner = computed(() => user.value?.role === 'owner')
const dialogOpen = ref(false)
const busy = ref(false)
const dialogError = ref('')
const applications = ref<HouseholdOIDCApplication[]>([])
const applicationsError = ref('')
/** Lien personnel à transmettre soi-même quand aucun e-mail n'est parti. */
const handedLink = ref<HouseholdInviteResult | null>(null)
const notice = ref<{ variant: 'success' | 'warning' | 'error'; text: string } | null>(null)

onMounted(() => {
  void household.load(true)
  if (isAdmin.value) {
    void api
      .householdOIDCApplications()
      .then((values) => (applications.value = values))
      .catch((error: unknown) => {
        applicationsError.value = message(error)
      })
  }
})

const members = computed(() => sortMembers(household.members.value))
const roleOptions = INVITABLE_ROLES.map(({ value, label }) => ({ value, label }))
const dateFormat = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'medium' })
const formatDate = (value?: string) => (value ? dateFormat.format(new Date(value)) : '')

const message = (error: unknown) =>
  error instanceof ApiError || error instanceof Error ? error.message : 'Action impossible.'

async function invite(input: HouseholdInviteInput) {
  busy.value = true
  dialogError.value = ''
  try {
    const result = await household.invite(input)
    dialogOpen.value = false
    showLink(result, `Invitation envoyée à ${result.member.email}.`)
  } catch (error) {
    dialogError.value = message(error)
  } finally {
    busy.value = false
  }
}

function showLink(result: HouseholdInviteResult, sentText: string) {
  handedLink.value = result.mailSent ? null : result
  notice.value = result.mailSent ? { variant: 'success', text: sentText } : null
}

/** Une invitation en attente se renouvelle ; le lien d'un membre actif ouvre son compte. */
const canRenewLink = (member: HouseholdMember) =>
  member.status === 'invited' ? isAdmin.value : isOwner.value

async function renewLink(member: HouseholdMember) {
  busy.value = true
  notice.value = null
  handedLink.value = null
  try {
    showLink(await api.householdPasswordLink(member.id), `Lien envoyé à ${member.email}.`)
  } catch (error) {
    notice.value = { variant: 'error', text: message(error) }
  } finally {
    busy.value = false
  }
}

async function change(member: HouseholdMember, role: InvitableRole) {
  notice.value = null
  try {
    await household.update(member, role)
  } catch (error) {
    notice.value = { variant: 'error', text: message(error) }
    await household.load(true)
  }
}

async function changeApp(member: HouseholdMember, key: string, enabled: boolean) {
  const activeKeys = new Set(applications.value.map((application) => application.key))
  const current = new Set((member.apps ?? []).filter((app) => activeKeys.has(app)))
  if (enabled) current.add(key)
  else current.delete(key)

  busy.value = true
  notice.value = null
  try {
    await household.update(member, member.role as InvitableRole, [...current].sort())
  } catch (error) {
    notice.value = { variant: 'error', text: message(error) }
    await household.load(true)
  } finally {
    busy.value = false
  }
}

async function changeAppRole(member: HouseholdMember, key: string, value: string) {
  const overrides = { ...(member.applicationRoleOverrides ?? {}) }
  if (value === 'mapping') delete overrides[key]
  else overrides[key] = value === 'none' ? '' : value

  const activeKeys = new Set(applications.value.map((application) => application.key))
  const apps = (member.apps ?? []).filter((app) => activeKeys.has(app))
  busy.value = true
  notice.value = null
  try {
    await household.update(member, member.role as InvitableRole, apps, overrides)
  } catch (error) {
    notice.value = { variant: 'error', text: message(error) }
    await household.load(true)
  } finally {
    busy.value = false
  }
}

const roleOriginLabel = (origin: string) =>
  origin === 'override'
    ? 'rôle explicite'
    : origin === 'mapping'
      ? 'correspondance Girdra'
      : 'aucune correspondance'

async function revoke(member: HouseholdMember) {
  notice.value = null
  try {
    await household.revoke(member)
    notice.value = {
      variant: 'success',
      text: `${member.name} n’a plus accès à Girdra ; ses sessions sont fermées.`,
    }
  } catch (error) {
    notice.value = { variant: 'error', text: message(error) }
    await household.load(true)
  }
}

async function revokePasskeys(member: HouseholdMember) {
  if (!window.confirm(`Révoquer toutes les clés d’accès de ${member.name} ?`)) return
  notice.value = null
  busy.value = true
  try {
    const result = await api.deleteMemberPasskeys(member.email)
    notice.value = {
      variant: 'success',
      text: `${result.removed} clé(s) d’accès révoquée(s) pour ${member.name}.`,
    }
  } catch (error) {
    notice.value = { variant: 'error', text: message(error) }
  } finally {
    busy.value = false
  }
}

async function reinvite(member: HouseholdMember) {
  await invite({
    email: member.email,
    role: member.role === 'owner' ? 'member' : member.role,
  })
}

const editable = (member: HouseholdMember) =>
  isAdmin.value &&
  member.role !== 'owner' &&
  !member.archivedAt &&
  member.email !== user.value?.email
</script>

<template>
  <div class="mx-auto max-w-4xl space-y-5">
    <header class="flex flex-wrap items-end justify-between gap-4">
      <div class="min-w-0">
        <RouterLink
          to="/parametres"
          class="ds-caption inline-flex min-h-11 items-center text-fg-secondary hover:underline"
          >← Paramètres</RouterLink
        >
        <h2 class="ds-title-md mt-1">Utilisateurs</h2>
        <p class="ds-body-sm max-w-xl text-fg-secondary">
          Gérez les identités et les accès aux applications. Les accès aux listes se règlent depuis
          chaque liste.
        </p>
      </div>
      <Button v-if="isAdmin" @click="((dialogError = ''), (dialogOpen = true))">
        <UserPlus class="size-4" aria-hidden="true" />Inviter un utilisateur
      </Button>
    </header>

    <InlineAlert v-if="notice" :variant="notice.variant" dismissible @dismiss="notice = null">
      {{ notice.text }}
    </InlineAlert>
    <PasswordLinkNotice v-if="handedLink" :result="handedLink" @dismiss="handedLink = null" />
    <InlineAlert v-if="household.error.value" variant="error">{{
      household.error.value
    }}</InlineAlert>
    <InlineAlert v-if="applicationsError" variant="error">{{ applicationsError }}</InlineAlert>

    <div v-if="household.loading.value && !members.length" class="space-y-2">
      <SkeletonRow v-for="index in 3" :key="index" />
    </div>

    <ul
      v-else
      class="divide-y divide-line-subtle rounded-xl border border-line-subtle"
      aria-label="Utilisateurs"
    >
      <li
        v-for="member in members"
        :key="member.id || member.email"
        class="flex flex-wrap items-center gap-3 p-3 sm:flex-nowrap"
        :class="member.archivedAt ? 'opacity-60' : ''"
        data-testid="user-entry"
      >
        <Avatar class="size-9 shrink-0">
          <AvatarImage
            v-if="member.picture"
            :src="member.picture"
            alt=""
            referrerpolicy="no-referrer"
          />
          <AvatarFallback class="ds-caption bg-tag-brand text-tag-brand-fg">{{
            initials(member.name)
          }}</AvatarFallback>
        </Avatar>
        <div class="min-w-0 flex-1">
          <p class="ds-body-sm truncate font-medium" :title="member.name">{{ member.name }}</p>
          <p class="ds-caption truncate text-fg-secondary" :title="member.email">
            {{ member.email }} · {{ memberState(member) }}
            <template v-if="member.lastLoginAt">
              · dernière connexion le {{ formatDate(member.lastLoginAt) }}</template
            >
            <template v-else-if="member.status === 'invited' && !member.archivedAt">
              · invité le {{ formatDate(member.invitedAt) }}</template
            >
          </p>
          <div
            v-if="applications.length"
            class="ds-caption flex flex-wrap gap-x-3 text-fg-secondary"
            :aria-label="`Rôles applicatifs de ${member.name}`"
          >
            <span v-for="application in applications" :key="`resolved-${application.key}`">
              {{ application.name }} :
              {{ member.resolvedApplicationRoles?.[application.key]?.role || 'aucun rôle' }}
              ({{
                roleOriginLabel(
                  member.resolvedApplicationRoles?.[application.key]?.origin ?? 'none',
                )
              }})
            </span>
          </div>
        </div>

        <template v-if="editable(member)">
          <SelectField
            class="w-40"
            :model-value="member.role"
            :options="roleOptions"
            :aria-label="`Rôle de ${member.name}`"
            @update:model-value="change(member, $event as InvitableRole)"
          />
          <fieldset v-if="applications.length" class="flex flex-wrap gap-x-3 gap-y-1">
            <legend class="sr-only">Applications de {{ member.name }}</legend>
            <label
              v-for="application in applications"
              :key="application.key"
              class="ds-caption flex items-center gap-2 text-fg-secondary"
            >
              <input
                type="checkbox"
                :checked="member.apps?.includes(application.key) ?? false"
                :disabled="busy"
                :aria-label="`Accès à ${application.name} pour ${member.name}`"
                @change="
                  changeApp(member, application.key, ($event.target as HTMLInputElement).checked)
                "
              />
              {{ application.name }}
            </label>
          </fieldset>
          <div v-if="applications.length" class="grid basis-full gap-2 pl-12 sm:grid-cols-2">
            <label
              v-for="application in applications"
              :key="`role-${application.key}`"
              class="grid gap-1"
            >
              <span class="ds-caption text-fg-secondary">
                Rôle explicite {{ application.name }}
              </span>
              <SelectField
                v-if="member.apps?.includes(application.key)"
                :model-value="
                  Object.hasOwn(member.applicationRoleOverrides ?? {}, application.key)
                    ? member.applicationRoleOverrides?.[application.key] || 'none'
                    : 'mapping'
                "
                :disabled="busy || !application.applicationRoles.length"
                :aria-label="`Rôle ${application.name} pour ${member.name}`"
                :options="[
                  { value: 'mapping', label: 'Selon la correspondance Girdra' },
                  { value: 'none', label: 'Aucun rôle' },
                  ...application.applicationRoles.map((role) => ({ value: role, label: role })),
                ]"
                @update:model-value="changeAppRole(member, application.key, $event)"
              />
            </label>
          </div>
          <Button
            v-if="canRenewLink(member)"
            variant="outline"
            size="sm"
            :disabled="busy"
            :aria-label="`Nouveau lien de mot de passe pour ${member.name}`"
            @click="renewLink(member)"
          >
            Nouveau lien
          </Button>
          <Button variant="outline" size="sm" @click="revoke(member)">Retirer l’accès</Button>
          <Button
            v-if="isOwner && member.role !== 'owner' && member.email !== user?.email"
            variant="outline"
            size="sm"
            :disabled="busy"
            @click="revokePasskeys(member)"
          >
            Révoquer les clés
          </Button>
        </template>
        <template v-else>
          <span class="ds-caption rounded-full bg-subtle px-2.5 py-1 text-fg-secondary">{{
            roleLabel(member.role)
          }}</span>
          <Button
            v-if="isAdmin && member.archivedAt"
            variant="outline"
            size="sm"
            :disabled="busy"
            @click="reinvite(member)"
            >Inviter à nouveau</Button
          >
          <Button
            v-if="isOwner && member.role !== 'owner' && member.email !== user?.email"
            variant="outline"
            size="sm"
            :disabled="busy"
            @click="revokePasskeys(member)"
          >
            Révoquer les clés
          </Button>
        </template>
      </li>
    </ul>

    <InviteMemberDialog
      :open="dialogOpen"
      :busy="busy"
      :error="dialogError"
      @close="dialogOpen = false"
      @submit="invite"
    />
  </div>
</template>
