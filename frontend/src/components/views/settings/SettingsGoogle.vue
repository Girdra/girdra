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
      <h3 class="font-semibold">Google OAuth</h3>
      <p class="text-sm text-muted-foreground">Les secrets existants ne sont jamais affichés.</p>
    </div>
    <label class="grid gap-1.5 text-sm font-medium"
      >Client ID<Input v-model="form.googleClientId" :required="!form.authDisabled"
    /></label>
    <label class="grid gap-1.5 text-sm font-medium"
      >URL de callback<Input
        v-model="form.googleRedirectUrl"
        :required="!form.authDisabled"
        type="url"
    /></label>
    <fieldset class="grid gap-2">
      <legend class="text-sm font-medium">Secret client</legend>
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
        aria-label="Nouveau secret OAuth Google"
      />
    </fieldset>
  </Card>
</template>
