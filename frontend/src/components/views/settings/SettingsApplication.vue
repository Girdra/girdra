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
    return createInjectedViewBindings(localBindings, context)
  },
})
</script>

<template>
  <Card class="grid gap-4 p-4 sm:p-6">
    <div>
      <h3 class="font-semibold">{{ t('settings.application.title') }}</h3>
      <p class="text-sm text-muted-foreground">
        {{ t('settings.application.hint') }}
      </p>
    </div>
    <div class="grid gap-4 md:grid-cols-2">
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.application.domain')
        }}<Input
          v-model="form.appDomain"
          :required="!form.authDisabled"
          placeholder="girdra.example"
      /></label>
      <label class="grid gap-1.5 text-sm font-medium"
        >{{ t('settings.application.ownerEmail')
        }}<Input v-model="form.allowedGoogleEmail" :required="!form.authDisabled" type="email"
      /></label>
    </div>
    <label class="flex items-center gap-3 rounded-lg border p-3 text-sm"
      ><input v-model="form.authDisabled" type="checkbox" />{{
        t('settings.application.disableAuth')
      }}</label
    >
  </Card>
</template>
