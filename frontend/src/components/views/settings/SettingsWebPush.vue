<script lang="ts">
import { defineComponent } from 'vue'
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
    return createInjectedViewBindings(localBindings, context)
  },
})
</script>

<template>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">Notifications Web Push</h3>
      <p class="text-sm text-muted-foreground">
        Les clés VAPID permettent au serveur d’envoyer des notifications même lorsque la PWA est
        fermée. La clé privée n’est jamais affichée.
      </p>
    </div>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.webPushEnabled" type="checkbox" />Activer Web Push</label
    >
    <template v-if="form.webPushEnabled">
      <label class="grid gap-1.5 text-sm font-medium"
        >Sujet VAPID<Input
          v-model="form.webPushSubject"
          required
          placeholder="mailto:notifications@girdra.example"
        /><span class="font-normal text-muted-foreground"
          >Une URL ou une adresse e-mail de contact.</span
        ></label
      >
      <label class="grid gap-1.5 text-sm font-medium"
        >Clé publique VAPID<Input
          v-model="form.webPushPublicKey"
          required
          autocomplete="off"
          placeholder="Clé base64url"
      /></label>
      <fieldset class="grid gap-2">
        <legend class="text-sm font-medium">Clé privée VAPID</legend>
        <p class="text-sm text-muted-foreground">
          Clé actuellement configurée :
          {{ current.webPushPrivateKeyConfigured ? 'oui' : 'non' }}.
        </p>
        <label class="flex gap-2 text-sm"
          ><input v-model="webPushSecret.mode" type="radio" value="keep" />Conserver la clé
          configurée</label
        ><label class="flex gap-2 text-sm"
          ><input v-model="webPushSecret.mode" type="radio" value="replace" />Remplacer la
          clé</label
        ><Input
          v-if="webPushSecret.mode === 'replace'"
          v-model="webPushSecret.value"
          type="password"
          autocomplete="new-password"
          aria-label="Nouvelle clé privée VAPID"
        />
      </fieldset>
    </template>
  </Card>
</template>
