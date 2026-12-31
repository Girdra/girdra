<script lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { defineComponent, onMounted, ref } from 'vue'
import { api, type AccountSession, type SecurityAuditEvent } from '@/lib/api'
import AttachmentPanel from '@/components/documents/AttachmentPanel.vue'
import Badge from '@/components/ui/Badge.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import Input from '@/components/ui/Input.vue'
import Modal from '@/components/ui/Modal.vue'
import { dateTime, euros, money } from '@/lib/utils'
import {
  createInjectedViewBindings,
  lucideComponents,
  useInjectedViewContext,
} from '@/components/views/injectedView'
import { settingsViewKey } from '@/components/views/viewContexts'

const localBindings = {
  dateTime,
  euros,
  money,
  AttachmentPanel,
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  Modal,
}

export default defineComponent({
  components: {
    SelectField,
    ...lucideComponents,
    AttachmentPanel,
    Badge,
    Button,
    Card,
    EmptyState,
    Input,
    Modal,
  },
  setup() {
    const context = useInjectedViewContext(settingsViewKey)
    const sessions = ref<AccountSession[]>([])
    const sessionsError = ref('')
    const revokingSession = ref('')
    const auditEvents = ref<SecurityAuditEvent[]>([])
    const auditError = ref('')
    const auditActionFilter = ref('')
    const loadSessions = async () => {
      try {
        sessions.value = (await api.listAccountSessions()).sessions
        sessionsError.value = ''
      } catch {
        sessionsError.value = 'Impossible de charger les sessions actives.'
      }
    }
    const revokeSession = async (id: string) => {
      revokingSession.value = id
      try {
        await api.revokeAccountSession(id)
        await loadSessions()
      } catch {
        sessionsError.value = 'Impossible de déconnecter cette session.'
      } finally {
        revokingSession.value = ''
      }
    }
    const loadAudit = async () => {
      try {
        auditEvents.value = (await api.listSecurityAudit(auditActionFilter.value)).events
        auditError.value = ''
      } catch {
        auditError.value = 'Impossible de charger le journal d’audit.'
      }
    }
    const auditActionLabel = (action: string) => {
      const labels: Record<string, string> = {
        'settings.update': 'Modification des réglages',
        'data.export': 'Export de données',
        'data.delete': 'Suppression ou archivage',
        'mcp.write': 'Écriture MCP',
        'mcp.client.revoke': 'Révocation d’un client MCP',
        'session.revoke': 'Déconnexion à distance',
        'account.login.new_device': 'Connexion depuis un nouvel appareil',
        'account.password.login': 'Connexion par mot de passe',
        'account.password.change': 'Changement de mot de passe',
        'account.password.link': 'Mot de passe choisi depuis un lien',
        'account.password.recovery': 'Mot de passe oublié',
        'account.password.recovery_command': 'Lien de récupération créé sur le serveur',
        'household.password_link.create': 'Lien de mot de passe pour un membre',
      }
      return labels[action] ?? action
    }
    onMounted(() => {
      void loadSessions()
      void loadAudit()
    })
    return {
      ...createInjectedViewBindings(localBindings, context),
      sessions,
      sessionsError,
      revokingSession,
      loadSessions,
      revokeSession,
      auditEvents,
      auditError,
      auditActionFilter,
      loadAudit,
      auditActionLabel,
    }
  },
})
</script>

<template>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">Sessions</h3>
      <p class="text-sm text-muted-foreground">
        Secret actuellement configuré : {{ current.sessionSecretConfigured ? 'oui' : 'non' }}.
      </p>
    </div>
    <fieldset class="grid gap-2">
      <legend class="text-sm font-medium">Secret de session</legend>
      <label class="flex gap-2 text-sm"
        ><input v-model="sessionSecret.mode" type="radio" value="keep" />Conserver le secret
        configuré</label
      ><label class="flex gap-2 text-sm"
        ><input v-model="sessionSecret.mode" type="radio" value="replace" />Remplacer le
        secret</label
      ><Input
        v-if="sessionSecret.mode === 'replace'"
        v-model="sessionSecret.value"
        type="password"
        autocomplete="new-password"
        aria-label="Nouveau secret de session"
      />
    </fieldset>
    <p
      v-if="sessionSecret.mode === 'replace'"
      class="flex gap-2 rounded-lg bg-amber-500/10 p-3 text-sm"
    >
      <AlertTriangle class="mt-0.5 size-4 shrink-0" />Toutes les sessions existantes seront
      invalidées immédiatement.
    </p>
  </Card>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">Sessions actives</h3>
      <p class="text-sm text-muted-foreground">
        Les adresses IP sont approximées et tronquées avant leur stockage.
      </p>
    </div>
    <p v-if="sessionsError" role="alert" class="text-sm text-destructive">{{ sessionsError }}</p>
    <p v-else-if="sessions.length === 0" class="text-sm text-muted-foreground">
      Aucune session active.
    </p>
    <ul v-else class="grid gap-3">
      <li
        v-for="session in sessions"
        :key="session.id"
        class="flex flex-wrap items-center justify-between gap-3 border-b pb-3"
      >
        <div>
          <p class="font-medium">{{ session.device }}</p>
          <p v-if="session.application" class="text-sm text-muted-foreground">
            Application : {{ session.application }}
          </p>
          <p class="text-sm text-muted-foreground">
            Connexion {{ dateTime(session.issuedAt) }} · dernière activité
            {{ dateTime(session.lastUsedAt)
            }}<span v-if="session.approxIp"> · IP approx. {{ session.approxIp }}</span>
          </p>
        </div>
        <Button
          type="button"
          variant="outline"
          :disabled="revokingSession === session.id"
          @click="revokeSession(session.id)"
        >
          {{ revokingSession === session.id ? 'Déconnexion…' : 'Déconnecter' }}
        </Button>
      </li>
    </ul>
    <Button type="button" variant="ghost" class="w-fit" @click="loadSessions">Actualiser</Button>
  </Card>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">Journal d’audit</h3>
      <p class="text-sm text-muted-foreground">
        Les valeurs modifiées, jetons et secrets ne sont jamais consignés.
      </p>
    </div>
    <div class="flex flex-wrap gap-2">
      <label class="grid gap-1 text-sm"
        >Filtrer par action<SelectField
          v-model="auditActionFilter"
          class="input"
          :options="[
            { value: '', label: 'Toutes les actions sensibles' },
            { value: 'settings.update', label: 'Réglages' },
            { value: 'data.export', label: 'Exports' },
            { value: 'data.delete', label: 'Suppressions et archivages' },
            { value: 'mcp.write', label: 'Écritures MCP' },
            { value: 'mcp.client.revoke', label: 'Révocations des clients MCP' },
            { value: 'session.revoke', label: 'Déconnexions de sessions' },
            { value: 'account.login.new_device', label: 'Nouvelles connexions' },
            { value: 'account.password.login', label: 'Connexions par mot de passe' },
            { value: 'account.password.change', label: 'Changements de mot de passe' },
          ]"
      /></label>
      <Button type="button" variant="outline" class="self-end" @click="loadAudit">Filtrer</Button>
    </div>
    <p v-if="auditError" role="alert" class="text-sm text-destructive">{{ auditError }}</p>
    <p v-else-if="auditEvents.length === 0" class="text-sm text-muted-foreground">
      Aucun événement d’audit.
    </p>
    <ul v-else class="grid gap-3">
      <li v-for="event in auditEvents" :key="event.id" class="grid gap-1 border-b pb-3">
        <p class="font-medium">{{ auditActionLabel(event.action) }}</p>
        <p class="text-sm text-muted-foreground">
          {{ event.actor }} · {{ event.resource }} · {{ event.outcome }} ·
          {{ dateTime(event.createdAt) }}
        </p>
      </li>
    </ul>
  </Card>
</template>
