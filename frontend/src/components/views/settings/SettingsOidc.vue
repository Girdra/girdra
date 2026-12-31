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
    const { form } = context
    const suggestRedirect = () => {
      if (form.oidcEnabled && !form.googleRedirectUrl && form.appDomain) {
        form.googleRedirectUrl = `https://${form.appDomain}/api/auth/callback`
      }
    }
    return createInjectedViewBindings({ ...localBindings, suggestRedirect }, context)
  },
})
</script>

<template>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">Fournisseur OIDC</h3>
      <p class="text-sm text-muted-foreground">
        Facultatif : permet de se connecter avec un compte externe, par exemple Google. Le
        fournisseur doit transmettre une adresse e-mail vérifiée.
      </p>
    </div>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.oidcEnabled" type="checkbox" @change="suggestRedirect" />Proposer la
      connexion avec un fournisseur OIDC</label
    >
    <template v-if="form.oidcEnabled">
      <label class="grid gap-1.5 text-sm font-medium"
        >Émetteur<Input
          v-model="form.oidcIssuer"
          type="url"
          placeholder="https://accounts.google.com"
          aria-describedby="oidc-issuer-help"
      /></label>
      <p id="oidc-issuer-help" class="text-sm text-muted-foreground">
        Laissez vide pour utiliser Google.
      </p>
      <label class="grid gap-1.5 text-sm font-medium"
        >Identifiant client<Input v-model="form.googleClientId" required
      /></label>
      <label class="grid gap-1.5 text-sm font-medium"
        >Adresse de redirection<Input v-model="form.googleRedirectUrl" required type="url"
      /></label>
      <fieldset class="grid gap-2">
        <legend class="text-sm font-medium">Secret client</legend>
        <p class="text-sm text-muted-foreground">Un secret enregistré n’est jamais affiché.</p>
        <label class="flex gap-2 text-sm"
          ><input v-model="googleSecret.mode" type="radio" value="keep" />Conserver le secret
          configuré</label
        ><label class="flex gap-2 text-sm"
          ><input v-model="googleSecret.mode" type="radio" value="replace" />Remplacer le
          secret</label
        ><Input
          v-if="googleSecret.mode === 'replace'"
          v-model="googleSecret.value"
          type="password"
          autocomplete="new-password"
          aria-label="Nouveau secret client OIDC"
        />
      </fieldset>
    </template>
  </Card>
</template>
