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
import { t } from '@/i18n'

const localBindings = {
  t,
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
        sessionsError.value = t('settings.sessions.loadFailed')
      }
    }
    const revokeSession = async (id: string) => {
      revokingSession.value = id
      try {
        await api.revokeAccountSession(id)
        await loadSessions()
      } catch {
        sessionsError.value = t('settings.sessions.signOutFailed')
      } finally {
        revokingSession.value = ''
      }
    }
    const loadAudit = async () => {
      try {
        auditEvents.value = (await api.listSecurityAudit(auditActionFilter.value)).events
        auditError.value = ''
      } catch {
        auditError.value = t('settings.audit.loadFailed')
      }
    }
    const auditActionLabel = (action: string) => {
      const labels: Record<string, string> = {
        'settings.update': t('settings.audit.settings'),
        'data.export': t('settings.audit.export'),
        'data.delete': t('settings.audit.delete'),
        'mcp.write': t('settings.audit.mcpWrite'),
        'mcp.client.revoke': t('settings.audit.mcpRevoke'),
        'session.revoke': t('settings.audit.remoteSignOut'),
        'account.login.new_device': t('settings.audit.newDevice'),
        'account.password.login': t('settings.audit.passwordSignIn'),
        'account.password.change': t('settings.audit.passwordChange'),
        'account.password.link': t('settings.audit.passwordFromLink'),
        'account.password.recovery': t('settings.audit.passwordForgotten'),
        'account.password.recovery_command': t('settings.audit.recoveryLink'),
        'household.password_link.create': t('settings.audit.memberLink'),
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
      <h3 class="font-semibold">{{ t('settings.sessions.title') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{
          t('settings.sessions.secretState', {
            state: current.sessionSecretConfigured
              ? t('common.yes').toLowerCase()
              : t('common.no').toLowerCase(),
          })
        }}
      </p>
    </div>
    <fieldset class="grid gap-2">
      <legend class="text-sm font-medium">{{ t('settings.sessions.secret') }}</legend>
      <label class="flex gap-2 text-sm"
        ><input v-model="sessionSecret.mode" type="radio" value="keep" />{{
          t('settings.keepSecret')
        }}</label
      ><label class="flex gap-2 text-sm"
        ><input v-model="sessionSecret.mode" type="radio" value="replace" />{{
          t('settings.replaceSecret')
        }}</label
      ><Input
        v-if="sessionSecret.mode === 'replace'"
        v-model="sessionSecret.value"
        type="password"
        autocomplete="new-password"
        :aria-label="t('settings.sessions.newSecret')"
      />
    </fieldset>
    <p
      v-if="sessionSecret.mode === 'replace'"
      class="flex gap-2 rounded-lg bg-amber-500/10 p-3 text-sm"
    >
      <AlertTriangle class="mt-0.5 size-4 shrink-0" />{{ t('settings.sessions.secretWarning') }}
    </p>
  </Card>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">{{ t('settings.sessions.active') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{ t('settings.sessions.ipHint') }}
      </p>
    </div>
    <p v-if="sessionsError" role="alert" class="text-sm text-destructive">{{ sessionsError }}</p>
    <p v-else-if="sessions.length === 0" class="text-sm text-muted-foreground">
      {{ t('settings.sessions.empty') }}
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
            {{ t('settings.sessions.application', { name: session.application }) }}
          </p>
          <p class="text-sm text-muted-foreground">
            {{
              t('settings.sessions.dates', {
                created: dateTime(session.issuedAt),
                lastUsed: dateTime(session.lastUsedAt),
              })
            }}<span v-if="session.approxIp">
              {{ t('settings.sessions.ip', { ip: session.approxIp }) }}</span
            >
          </p>
        </div>
        <Button
          type="button"
          variant="outline"
          :disabled="revokingSession === session.id"
          @click="revokeSession(session.id)"
        >
          {{
            revokingSession === session.id
              ? t('settings.sessions.signingOut')
              : t('settings.sessions.signOut')
          }}
        </Button>
      </li>
    </ul>
    <Button type="button" variant="ghost" class="w-fit" @click="loadSessions">{{
      t('common.refresh')
    }}</Button>
  </Card>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">{{ t('settings.audit.title') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{ t('settings.audit.hint') }}
      </p>
    </div>
    <div class="flex flex-wrap gap-2">
      <label class="grid gap-1 text-sm"
        >{{ t('settings.audit.filter')
        }}<SelectField
          v-model="auditActionFilter"
          class="input"
          :options="[
            { value: '', label: t('settings.audit.all') },
            { value: 'settings.update', label: t('common.settings') },
            { value: 'data.export', label: t('settings.audit.exports') },
            { value: 'data.delete', label: t('settings.audit.deletes') },
            { value: 'mcp.write', label: t('settings.audit.mcpWrites') },
            { value: 'mcp.client.revoke', label: t('settings.audit.mcpRevokes') },
            { value: 'session.revoke', label: t('settings.audit.signOuts') },
            { value: 'account.login.new_device', label: t('settings.audit.newDevices') },
            { value: 'account.password.login', label: t('settings.audit.passwordSignIns') },
            { value: 'account.password.change', label: t('settings.audit.passwordChanges') },
          ]"
      /></label>
      <Button type="button" variant="outline" class="self-end" @click="loadAudit">{{
        t('viewBar.filter')
      }}</Button>
    </div>
    <p v-if="auditError" role="alert" class="text-sm text-destructive">{{ auditError }}</p>
    <p v-else-if="auditEvents.length === 0" class="text-sm text-muted-foreground">
      {{ t('settings.audit.empty') }}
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
