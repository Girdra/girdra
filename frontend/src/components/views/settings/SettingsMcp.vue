<script lang="ts">
import { defineComponent, onMounted, ref } from 'vue'
import { api, type AuthorizedMcpClient } from '@/lib/api'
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
    const clients = ref<AuthorizedMcpClient[]>([])
    const clientError = ref('')
    const revokingClient = ref('')
    const loadClients = async () => {
      try {
        clients.value = (await api.listAuthorizedMcpClients()).clients
        clientError.value = ''
      } catch {
        clientError.value = t('settings.mcp.loadFailed')
      }
    }
    const revokeClient = async (id: string) => {
      revokingClient.value = id
      try {
        await api.revokeAuthorizedMcpClient(id)
        await loadClients()
      } catch {
        clientError.value = t('settings.mcp.revokeFailed')
      } finally {
        revokingClient.value = ''
      }
    }
    onMounted(loadClients)
    return {
      ...createInjectedViewBindings(localBindings, context),
      clients,
      clientError,
      revokingClient,
      loadClients,
      revokeClient,
    }
  },
})
</script>

<template>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">{{ t('settings.mcp.title') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{ t('settings.mcp.hint') }}
      </p>
    </div>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.mcpEnabled" type="checkbox" />{{ t('settings.mcp.enable') }}</label
    >
    <label class="grid gap-1.5 text-sm font-medium"
      >{{ t('settings.mcp.publicUrl')
      }}<Input
        v-model="form.mcpPublicBaseUrl"
        type="url"
        placeholder="https://girdra.example"
      /><span class="font-normal text-muted-foreground">{{
        t('settings.mcp.publicUrlHint')
      }}</span></label
    >
    <label class="grid gap-1.5 text-sm font-medium"
      >{{ t('settings.mcp.origins')
      }}<textarea
        v-model="form.mcpAllowedOrigins"
        rows="3"
        class="flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
        placeholder="https://client.example"
      />
    </label>
    <div class="grid gap-4 md:grid-cols-2">
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.mcp.codeLifetime')
        }}<Input v-model.number="form.mcpCodeTtlSeconds" type="number" min="60" max="900" required
      /></label>
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.mcp.accessLifetime')
        }}<Input
          v-model.number="form.mcpAccessTokenTtlSeconds"
          type="number"
          min="300"
          max="86400"
          required
      /></label>
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.mcp.refreshLifetime')
        }}<Input
          v-model.number="form.mcpRefreshTokenTtlSeconds"
          type="number"
          min="3600"
          max="31536000"
          required
      /></label>
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.mcp.sessionLifetime')
        }}<Input
          v-model.number="form.mcpSessionTimeoutSeconds"
          type="number"
          min="60"
          max="86400"
          required
      /></label>
    </div>
    <p class="text-sm text-muted-foreground">
      {{ t('settings.mcp.lifetimeHint') }}
    </p>
  </Card>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">{{ t('settings.mcp.clients') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{ t('settings.mcp.clientsHint') }}
      </p>
    </div>
    <p v-if="clientError" role="alert" class="text-sm text-destructive">{{ clientError }}</p>
    <p v-else-if="clients.length === 0" class="text-sm text-muted-foreground">
      {{ t('settings.mcp.noClients') }}
    </p>
    <ul v-else class="grid gap-3">
      <li
        v-for="client in clients"
        :key="client.id"
        class="flex flex-wrap items-center justify-between gap-3 border-b pb-3"
      >
        <div>
          <p class="font-medium">{{ client.name }}</p>
          <p class="text-sm text-muted-foreground">
            {{ t('settings.mcp.scopes', { scopes: client.scopes.join(', ') }) }}
          </p>
        </div>
        <Button
          type="button"
          variant="outline"
          :disabled="revokingClient === client.id"
          @click="revokeClient(client.id)"
        >
          {{ revokingClient === client.id ? t('common.revoking') : t('common.revoke') }}
        </Button>
      </li>
    </ul>
    <Button type="button" variant="ghost" class="w-fit" @click="loadClients">{{
      t('common.refresh')
    }}</Button>
  </Card>
</template>
