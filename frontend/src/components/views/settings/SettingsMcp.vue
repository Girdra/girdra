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
        clientError.value = 'Impossible de charger les clients MCP autorisés.'
      }
    }
    const revokeClient = async (id: string) => {
      revokingClient.value = id
      try {
        await api.revokeAuthorizedMcpClient(id)
        await loadClients()
      } catch {
        clientError.value = 'Impossible de révoquer ce client MCP.'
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
      <h3 class="font-semibold">Serveur MCP</h3>
      <p class="text-sm text-muted-foreground">
        Accès distant aux outils Girdra. Les origines sont comparées à l’identique, sans joker.
      </p>
    </div>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.mcpEnabled" type="checkbox" />Activer le serveur MCP</label
    >
    <label class="grid gap-1.5 text-sm font-medium"
      >URL publique de base<Input
        v-model="form.mcpPublicBaseUrl"
        type="url"
        placeholder="https://girdra.example"
      /><span class="font-normal text-muted-foreground"
        >Dérivée du domaine applicatif si elle reste vide.</span
      ></label
    >
    <label class="grid gap-1.5 text-sm font-medium"
      >Origines clientes autorisées, une par ligne<textarea
        v-model="form.mcpAllowedOrigins"
        rows="3"
        class="flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
        placeholder="https://client.example"
      />
    </label>
    <div class="grid gap-4 md:grid-cols-2">
      <label class="grid gap-1.5 text-sm font-medium"
        >Durée du code (secondes)<Input
          v-model.number="form.mcpCodeTtlSeconds"
          type="number"
          min="60"
          max="900"
          required
      /></label>
      <label class="grid gap-1.5 text-sm font-medium"
        >Durée du jeton d’accès (secondes)<Input
          v-model.number="form.mcpAccessTokenTtlSeconds"
          type="number"
          min="300"
          max="86400"
          required
      /></label>
      <label class="grid gap-1.5 text-sm font-medium"
        >Durée du jeton de renouvellement (secondes)<Input
          v-model.number="form.mcpRefreshTokenTtlSeconds"
          type="number"
          min="3600"
          max="31536000"
          required
      /></label>
      <label class="grid gap-1.5 text-sm font-medium"
        >Session de connexion MCP (secondes)<Input
          v-model.number="form.mcpSessionTimeoutSeconds"
          type="number"
          min="60"
          max="86400"
          required
      /></label>
    </div>
    <p class="text-sm text-muted-foreground">
      Le code doit expirer avant le jeton d’accès, lui-même avant le jeton de renouvellement.
    </p>
  </Card>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">Clients MCP autorisés</h3>
      <p class="text-sm text-muted-foreground">
        Les jetons et secrets ne sont jamais affichés. La révocation coupe les accès actifs du
        client.
      </p>
    </div>
    <p v-if="clientError" role="alert" class="text-sm text-destructive">{{ clientError }}</p>
    <p v-else-if="clients.length === 0" class="text-sm text-muted-foreground">
      Aucun client MCP autorisé.
    </p>
    <ul v-else class="grid gap-3">
      <li
        v-for="client in clients"
        :key="client.id"
        class="flex flex-wrap items-center justify-between gap-3 border-b pb-3"
      >
        <div>
          <p class="font-medium">{{ client.name }}</p>
          <p class="text-sm text-muted-foreground">Scopes : {{ client.scopes.join(', ') }}</p>
        </div>
        <Button
          type="button"
          variant="outline"
          :disabled="revokingClient === client.id"
          @click="revokeClient(client.id)"
        >
          {{ revokingClient === client.id ? 'Révocation…' : 'Révoquer' }}
        </Button>
      </li>
    </ul>
    <Button type="button" variant="ghost" class="w-fit" @click="loadClients">Actualiser</Button>
  </Card>
</template>
