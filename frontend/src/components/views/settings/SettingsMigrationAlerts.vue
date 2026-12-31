<script lang="ts">
import { defineComponent } from 'vue'
import AttachmentPanel from '@/components/documents/AttachmentPanel.vue'
import Badge from '@/components/ui/Badge.vue'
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
    Card,
    EmptyState,
    Input,
    Modal,
  },
  setup() {
    const context = useInjectedViewContext(settingsViewKey)
    return createInjectedViewBindings(localBindings, context)
  },
})
</script>

<template>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">Alertes d’échec de migration</h3>
      <p class="text-sm text-muted-foreground">
        Les messages sont envoyés en arrière-plan. Les secrets SMTP ne sont jamais affichés.
      </p>
    </div>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.migrationAlertsEnabled" type="checkbox" />Activer les alertes par
      e-mail</label
    >
    <template v-if="form.migrationAlertsEnabled">
      <div class="grid gap-4 md:grid-cols-2">
        <label class="grid gap-1.5 text-sm font-medium"
          >Hôte SMTP<Input v-model="form.smtpHost" required
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >Port SMTP<Input
            v-model.number="form.smtpPort"
            type="number"
            min="1"
            max="65535"
            required
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >Utilisateur SMTP<Input v-model="form.smtpUsername"
        /></label>
        <label class="grid gap-1.5 text-sm font-medium"
          >Expéditeur<Input
            v-model="form.smtpFrom"
            type="text"
            required
            placeholder="Girdra <noreply@girdra.example>"
          />
          <span class="font-normal text-muted-foreground"
            >Format accepté : Nom affiché &lt;adresse@domaine&gt;.</span
          ></label
        >
      </div>
      <div class="flex gap-4 text-sm">
        <label
          ><input v-model="form.smtpUseStartTls" type="checkbox" :disabled="form.smtpUseTls" />
          STARTTLS</label
        ><label
          ><input v-model="form.smtpUseTls" type="checkbox" :disabled="form.smtpUseStartTls" /> TLS
          implicite</label
        >
      </div>
      <label class="grid gap-1.5 text-sm font-medium"
        >Destinataires, un par ligne<textarea
          v-model="form.migrationAlertRecipients"
          rows="2"
          required
          class="flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
        />
      </label>
      <fieldset class="grid gap-2">
        <legend class="text-sm font-medium">
          Mot de passe SMTP (configuré : {{ current.smtpPasswordConfigured ? 'oui' : 'non' }})
        </legend>
        <label class="flex gap-2 text-sm"
          ><input v-model="smtpSecret.mode" type="radio" value="keep" />Conserver</label
        ><label class="flex gap-2 text-sm"
          ><input v-model="smtpSecret.mode" type="radio" value="replace" />Remplacer</label
        ><Input
          v-if="smtpSecret.mode === 'replace'"
          v-model="smtpSecret.value"
          type="password"
          autocomplete="new-password"
          aria-label="Nouveau mot de passe SMTP"
        />
      </fieldset>
    </template>
  </Card>
</template>
